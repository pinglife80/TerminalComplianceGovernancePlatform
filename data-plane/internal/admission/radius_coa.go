package admission

import (
	"context"
	"crypto/md5"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// RADIUS CoA/Disconnect 报文编码（RFC 5176、RFC 2865）。
const (
	CodeDisconnectRequest byte = 40
	CodeDisconnectACK     byte = 41
	CodeDisconnectNAK     byte = 42
	CodeCoARequest        byte = 43
	CodeCoAACK            byte = 44
	CodeCoANAK            byte = 45

	attrUserName             byte = 1
	attrNASIPAddress         byte = 4
	attrNASIdentifier        byte = 32
	attrAcctSessionID        byte = 44
	attrEventTimestamp       byte = 55
	attrTunnelPrivateGroupID byte = 81
	radiusHeaderLength            = 20
	radiusMaxAttributeLength      = 253
	radiusMaxAttributesBytes      = 4096
)

var (
	// ErrCoANAK 表示 NAS/AAA 明确拒绝 CoA 或 Disconnect 请求。
	ErrCoANAK = errors.New("admission: radius coa rejected")
	// ErrCoATimeout 表示 CoA 请求超时或不可达。
	ErrCoATimeout = errors.New("admission: radius coa timeout")
	// ErrCoAProtocol 表示 CoA 报文格式或认证器校验失败。
	ErrCoAProtocol = errors.New("admission: radius coa protocol error")
)

// CoAAttribute 是 RADIUS TLV 属性。
type CoAAttribute struct {
	Type  byte
	Value []byte
}

// CoAPacket 是 RFC 5176 CoA/Disconnect 报文。
type CoAPacket struct {
	Code          byte
	Identifier    byte
	Authenticator [16]byte
	Attributes    []CoAAttribute
}

// CoARequest 是服务层使用的 CoA 语义请求（仅包含会话标识与 VLAN，不含 L3 明文）。
type CoARequest struct {
	Code      byte
	SessionID string
	NASID     string
	VLAN      string
	EventAt   time.Time
}

// EncodeRequest 编码并签名 CoA/Disconnect 请求报文。
func EncodeRequest(code, identifier byte, attrs []CoAAttribute, secret []byte) ([]byte, error) {
	if code != CodeCoARequest && code != CodeDisconnectRequest {
		return nil, fmt.Errorf("%w: unsupported request code %d", ErrCoAProtocol, code)
	}
	if len(secret) == 0 {
		return nil, fmt.Errorf("%w: radius secret required", ErrCoAProtocol)
	}
	body, err := encodeAttributes(attrs)
	if err != nil {
		return nil, err
	}
	length := radiusHeaderLength + len(body)
	if length > radiusMaxAttributesBytes {
		return nil, fmt.Errorf("%w: packet too large", ErrCoAProtocol)
	}
	raw := make([]byte, length)
	raw[0] = code
	raw[1] = identifier
	binary.BigEndian.PutUint16(raw[2:4], uint16(length))
	copy(raw[radiusHeaderLength:], body)
	auth := requestAuthenticator(raw, secret)
	copy(raw[4:20], auth[:])
	return raw, nil
}

// DecodePacket 解析 RADIUS 报文并校验长度与属性边界。
func DecodePacket(raw []byte) (CoAPacket, error) {
	if len(raw) < radiusHeaderLength {
		return CoAPacket{}, fmt.Errorf("%w: packet shorter than header", ErrCoAProtocol)
	}
	length := int(binary.BigEndian.Uint16(raw[2:4]))
	if length != len(raw) || length > radiusMaxAttributesBytes {
		return CoAPacket{}, fmt.Errorf("%w: invalid packet length", ErrCoAProtocol)
	}
	packet := CoAPacket{Code: raw[0], Identifier: raw[1]}
	copy(packet.Authenticator[:], raw[4:20])
	attrs, err := decodeAttributes(raw[radiusHeaderLength:])
	if err != nil {
		return CoAPacket{}, err
	}
	packet.Attributes = attrs
	return packet, nil
}

// VerifyRequest 校验请求 Authenticator = MD5(Code+ID+Length+16*0+Attributes+Secret)。
func VerifyRequest(raw, secret []byte) (CoAPacket, error) {
	packet, err := DecodePacket(raw)
	if err != nil {
		return CoAPacket{}, err
	}
	expected := requestAuthenticator(raw, secret)
	if subtle.ConstantTimeCompare(expected[:], packet.Authenticator[:]) != 1 {
		return CoAPacket{}, fmt.Errorf("%w: request authenticator mismatch", ErrCoAProtocol)
	}
	return packet, nil
}

// EncodeResponse 编码响应并使用请求 Authenticator 计算响应认证器。
func EncodeResponse(
	code, identifier byte, requestAuthenticator [16]byte, attrs []CoAAttribute, secret []byte,
) ([]byte, error) {
	if len(secret) == 0 {
		return nil, fmt.Errorf("%w: radius secret required", ErrCoAProtocol)
	}
	body, err := encodeAttributes(attrs)
	if err != nil {
		return nil, err
	}
	length := radiusHeaderLength + len(body)
	raw := make([]byte, length)
	raw[0] = code
	raw[1] = identifier
	binary.BigEndian.PutUint16(raw[2:4], uint16(length))
	copy(raw[radiusHeaderLength:], body)
	auth := responseAuthenticator(raw, requestAuthenticator[:], secret)
	copy(raw[4:20], auth[:])
	return raw, nil
}

// VerifyResponse 校验响应 Authenticator = MD5(Code+ID+Length+RequestAuthenticator+Attributes+Secret)。
func VerifyResponse(raw, requestAuthenticator, secret []byte) (CoAPacket, error) {
	if len(requestAuthenticator) != 16 {
		return CoAPacket{}, fmt.Errorf("%w: request authenticator length", ErrCoAProtocol)
	}
	packet, err := DecodePacket(raw)
	if err != nil {
		return CoAPacket{}, err
	}
	expected := responseAuthenticator(raw, requestAuthenticator, secret)
	if subtle.ConstantTimeCompare(expected[:], packet.Authenticator[:]) != 1 {
		return CoAPacket{}, fmt.Errorf("%w: response authenticator mismatch", ErrCoAProtocol)
	}
	return packet, nil
}

func requestAuthenticator(raw, secret []byte) [16]byte {
	digest := md5.New()
	_, _ = digest.Write(raw[:4])
	_, _ = digest.Write(make([]byte, 16))
	_, _ = digest.Write(raw[radiusHeaderLength:])
	// RADIUS 报文认证器由 RFC 2865/5176 强制使用 MD5(报文+Secret)，非口令/凭据存储摘要。
	// lgtm[go/weak-sensitive-data-hashing]
	// codeql[go/weak-sensitive-data-hashing]
	_, _ = digest.Write(secret)
	var sum [16]byte
	copy(sum[:], digest.Sum(nil))
	return sum
}

func responseAuthenticator(raw, requestAuth, secret []byte) [16]byte {
	digest := md5.New()
	_, _ = digest.Write(raw[:4])
	_, _ = digest.Write(requestAuth)
	_, _ = digest.Write(raw[radiusHeaderLength:])
	// RADIUS 响应认证器由 RFC 2865 强制使用 MD5(Code+ID+Length+RequestAuth+Attributes+Secret)。
	// lgtm[go/weak-sensitive-data-hashing]
	// codeql[go/weak-sensitive-data-hashing]
	_, _ = digest.Write(secret)
	var sum [16]byte
	copy(sum[:], digest.Sum(nil))
	return sum
}

func encodeAttributes(attrs []CoAAttribute) ([]byte, error) {
	var body []byte
	for _, attr := range attrs {
		if len(attr.Value) > radiusMaxAttributeLength {
			return nil, fmt.Errorf("%w: attribute %d too long", ErrCoAProtocol, attr.Type)
		}
		length := len(attr.Value) + 2
		if length > radiusMaxAttributeLength {
			return nil, fmt.Errorf("%w: attribute %d too long", ErrCoAProtocol, attr.Type)
		}
		body = append(body, attr.Type, byte(length))
		body = append(body, attr.Value...)
	}
	return body, nil
}

func decodeAttributes(body []byte) ([]CoAAttribute, error) {
	attrs := make([]CoAAttribute, 0, 8)
	for len(body) > 0 {
		if len(body) < 2 {
			return nil, fmt.Errorf("%w: truncated attribute", ErrCoAProtocol)
		}
		attrType := body[0]
		length := int(body[1])
		if length < 2 || length > len(body) {
			return nil, fmt.Errorf("%w: invalid attribute length", ErrCoAProtocol)
		}
		value := append([]byte(nil), body[2:length]...)
		attrs = append(attrs, CoAAttribute{Type: attrType, Value: value})
		body = body[length:]
	}
	return attrs, nil
}

func stringAttribute(attrs []CoAAttribute, attrType byte) string {
	for _, attr := range attrs {
		if attr.Type == attrType {
			return string(attr.Value)
		}
	}
	return ""
}

func buildCoARequestPacket(request CoARequest, identifier byte, secret []byte) ([]byte, [16]byte, error) {
	sessionID := strings.TrimSpace(request.SessionID)
	if sessionID == "" || len(sessionID) > 128 {
		return nil, [16]byte{}, fmt.Errorf("%w: session id required", ErrCoAProtocol)
	}
	eventAt := request.EventAt
	if eventAt.IsZero() {
		eventAt = time.Now()
	}
	attrs := []CoAAttribute{
		{Type: attrUserName, Value: []byte("tcgp-admission")},
		{Type: attrAcctSessionID, Value: []byte(sessionID)},
		{Type: attrEventTimestamp, Value: []byte(strconv.FormatInt(eventAt.Unix(), 10))},
	}
	if nasID := strings.TrimSpace(request.NASID); nasID != "" {
		attrs = append(attrs, CoAAttribute{Type: attrNASIdentifier, Value: []byte(nasID)})
	}
	if vlan := strings.TrimSpace(request.VLAN); vlan != "" {
		if len(vlan) > 64 {
			return nil, [16]byte{}, fmt.Errorf("%w: vlan length", ErrCoAProtocol)
		}
		attrs = append(attrs, CoAAttribute{Type: attrTunnelPrivateGroupID, Value: []byte(vlan)})
	}
	raw, err := EncodeRequest(request.Code, identifier, attrs, secret)
	if err != nil {
		return nil, [16]byte{}, err
	}
	var requestAuth [16]byte
	copy(requestAuth[:], raw[4:20])
	return raw, requestAuth, nil
}

func parseCoARequest(packet CoAPacket) CoARequest {
	request := CoARequest{
		Code:      packet.Code,
		SessionID: stringAttribute(packet.Attributes, attrAcctSessionID),
		NASID:     stringAttribute(packet.Attributes, attrNASIdentifier),
		VLAN:      stringAttribute(packet.Attributes, attrTunnelPrivateGroupID),
	}
	if timestamp := strings.TrimSpace(stringAttribute(packet.Attributes, attrEventTimestamp)); timestamp != "" {
		if seconds, err := strconv.ParseInt(timestamp, 10, 64); err == nil {
			request.EventAt = time.Unix(seconds, 0).UTC()
		}
	}
	return request
}

// CoAClient 通过 UDP 向 NAS/AAA 发送 CoA 或 Disconnect 请求并校验响应认证器。
type CoAClient struct {
	address  string
	secret   []byte
	timeout  time.Duration
	attempts int

	nextID   atomic.Uint32
	requests atomic.Uint64
	acks     atomic.Uint64
	naks     atomic.Uint64
	failures atomic.Uint64
}

// NewCoAClient 创建 RADIUS CoA UDP 客户端；共享密钥仅来自配置/Secret，不允许为空。
func NewCoAClient(address string, secret []byte, timeout time.Duration, attempts int) (*CoAClient, error) {
	if strings.TrimSpace(address) == "" {
		return nil, fmt.Errorf("%w: coa server address required", ErrCoAProtocol)
	}
	if len(secret) == 0 {
		return nil, fmt.Errorf("%w: radius secret required", ErrCoAProtocol)
	}
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	if attempts <= 0 {
		attempts = 3
	}
	return &CoAClient{
		address: strings.TrimSpace(address), secret: append([]byte(nil), secret...),
		timeout: timeout, attempts: attempts,
	}, nil
}

// Send 发送 CoA/Disconnect 请求；NAK 返回 ErrCoANAK，超时/不可达返回 ErrCoATimeout。
func (c *CoAClient) Send(ctx context.Context, request CoARequest) error {
	if c == nil {
		return fmt.Errorf("%w: coa client not configured", ErrCoAProtocol)
	}
	var lastErr error
	for attempt := 0; attempt < c.attempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return timeoutError(err)
		}
		identifier := byte(c.nextID.Add(1))
		raw, requestAuth, err := buildCoARequestPacket(request, identifier, c.secret)
		if err != nil {
			return err
		}
		c.requests.Add(1)
		response, err := c.exchange(ctx, raw, identifier, requestAuth)
		if err != nil {
			lastErr = err
			c.failures.Add(1)
			if errors.Is(err, ErrCoANAK) {
				return err
			}
			continue
		}
		if response.Code == responseNAKCode(request.Code) {
			c.naks.Add(1)
			return fmt.Errorf("%w: nas returned nak", ErrCoANAK)
		}
		if response.Code != responseACKCode(request.Code) {
			c.failures.Add(1)
			lastErr = fmt.Errorf("%w: unexpected response code %d", ErrCoAProtocol, response.Code)
			continue
		}
		c.acks.Add(1)
		return nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("%w: no attempt", ErrCoATimeout)
	}
	return lastErr
}

