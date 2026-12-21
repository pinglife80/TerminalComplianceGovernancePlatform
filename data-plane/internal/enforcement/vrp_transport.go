package enforcement

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

const vrpMoreMarker = "---- More ----"

// VRPTransport 是一次设备会话的最小抽象，便于单测注入 fake。
type VRPTransport interface {
	Run(ctx context.Context, command string) (string, error)
	Close() error
}

// VRPTransportFactory 按配置创建传输；真实实现每次调用新建 SSH 连接。
type VRPTransportFactory func(config VRPConfig) (VRPTransport, error)

// NewVRPSSHTransport 使用 golang.org/x/crypto/ssh 连接华为 VRP 设备。
func NewVRPSSHTransport(config VRPConfig) (VRPTransport, error) {
	config = config.normalized()
	if err := config.Validate(); err != nil {
		return nil, err
	}
	keyBytes, err := os.ReadFile(config.PrivateKeyPath)
	if err != nil {
		return nil, fmt.Errorf("%w: read private key: %v", ErrAuthFailed, err)
	}
	signer, err := ssh.ParsePrivateKey(keyBytes)
	if err != nil {
		return nil, fmt.Errorf("%w: parse private key: %v", ErrAuthFailed, err)
	}
	hostKeyCallback, err := vrpHostKeyCallback(config)
	if err != nil {
		return nil, err
	}

	clientConfig := &ssh.ClientConfig{
		User:            config.Username,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: hostKeyCallback,
		Timeout:         config.ConnectTimeout,
		Config: ssh.Config{
			KeyExchanges: []string{
				"diffie-hellman-group1-sha1",
				"diffie-hellman-group14-sha1",
				"diffie-hellman-group-exchange-sha1",
			},
			Ciphers: []string{"aes128-cbc", "3des-cbc", "aes128-ctr"},
			MACs:    []string{"hmac-sha1", "hmac-sha2-256"},
		},
		HostKeyAlgorithms: []string{"ssh-rsa", "ecdsa-sha2-nistp521"},
	}

	address := net.JoinHostPort(config.Address, strconv.Itoa(config.Port))
	dialer := net.Dialer{Timeout: config.ConnectTimeout}
	conn, err := dialer.Dial("tcp", address)
	if err != nil {
		return nil, fmt.Errorf("%w: dial %s: %v", ErrConnectTimeout, address, err)
	}
	_ = conn.SetDeadline(time.Now().Add(config.ConnectTimeout))
	sshConn, channels, requests, err := ssh.NewClientConn(conn, address, clientConfig)
	_ = conn.SetDeadline(time.Time{})
	if err != nil {
		_ = conn.Close()
		if isVRPAuthError(err) {
			return nil, fmt.Errorf("%w: %v", ErrAuthFailed, err)
		}
		return nil, fmt.Errorf("%w: ssh handshake: %v", ErrConnectTimeout, err)
	}
	client := ssh.NewClient(sshConn, channels, requests)
	session, err := client.NewSession()
	if err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("%w: new session: %v", ErrConnectTimeout, err)
	}
	if err := session.RequestPty("vt100", 200, 512, ssh.TerminalModes{}); err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, fmt.Errorf("%w: request pty: %v", ErrConnectTimeout, err)
	}
	stdin, err := session.StdinPipe()
	if err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, fmt.Errorf("%w: stdin pipe: %v", ErrConnectTimeout, err)
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, fmt.Errorf("%w: stdout pipe: %v", ErrConnectTimeout, err)
	}
	if err := session.Shell(); err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, fmt.Errorf("%w: start shell: %v", ErrConnectTimeout, err)
	}

	transport := &vrpSSHTransport{
		config:  config,
		client:  client,
		session: session,
		stdin:   stdin,
		stdout:  stdout,
		chunks:  make(chan []byte, 32),
		readErr: make(chan error, 1),
		done:    make(chan struct{}),
	}
	transport.startReader()
	if _, err := transport.readUntilPrompt(config.ConnectTimeout); err != nil {
		_ = transport.Close()
		return nil, err
	}
	return transport, nil
}

type vrpSSHTransport struct {
	config  VRPConfig
	client  *ssh.Client
	session *ssh.Session
	stdin   io.WriteCloser
	stdout  io.Reader

	chunks  chan []byte
	readErr chan error
	done    chan struct{}
	once    sync.Once
}

func (t *vrpSSHTransport) startReader() {
	go func() {
		buffer := make([]byte, 4096)
		for {
			n, err := t.stdout.Read(buffer)
			if n > 0 {
				chunk := make([]byte, n)
				copy(chunk, buffer[:n])
				select {
				case t.chunks <- chunk:
				case <-t.done:
					return
				}
			}
			if err != nil {
				select {
				case t.readErr <- err:
				default:
				}
				return
			}
		}
	}()
}

