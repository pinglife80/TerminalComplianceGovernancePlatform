package auditarchive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Object 是一次 WORM 对象写入的结果。
type Object struct {
	Bucket    string    `json:"bucket"`
	Key       string    `json:"key"`
	Checksum  string    `json:"checksum"`
	Size      int64     `json:"size"`
	WrittenAt time.Time `json:"writtenAt"`
}

// ObjectStore 是只追加、不可覆盖的对象存储抽象；WORM 桶语义由实现保证。
type ObjectStore interface {
	Put(ctx context.Context, bucket, key string, data []byte) (Object, error)
	Get(ctx context.Context, bucket, key string) ([]byte, error)
}

// DeletingObjectStore 支持经审批到期的受控删除；普通写入流程不得调用 Delete。
type DeletingObjectStore interface {
	ObjectStore
	Delete(ctx context.Context, bucket, key string) error
}

// FileWORMStore 是本地/专用测试环境使用的文件系统 WORM 替身：
// 对象只允许首次创建且权限只读，已存在对象仅当校验和一致时幂等返回，禁止覆盖或删除。
type FileWORMStore struct {
	root string
	now  func() time.Time
}

// NewFileWORMStore 创建本地 WORM 存储目录。
func NewFileWORMStore(root string) (*FileWORMStore, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, fmt.Errorf("%w: worm directory is required", ErrInvalidConfig)
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("auditarchive: resolve worm directory: %w", err)
	}
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return nil, fmt.Errorf("auditarchive: create worm directory: %w", err)
	}
	return &FileWORMStore{root: abs, now: time.Now}, nil
}

func (s *FileWORMStore) objectPath(bucket, key string) (string, error) {
	if strings.TrimSpace(bucket) == "" || strings.TrimSpace(key) == "" {
		return "", errors.New("auditarchive: bucket and key are required")
	}
	for _, part := range []string{bucket, key} {
		if strings.Contains(part, "..") || strings.HasPrefix(part, "/") || strings.Contains(part, "\\") {
			return "", fmt.Errorf("auditarchive: invalid object path %q", part)
		}
	}
	return filepath.Join(s.root, bucket, filepath.FromSlash(key)), nil
}

// Put 写入不可变对象；同路径同校验和视为幂等成功，不同校验和返回 ErrObjectExists。
func (s *FileWORMStore) Put(ctx context.Context, bucket, key string, data []byte) (Object, error) {
	if err := ctx.Err(); err != nil {
		return Object{}, err
	}
	target, err := s.objectPath(bucket, key)
	if err != nil {
		return Object{}, err
	}
	checksum := sha256Hex(data)
	if object, found, err := s.existing(target, bucket, key, checksum); err != nil || found {
		return object, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return Object{}, fmt.Errorf("auditarchive: create object directory: %w", err)
	}
	temp, err := os.CreateTemp(filepath.Dir(target), ".worm-*")
	if err != nil {
		return Object{}, fmt.Errorf("auditarchive: create temp object: %w", err)
	}
	tempName := temp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tempName)
		}
	}()
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return Object{}, fmt.Errorf("auditarchive: write temp object: %w", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return Object{}, fmt.Errorf("auditarchive: sync temp object: %w", err)
	}
	if err := temp.Close(); err != nil {
		return Object{}, fmt.Errorf("auditarchive: close temp object: %w", err)
	}
	if err := os.Chmod(tempName, 0o440); err != nil {
		return Object{}, fmt.Errorf("auditarchive: chmod temp object: %w", err)
	}
	// Link 在目标已存在时失败，原子保证首次写入不可被覆盖。
	if err := os.Link(tempName, target); err != nil {
		if errors.Is(err, os.ErrExist) {
			if object, found, existingErr := s.existing(target, bucket, key, checksum); existingErr != nil || found {
				return object, existingErr
			}
		}
		return Object{}, fmt.Errorf("auditarchive: commit immutable object: %w", err)
	}
	_ = os.Remove(tempName)
	cleanup = false
	return Object{
		Bucket:    bucket,
		Key:       key,
		Checksum:  checksum,
		Size:      int64(len(data)),
		WrittenAt: s.now().UTC(),
	}, nil
}

func (s *FileWORMStore) existing(target, bucket, key, checksum string) (Object, bool, error) {
	data, err := os.ReadFile(target)
	if errors.Is(err, os.ErrNotExist) {
		return Object{}, false, nil
	}
	if err != nil {
		return Object{}, false, fmt.Errorf("auditarchive: read existing object: %w", err)
	}
	actual := sha256Hex(data)
	if actual != checksum {
		return Object{}, false, fmt.Errorf(
			"%w: %s/%s existing=%s new=%s", ErrObjectExists, bucket, key, actual, checksum)
	}
	info, err := os.Stat(target)
	if err != nil {
		return Object{}, false, fmt.Errorf("auditarchive: stat existing object: %w", err)
	}
	return Object{
		Bucket:    bucket,
		Key:       key,
		Checksum:  actual,
		Size:      int64(len(data)),
		WrittenAt: info.ModTime().UTC(),
	}, true, nil
}

// Delete 仅用于已审批到期删除的归档对象清理；对象不存在视为幂等成功。
// 普通归档/锚定/证明写入仍通过 Put 的 Link 语义保证不可覆盖。
func (s *FileWORMStore) Delete(ctx context.Context, bucket, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	target, err := s.objectPath(bucket, key)
	if err != nil {
		return err
	}
	if err := os.Chmod(target, 0o640); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("auditarchive: unlock expired object: %w", err)
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("auditarchive: delete expired object: %w", err)
	}
	return nil
}

// Get 读取不可变对象。
func (s *FileWORMStore) Get(ctx context.Context, bucket, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	target, err := s.objectPath(bucket, key)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return nil, fmt.Errorf("auditarchive: read object %s/%s: %w", bucket, key, err)
	}
	return data, nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