func (c *CoAClient) exchange(
	ctx context.Context, request []byte, identifier byte, requestAuth [16]byte,
) (CoAPacket, error) {
	dialer := net.Dialer{Timeout: c.timeout}
	conn, err := dialer.DialContext(ctx, "udp", c.address)
	if err != nil {
		return CoAPacket{}, timeoutError(err)
	}
	defer func() { _ = conn.Close() }()
	deadline := time.Now().Add(c.timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)
	if _, err := conn.Write(request); err != nil {
		return CoAPacket{}, timeoutError(err)
	}
	buffer := make([]byte, radiusMaxAttributesBytes)
	read, err := conn.Read(buffer)
	if err != nil {
		return CoAPacket{}, timeoutError(err)
	}
	response, err := VerifyResponse(buffer[:read], requestAuth[:], c.secret)
	if err != nil {
		return CoAPacket{}, err
	}
	if response.Identifier != identifier {
		return CoAPacket{}, fmt.Errorf("%w: identifier mismatch", ErrCoAProtocol)
	}
	return response, nil
}

func timeoutError(err error) error {
	if err == nil {
		return ErrCoATimeout
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("%w: %v", ErrCoATimeout, err)
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return fmt.Errorf("%w: %v", ErrCoATimeout, err)
	}
	return fmt.Errorf("%w: %v", ErrCoATimeout, err)
}