// Run 发送一条命令并返回包含命令回显的完整输出；分页标记会被自动翻页。
func (t *vrpSSHTransport) Run(ctx context.Context, command string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("%w: %v", ErrConnectTimeout, err)
	}
	t.drainChunks()
	if _, err := io.WriteString(t.stdin, command+"\n"); err != nil {
		return "", fmt.Errorf("%w: write command: %v", ErrConnectTimeout, err)
	}
	pager := &vrpPager{prompt: vrpPromptPattern}
	timer := time.NewTimer(t.config.CommandTimeout)
	defer timer.Stop()
	for {
		select {
		case chunk := <-t.chunks:
			if pager.Feed(string(chunk)) {
				if _, err := io.WriteString(t.stdin, " "); err != nil {
					return pager.Output(), fmt.Errorf("%w: send pager space: %v", ErrConnectTimeout, err)
				}
			}
			if pager.Done() {
				return pager.Output(), nil
			}
		case err := <-t.readErr:
			return pager.Output(), fmt.Errorf("%w: read output: %v", ErrConnectTimeout, err)
		case <-ctx.Done():
			return pager.Output(), fmt.Errorf("%w: %v", ErrConnectTimeout, ctx.Err())
		case <-timer.C:
			return pager.Output(), fmt.Errorf("%w: command %q timed out", ErrConnectTimeout, command)
		}
	}
}

func (t *vrpSSHTransport) readUntilPrompt(timeout time.Duration) (string, error) {
	pager := &vrpPager{prompt: vrpPromptPattern}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case chunk := <-t.chunks:
			if pager.Feed(string(chunk)) {
				_, _ = io.WriteString(t.stdin, " ")
			}
			if pager.Done() {
				return pager.Output(), nil
			}
		case err := <-t.readErr:
			return pager.Output(), fmt.Errorf("%w: read banner: %v", ErrConnectTimeout, err)
		case <-timer.C:
			return pager.Output(), fmt.Errorf("%w: wait for prompt timed out", ErrConnectTimeout)
		}
	}
}

func (t *vrpSSHTransport) drainChunks() {
	for {
		select {
		case <-t.chunks:
		default:
			return
		}
	}
}

// Close 关闭会话与连接，并让读协程退出。
func (t *vrpSSHTransport) Close() error {
	t.once.Do(func() { close(t.done) })
	var errs []error
	if t.session != nil {
		if err := t.session.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if t.client != nil {
		if err := t.client.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// vrpPager 累积输出，遇到 "---- More ----" 删除标记并由调用方补空格继续。
type vrpPager struct {
	prompt *regexp.Regexp
	buffer strings.Builder
}

func (p *vrpPager) Feed(chunk string) bool {
	p.buffer.WriteString(chunk)
	text := p.buffer.String()
	if !strings.Contains(text, vrpMoreMarker) {
		return false
	}
	text = strings.ReplaceAll(text, vrpMoreMarker, "")
	p.buffer.Reset()
	p.buffer.WriteString(text)
	return true
}

func (p *vrpPager) Done() bool {
	trimmed := strings.TrimRight(p.buffer.String(), " \t\r\n")
	location := p.prompt.FindStringIndex(trimmed)
	return location != nil && location[1] == len(trimmed)
}

func (p *vrpPager) Output() string {
	return p.buffer.String()
}

func vrpHostKeyCallback(config VRPConfig) (ssh.HostKeyCallback, error) {
	if config.HostKeyFingerprint != "" {
		expected := normalizeVRPFingerprint(config.HostKeyFingerprint)
		return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			actual := normalizeVRPFingerprint(ssh.FingerprintSHA256(key))
			if actual != expected {
				return fmt.Errorf("vrp: host key fingerprint mismatch: got %s", actual)
			}
			return nil
		}, nil
	}
	if config.KnownHostsPath != "" {
		callback, err := knownhosts.New(config.KnownHostsPath)
		if err != nil {
			return nil, fmt.Errorf("vrp: load known_hosts: %w", err)
		}
		return callback, nil
	}
	return nil, errors.New("vrp: host key verification requires known_hosts_path or host_key_fingerprint")
}

func normalizeVRPFingerprint(value string) string {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "SHA256:")
	return strings.TrimSpace(value)
}

func isVRPAuthError(err error) bool {
	text := strings.ToLower(err.Error())
	for _, marker := range []string{
		"unable to authenticate",
		"no supported methods",
		"permission denied",
		"authentication failed",
		"host key fingerprint mismatch",
	} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}
