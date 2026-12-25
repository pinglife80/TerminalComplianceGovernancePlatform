package plugin

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

// ProcessPlugin 通过独立子进程运行外部协议处理器（系统设计 §5.1）：
// 宿主通过 stdin 下发 init/config/stop JSON 行，子进程通过 stdout 输出 ingest.RawEvent JSON 行；
// 子进程崩溃或异常退出不影响宿主，由 Manager 记录 FAILED 并自动重启。
type ProcessPlugin struct {
	command string
	args    []string
	logger  *log.Logger

	mu     sync.Mutex
	cfg    map[string]any
	status Status
	stdin  io.WriteCloser
}

func NewProcessPlugin(command string, args []string, logger *log.Logger) *ProcessPlugin {
	if logger == nil {
		logger = log.Default()
	}
	return &ProcessPlugin{
		command: strings.TrimSpace(command), args: append([]string(nil), args...),
		logger: logger, cfg: map[string]any{}, status: StatusRegistered,
	}
}

func (p *ProcessPlugin) Initialize(cfg map[string]any) error {
	if p.command == "" {
		return errors.New("process plugin: command is required")
	}
	copied, err := cloneConfig(cfg)
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.cfg = copied
	p.status = StatusRegistered
	p.mu.Unlock()
	return nil
}

func (p *ProcessPlugin) UpdateConfig(cfg map[string]any) error {
	copied, err := cloneConfig(cfg)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stdin != nil && p.status == StatusRunning {
		if err := p.writeLineLocked(map[string]any{"type": "config", "config": copied}); err != nil {
			return fmt.Errorf("process plugin: send config: %w", err)
		}
	}
	p.cfg = copied
	return nil
}

func (p *ProcessPlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *ProcessPlugin) Stop(ctx context.Context) error {
	p.mu.Lock()
	stdin := p.stdin
	p.stdin = nil
	p.mu.Unlock()
	if stdin != nil {
		_, _ = io.WriteString(stdin, "{\"type\":\"stop\"}\n")
		_ = stdin.Close()
	}
	return nil
}

func (p *ProcessPlugin) Start(ctx context.Context, handler ingest.Handler) error {
	if handler == nil {
		return errors.New("process plugin: handler is required")
	}
	p.mu.Lock()
	cfg := p.cfg
	command := p.command
	args := append([]string(nil), p.args...)
	p.mu.Unlock()

	cmd := exec.CommandContext(ctx, command, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("process plugin: stdout pipe: %w", err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("process plugin: stdin pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("process plugin: stderr pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("process plugin: start %s: %w", command, err)
	}
	p.mu.Lock()
	p.stdin = stdin
	p.status = StatusRunning
	if err := p.writeLineLocked(map[string]any{"type": "init", "config": cfg}); err != nil {
		p.mu.Unlock()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return fmt.Errorf("process plugin: send init: %w", err)
	}
	p.mu.Unlock()

	go logProcessStderr(stderr, p.logger)
	readDone := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			var raw ingest.RawEvent
			if err := json.Unmarshal([]byte(line), &raw); err != nil {
				p.logger.Printf("process plugin invalid event line: %v", err)
				continue
			}
			if raw.EventID == "" || raw.SourceID == "" {
				p.logger.Printf("process plugin event missing event_id or source_id")
				continue
			}
			if raw.ReceivedAt.IsZero() {
				raw.ReceivedAt = nowUTC()
			}
			if _, err := handler.Handle(ctx, raw); err != nil && ctx.Err() == nil {
				p.logger.Printf("process plugin handler failed: %v", err)
			}
		}
		readDone <- scanner.Err()
	}()

	waitErr := cmd.Wait()
	p.mu.Lock()
	if p.stdin == stdin {
		p.stdin = nil
	}
	if ctx.Err() != nil {
		p.status = StatusStopped
		p.mu.Unlock()
		return nil
	}
	p.status = StatusFailed
	p.mu.Unlock()
	readErr := <-readDone
	if waitErr != nil {
		return fmt.Errorf("process plugin exited: %w", waitErr)
	}
	if readErr != nil {
		return fmt.Errorf("process plugin stdout read failed: %w", readErr)
	}
	return errors.New("process plugin exited")
}

func (p *ProcessPlugin) writeLineLocked(payload map[string]any) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	_, err = p.stdin.Write(encoded)
	return err
}

func logProcessStderr(reader io.Reader, logger *log.Logger) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 16*1024), 256*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if len(line) > 512 {
			line = line[:512]
		}
		logger.Printf("process plugin stderr: %s", line)
	}
}

func nowUTC() time.Time {
	return time.Now().UTC()
}