func responseACKCode(requestCode byte) byte {
	if requestCode == CodeDisconnectRequest {
		return CodeDisconnectACK
	}
	return CodeCoAACK
}

func responseNAKCode(requestCode byte) byte {
	if requestCode == CodeDisconnectRequest {
		return CodeDisconnectNAK
	}
	return CodeCoANAK
}

// Snapshot 返回 CoA 客户端统计（不含地址与密钥）。
func (c *CoAClient) Snapshot() RadiusCoAStatus {
	if c == nil {
		return RadiusCoAStatus{}
	}
	return RadiusCoAStatus{
		Requests: c.requests.Load(),
		Acks:     c.acks.Load(),
		Naks:     c.naks.Load(),
		Failures: c.failures.Load(),
	}
}

// CoAFault 是 RADIUS 协议模拟器故障注入类型。
type CoAFault string

const (
	CoAFaultNone CoAFault = ""
	CoAFaultNAK  CoAFault = "NAK"
	CoAFaultDrop CoAFault = "DROP"
)

// CoARequestHandler 处理 CoA 服务端收到的合法请求；返回错误时响应 NAK。
type CoARequestHandler func(ctx context.Context, request CoARequest) error

// CoAServer 是本地 RADIUS CoA/Disconnect 协议测试替身，绑定 loopback UDP 并校验请求认证器。
type CoAServer struct {
	conn    *net.UDPConn
	secret  []byte
	handler CoARequestHandler

	mu       sync.Mutex
	fault    CoAFault
	plan     []CoAFault
	closed   bool
	received uint64
	rejected uint64
}

