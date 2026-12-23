package lists

import (
	"crypto/sha256"
	"encoding/binary"
	"sync"
)

// BloomConfig 是布隆过滤器参数；小于等于 0 时使用默认值。
type BloomConfig struct {
	BitsPerItem int
	Hashes      int
}

func (c BloomConfig) normalized() BloomConfig {
	if c.BitsPerItem <= 0 {
		c.BitsPerItem = DefaultBloomBitsPerItem
	}
	if c.Hashes <= 0 {
		c.Hashes = DefaultBloomHashes
	}
	// 上限保护，避免配置异常导致内存膨胀或哈希次数过高。
	if c.BitsPerItem > 64 {
		c.BitsPerItem = 64
	}
	if c.Hashes > 32 {
		c.Hashes = 32
	}
	return c
}

// BloomFilter 是纯 stdlib 实现的并发安全（内部加锁）布隆过滤器，
// 支持随名单版本重建与版本号标记（系统设计 §5.6、FR-POL-03 大名单加速）。
// 仅用于快速否定：命中后仍必须精确校验，不能作为唯一命中依据。
type BloomFilter struct {
	mu      sync.RWMutex
	words   []uint64
	bitLen  int
	hashes  int
	count   int
	version int64
}

// NewBloomFilter 按预期条目数与版本创建布隆过滤器。
func NewBloomFilter(expected int, cfg BloomConfig, version int64) *BloomFilter {
	cfg = cfg.normalized()
	if expected < 0 {
		expected = 0
	}
	bits := expected * cfg.BitsPerItem
	if bits < 64 {
		bits = 64
	}
	return NewBloomFilterWithBits(bits, cfg.Hashes, version)
}

// NewBloomFilterWithBits 以精确 bit 数创建布隆过滤器，主要用于边界与误判复核测试。
func NewBloomFilterWithBits(bits, hashes int, version int64) *BloomFilter {
	if bits < 1 {
		bits = 1
	}
	if hashes < 1 {
		hashes = 1
	}
	if hashes > 32 {
		hashes = 32
	}
	return &BloomFilter{
		words:   make([]uint64, (bits+63)/64),
		bitLen:  bits,
		hashes:  hashes,
		version: version,
	}
}

// Add 将值加入布隆过滤器。
func (b *BloomFilter) Add(value []byte) {
	if b == nil {
		return
	}
	h1, h2 := bloomHash(value)
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := 0; i < b.hashes; i++ {
		index := bloomIndex(h1, h2, i, b.bitLen)
		b.words[index/64] |= 1 << (uint(index) % 64)
	}
	b.count++
}

// MayContain 返回值是否可能存在于集合中；false 表示一定不存在（快速否定）。
func (b *BloomFilter) MayContain(value []byte) bool {
	if b == nil || b.bitLen == 0 {
		return false
	}
	h1, h2 := bloomHash(value)
	b.mu.RLock()
	defer b.mu.RUnlock()
	for i := 0; i < b.hashes; i++ {
		index := bloomIndex(h1, h2, i, b.bitLen)
		if b.words[index/64]&(1<<(uint(index)%64)) == 0 {
			return false
		}
	}
	return true
}

// Count 返回已加入的元素个数。
func (b *BloomFilter) Count() int {
	if b == nil {
		return 0
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.count
}

// Version 返回过滤器版本（通常与名单版本一致）。
func (b *BloomFilter) Version() int64 {
	if b == nil {
		return 0
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.version
}

// BitCount 返回 bit 数组长度。
func (b *BloomFilter) BitCount() int {
	if b == nil {
		return 0
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.bitLen
}

// HashCount 返回哈希函数个数。
func (b *BloomFilter) HashCount() int {
	if b == nil {
		return 0
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.hashes
}

// bloomHash 使用 SHA-256 生成双哈希基值，避免依赖外部库。
func bloomHash(value []byte) (uint64, uint64) {
	digest := sha256.Sum256(value)
	h1 := binary.BigEndian.Uint64(digest[0:8])
	h2 := binary.BigEndian.Uint64(digest[8:16])
	if h2 == 0 {
		h2 = 0x9e3779b97f4a7c15
	}
	return h1, h2
}

func bloomIndex(h1, h2 uint64, i, bitLen int) int {
	if bitLen <= 0 {
		return 0
	}
	// 双重哈希（Kirsch-Mitzenmacher）+ 二次项降低低 k 值的聚集。
	combined := h1 + uint64(i)*h2 + uint64(i*i)*0x9e3779b97f4a7c15
	return int(combined % uint64(bitLen))
}