// NewCoAServer 创建 loopback UDP CoA 测试替身；address 为空时绑定 127.0.0.1:0。
func NewCoAServer(address string, secret []byte, handler CoARequestHandler) (*CoAServer, error) {
	if len(secret) == 0 {
		return nil, fmt.Errorf("%w: radius secret required", ErrCoAProtocol)
	}
	if handler == nil {
		return nil, fmt.Errorf("%w: coa handler required", ErrCoAProtocol)
	}
	if strings.TrimSpace(address) == "" {
		address = "127.0.0.1:0"
	}
	udpAddr, err := net.ResolveUDPAddr("udp", address)
	if err != nil {
		return nil, fmt.Errorf("%w: resolve udp: %v", ErrCoAProtocol, err)
	}
	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return nil, fmt.Errorf("%w: listen udp: %v", ErrCoAProtocol, err)
	}
	return &CoAServer{
		conn: conn, secret: append([]byte(nil), secret...), handler: handler,
	}, nil
}

// Addr 返回测试替身监听地址（仅本地测试/开发态使用）。
func (s *CoAServer) Addr() string {
	if s == nil || s.conn == nil {
		return ""
	}
	return s.conn.LocalAddr().String()
}

// SetFault 设置持续故障。
func (s *CoAServer) SetFault(fault CoAFault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fault = fault
}

// SetFaultPlan 设置按请求顺序消耗的故障序列，耗尽后恢复无故障。
func (s *CoAServer) SetFaultPlan(faults ...CoAFault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.plan = append([]CoAFault(nil), faults...)
}

// ClearFaults 清除全部故障注入。
func (s *CoAServer) ClearFaults() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fault = CoAFaultNone
	s.plan = nil
}

func (s *CoAServer) takeFaultLocked() CoAFault {
	if len(s.plan) > 0 {
		fault := s.plan[0]
		s.plan = s.plan[1:]
		if fault == CoAFaultNone {
			return s.fault
		}
		return fault
	}
	return s.fault
}

// Run 读取并处理 UDP 请求直到上下文取消或连接关闭。
func (s *CoAServer) Run(ctx context.Context) error {
	if s == nil || s.conn == nil {
		return errors.New("admission: coa server not initialized")
	}
	buffer := make([]byte, radiusMaxAttributesBytes)
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		_ = s.conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		read, addr, err := s.conn.ReadFromUDP(buffer)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				continue
			}
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("admission: coa server read: %w", err)
		}
		s.handleDatagram(ctx, buffer[:read], addr)
	}
}

func (s *CoAServer) handleDatagram(ctx context.Context, raw []byte, addr *net.UDPAddr) {
	packet, err := VerifyRequest(raw, s.secret)
	if err != nil {
		s.mu.Lock()
		s.rejected++
		s.mu.Unlock()
		return
	}
	if packet.Code != CodeCoARequest && packet.Code != CodeDisconnectRequest {
		s.mu.Lock()
		s.rejected++
		s.mu.Unlock()
		return
	}
	s.mu.Lock()
	s.received++
	fault := s.takeFaultLocked()
	s.mu.Unlock()
	if fault == CoAFaultDrop {
		return
	}
	responseCode := responseACKCode(packet.Code)
	if fault == CoAFaultNAK {
		responseCode = responseNAKCode(packet.Code)
	} else if err := s.handler(ctx, parseCoARequest(packet)); err != nil {
		responseCode = responseNAKCode(packet.Code)
	}
	response, err := EncodeResponse(responseCode, packet.Identifier, packet.Authenticator, nil, s.secret)
	if err != nil {
		return
	}
	_, _ = s.conn.WriteToUDP(response, addr)
}

// Close 关闭 UDP 监听。
func (s *CoAServer) Close() error {
	if s == nil || s.conn == nil {
		return nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()
	return s.conn.Close()
}
