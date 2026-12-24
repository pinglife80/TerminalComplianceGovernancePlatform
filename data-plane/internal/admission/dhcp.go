package admission

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tcgp/data-plane/internal/enforcement"
)

// DHCPv4 报文与选项最小实现（RFC 2131、RFC 3203 FORCERENEW）。
const (
	dhcpOpRequest  byte = 1
	dhcpOpReply    byte = 2
	dhcpHTypeEther byte = 1

	dhcpMessageDiscover   byte = 1
	dhcpMessageOffer      byte = 2
	dhcpMessageRequest    byte = 3
	dhcpMessageACK        byte = 5
	dhcpMessageNAK        byte = 6
	dhcpMessageRelease    byte = 7
	dhcpMessageForceRenew byte = 9

	dhcpOptionPad           byte = 0
	dhcpOptionSubnetMask    byte = 1
	dhcpOptionMessageType   byte = 53
	dhcpOptionServerID      byte = 54
	dhcpOptionRequestedIP   byte = 50
	dhcpOptionLeaseTime     byte = 51
	dhcpOptionClientID      byte = 61
	dhcpOptionEnd           byte = 255
	dhcpFixedLength              = 236
	dhcpHeaderLength             = 240
	dhcpMagicCookie              = 0x63825363
	dhcpDefaultLeaseSeconds      = 3600
)

var (
	// ErrDHCPRejected 表示 DHCP 服务端返回 NAK（强制阻断或策略拒绝）。
	ErrDHCPRejected = errors.New("admission: dhcp rejected")
	// ErrDHCPTimeout 表示 DHCP 请求超时。
	ErrDHCPTimeout = errors.New("admission: dhcp timeout")
)

// DHCPOption 是 DHCP TLV 选项。
type DHCPOption struct {
	Code  byte
	Value []byte
}

// DHCPMessage 是 DHCPv4 报文。
type DHCPMessage struct {
	Op      byte
	HType   byte
	HLen    byte
	Hops    byte
	XID     uint32
	Secs    uint16
	Flags   uint16
	CIAddr  [4]byte
	YIAddr  [4]byte
	SIAddr  [4]byte
	GIAddr  [4]byte
	CHAddr  [16]byte
	Options []DHCPOption
}

// EncodeDHCP 编码 DHCPv4 报文，自动写入 magic cookie 与结束选项。
func EncodeDHCP(message DHCPMessage) ([]byte, error) {
	raw := make([]byte, dhcpHeaderLength)
	raw[0] = message.Op
	raw[1] = message.HType
	raw[2] = message.HLen
	raw[3] = message.Hops
	binary.BigEndian.PutUint32(raw[4:8], message.XID)
	binary.BigEndian.PutUint16(raw[8:10], message.Secs)
	binary.BigEndian.PutUint16(raw[10:12], message.Flags)
	copy(raw[12:16], message.CIAddr[:])
	copy(raw[16:20], message.YIAddr[:])
	copy(raw[20:24], message.SIAddr[:])
	copy(raw[24:28], message.GIAddr[:])
	copy(raw[28:44], message.CHAddr[:])
	binary.BigEndian.PutUint32(raw[236:240], dhcpMagicCookie)
	for _, option := range message.Options {
		if option.Code == dhcpOptionPad || option.Code == dhcpOptionEnd {
			continue
		}
		if len(option.Value) > 255 {
			return nil, fmt.Errorf("%w: dhcp option %d too long", ErrInvalid, option.Code)
		}
		raw = append(raw, option.Code, byte(len(option.Value)))
		raw = append(raw, option.Value...)
	}
	raw = append(raw, dhcpOptionEnd)
	return raw, nil
}

// DecodeDHCP 解析 DHCPv4 报文并校验 magic cookie 与选项边界。
func DecodeDHCP(raw []byte) (DHCPMessage, error) {
	if len(raw) < dhcpHeaderLength {
		return DHCPMessage{}, fmt.Errorf("%w: dhcp packet too short", ErrInvalid)
	}
	if binary.BigEndian.Uint32(raw[236:240]) != dhcpMagicCookie {
		return DHCPMessage{}, fmt.Errorf("%w: dhcp magic cookie mismatch", ErrInvalid)
	}
	message := DHCPMessage{
		Op: raw[0], HType: raw[1], HLen: raw[2], Hops: raw[3],
		XID:   binary.BigEndian.Uint32(raw[4:8]),
		Secs:  binary.BigEndian.Uint16(raw[8:10]),
		Flags: binary.BigEndian.Uint16(raw[10:12]),
	}
	copy(message.CIAddr[:], raw[12:16])
	copy(message.YIAddr[:], raw[16:20])
	copy(message.SIAddr[:], raw[20:24])
	copy(message.GIAddr[:], raw[24:28])
	copy(message.CHAddr[:], raw[28:44])
	body := raw[dhcpHeaderLength:]
	for len(body) > 0 {
		code := body[0]
		if code == dhcpOptionPad {
			body = body[1:]
			continue
		}
		if code == dhcpOptionEnd {
			break
		}
		if len(body) < 2 {
			return DHCPMessage{}, fmt.Errorf("%w: truncated dhcp option", ErrInvalid)
		}
		length := int(body[1])
		if length < 1 || len(body) < 2+length {
			return DHCPMessage{}, fmt.Errorf("%w: invalid dhcp option length", ErrInvalid)
		}
		message.Options = append(message.Options, DHCPOption{
			Code: code, Value: append([]byte(nil), body[2:2+length]...),
		})
		body = body[2+length:]
	}
	return message, nil
}

func (m DHCPMessage) option(code byte) ([]byte, bool) {
	for _, option := range m.Options {
		if option.Code == code {
			return option.Value, true
		}
	}
	return nil, false
}

func (m DHCPMessage) messageType() (byte, bool) {
	value, ok := m.option(dhcpOptionMessageType)
	if !ok || len(value) != 1 {
		return 0, false
	}
	return value[0], true
}

func (m DHCPMessage) clientID() string {
	value, ok := m.option(dhcpOptionClientID)
	if !ok {
		return ""
	}
	return string(value)
}

func dhcpOption(code byte, value []byte) DHCPOption {
	return DHCPOption{Code: code, Value: append([]byte(nil), value...)}
}

// DHCPFault 是 DHCP 强制测试替身的故障注入类型。
type DHCPFault string

const (
	DHCPFaultNone    DHCPFault = ""
	DHCPFaultReject  DHCPFault = "REJECT"
	DHCPFaultTimeout DHCPFault = "TIMEOUT"
)

type dhcpLease struct {
	clientID  string
	address   string
	state     string
	leaseFrom time.Time
	leaseTo   time.Time
	client    *net.UDPAddr
	updatedAt time.Time
}

// DHCPServer 是 loopback UDP DHCPv4 测试替身：分配租约、响应 FORCERENEW/NAK 并支持阻断策略与回读。
type DHCPServer struct {
	conn  *net.UDPConn
	scope Scope
	now   func() time.Time

	mu              sync.Mutex
	leases          map[string]*dhcpLease
	blocked         map[string]bool
	offered         map[string]string
	fault           DHCPFault
	plan            []DHCPFault
	closed          bool
	onChange        func()
	forceRenewCount atomic.Uint64
	nakCount        atomic.Uint64
}

// NewDHCPServer 创建 loopback UDP DHCP 测试替身。
func NewDHCPServer(scope Scope, now func() time.Time) (*DHCPServer, error) {
	if now == nil {
		now = time.Now
	}
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		return nil, fmt.Errorf("admission: listen dhcp udp: %w", err)
	}
	return &DHCPServer{
		conn: conn, scope: scope, now: now,
		leases: make(map[string]*dhcpLease), blocked: make(map[string]bool),
		offered: make(map[string]string),
	}, nil
}

// Addr 返回测试替身监听地址。
func (s *DHCPServer) Addr() string {
	if s == nil || s.conn == nil {
		return ""
	}
	return s.conn.LocalAddr().String()
}

// SetFault 设置持续故障。
func (s *DHCPServer) SetFault(fault DHCPFault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fault = fault
}

// SetFaultPlan 设置按强制操作顺序消耗的故障序列。
func (s *DHCPServer) SetFaultPlan(faults ...DHCPFault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.plan = append([]DHCPFault(nil), faults...)
}

// ClearFaults 清除故障注入。
func (s *DHCPServer) ClearFaults() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fault = DHCPFaultNone
	s.plan = nil
}

func (s *DHCPServer) takeFaultLocked() DHCPFault {
	if len(s.plan) > 0 {
		fault := s.plan[0]
		s.plan = s.plan[1:]
		return fault
	}
	return s.fault
}

// Enforce 应用 DHCP 强制策略：阻断或恢复租约，并在存在租约时发送 FORCERENEW。
func (s *DHCPServer) Enforce(ctx context.Context, scope Scope, deviceIDHash string, blocked bool) error {
	if s == nil {
		return fmt.Errorf("%w: dhcp server not configured", ErrInvalid)
	}
	if err := validateScope(scope, s.scope); err != nil {
		return err
	}
	if deviceIDHash == "" {
		return fmt.Errorf("%w: device id hash required", ErrInvalid)
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w: %v", enforcement.ErrConnectTimeout, err)
	}
	s.mu.Lock()
	fault := s.takeFaultLocked()
	if fault == DHCPFaultReject {
		s.mu.Unlock()
		return fmt.Errorf("%w: dhcp force policy rejected", enforcement.ErrCommandRejected)
	}
	if fault == DHCPFaultTimeout {
		s.mu.Unlock()
		return fmt.Errorf("%w: dhcp force renew timeout", enforcement.ErrConnectTimeout)
	}
	s.blocked[deviceIDHash] = blocked
	var target *net.UDPAddr
	var lease *dhcpLease
	if existing, ok := s.leases[deviceIDHash]; ok {
		existing.state = "ACTIVE"
		if blocked {
			existing.state = "BLOCKED"
		}
		existing.updatedAt = s.now()
		if existing.client != nil {
			copied := *existing.client
			target = &copied
		}
		lease = existing
	}
	s.mu.Unlock()
	if s.onChange != nil {
		s.onChange()
	}
	if target != nil && lease != nil {
		if err := s.sendForceRenew(lease, target); err != nil {
			return err
		}
		s.forceRenewCount.Add(1)
	}
	return nil
}

func (s *DHCPServer) sendForceRenew(lease *dhcpLease, target *net.UDPAddr) error {
	message := DHCPMessage{
		Op: dhcpOpReply, HType: dhcpHTypeEther, XID: randomXID(),
		Options: []DHCPOption{
			dhcpOption(dhcpOptionMessageType, []byte{dhcpMessageForceRenew}),
			dhcpOption(dhcpOptionClientID, []byte(lease.clientID)),
			dhcpOption(dhcpOptionServerID, s.serverIP().To4()),
		},
	}
	copy(message.CHAddr[:], lease.clientID)
	raw, err := EncodeDHCP(message)
	if err != nil {
		return fmt.Errorf("%w: encode dhcp force renew: %v", enforcement.ErrCommandRejected, err)
	}
	if _, err := s.conn.WriteToUDP(raw, target); err != nil {
		return fmt.Errorf("%w: send dhcp force renew: %v", enforcement.ErrConnectTimeout, err)
	}
	return nil
}

// Readback 返回设备 DHCP 租约与策略回读。
func (s *DHCPServer) Readback(scope Scope, deviceIDHash string) (DHCPLeaseView, error) {
	if s == nil {
		return DHCPLeaseView{}, nil
	}
	if err := validateScope(scope, s.scope); err != nil {
		return DHCPLeaseView{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	blocked := s.blocked[deviceIDHash]
	lease, ok := s.leases[deviceIDHash]
	if !ok {
		return DHCPLeaseView{State: "NONE", Blocked: blocked}, nil
	}
	state := lease.state
	if blocked {
		state = "BLOCKED"
	}
	var leaseUntil *time.Time
	if !lease.leaseTo.IsZero() {
		value := lease.leaseTo
		leaseUntil = &value
	}
	return DHCPLeaseView{
		State:      state,
		Blocked:    blocked,
		Address:    lease.address,
		LeaseUntil: leaseUntil,
	}, nil
}

// Status 返回 DHCP 强制统计。
func (s *DHCPServer) Status() DHCPStatus {
	if s == nil {
		return DHCPStatus{}
	}
	s.mu.Lock()
	leases := len(s.leases)
	blocked := 0
	for _, value := range s.blocked {
		if value {
			blocked++
		}
	}
	s.mu.Unlock()
	return DHCPStatus{
		Leases: leases, Blocked: blocked,
		ForceRenews: s.forceRenewCount.Load(),
		Naks:        s.nakCount.Load(),
	}
}

// Run 处理 DHCP 报文直到上下文取消或连接关闭。
func (s *DHCPServer) Run(ctx context.Context) error {
	if s == nil || s.conn == nil {
		return errors.New("admission: dhcp server not initialized")
	}
	buffer := make([]byte, 1500)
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
			return fmt.Errorf("admission: dhcp server read: %w", err)
		}
		s.handleMessage(buffer[:read], addr)
	}
}

func (s *DHCPServer) handleMessage(raw []byte, addr *net.UDPAddr) {
	message, err := DecodeDHCP(raw)
	if err != nil {
		return
	}
	messageType, ok := message.messageType()
	if !ok {
		return
	}
	clientID := strings.TrimSpace(message.clientID())
	if clientID == "" {
		return
	}
	switch messageType {
	case dhcpMessageDiscover:
		s.mu.Lock()
		address := s.allocateLocked(clientID)
		s.offered[clientID] = address
		s.mu.Unlock()
		if s.onChange != nil {
			s.onChange()
		}
		s.respond(message, addr, dhcpMessageOffer, address, false)
	case dhcpMessageRequest:
		s.mu.Lock()
		if s.blocked[clientID] {
			s.nakCount.Add(1)
			if lease, ok := s.leases[clientID]; ok {
				lease.state = "BLOCKED"
				lease.updatedAt = s.now()
			}
			s.mu.Unlock()
			if s.onChange != nil {
				s.onChange()
			}
			s.respond(message, addr, dhcpMessageNAK, "", false)
			return
		}
		address := s.offered[clientID]
		if requested, exists := message.option(dhcpOptionRequestedIP); exists && len(requested) == 4 {
			address = net.IP(requested).String()
		}
		if address == "" {
			if lease, ok := s.leases[clientID]; ok {
				address = lease.address
			}
		}
		if address == "" {
			address = s.allocateLocked(clientID)
		}
		now := s.now()
		lease, exists := s.leases[clientID]
		if !exists {
			lease = &dhcpLease{clientID: clientID}
			s.leases[clientID] = lease
		}
		copiedAddr := *addr
		lease.address = address
		lease.state = "ACTIVE"
		lease.leaseFrom = now
		lease.leaseTo = now.Add(dhcpDefaultLeaseSeconds * time.Second)
		lease.client = &copiedAddr
		lease.updatedAt = now
		s.mu.Unlock()
		if s.onChange != nil {
			s.onChange()
		}
		s.respond(message, addr, dhcpMessageACK, address, true)
	case dhcpMessageRelease:
		s.mu.Lock()
		delete(s.leases, clientID)
		s.mu.Unlock()
		if s.onChange != nil {
			s.onChange()
		}
	}
}

func (s *DHCPServer) allocateLocked(clientID string) string {
	if existing, ok := s.leases[clientID]; ok && existing.address != "" {
		return existing.address
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(s.scope.TenantID + "|" + s.scope.RegionID + "|" + clientID))
	used := make(map[string]bool, len(s.leases))
	for _, lease := range s.leases {
		if lease.address != "" {
			used[lease.address] = true
		}
	}
	host := int(hash.Sum32()%230) + 10
	for offset := 0; offset < 230; offset++ {
		candidateHost := ((host - 10 + offset) % 230) + 10
		candidate := fmt.Sprintf("198.51.100.%d", candidateHost)
		if !used[candidate] {
			return candidate
		}
	}
	return fmt.Sprintf("198.51.100.%d", host)
}

func (s *DHCPServer) respond(
	request DHCPMessage, addr *net.UDPAddr, messageType byte, address string, withLease bool,
) {
	response := DHCPMessage{
		Op: dhcpOpReply, HType: dhcpHTypeEther, XID: request.XID, CHAddr: request.CHAddr,
		Options: []DHCPOption{
			dhcpOption(dhcpOptionMessageType, []byte{messageType}),
			dhcpOption(dhcpOptionServerID, s.serverIP().To4()),
		},
	}
	if clientID, ok := request.option(dhcpOptionClientID); ok {
		response.Options = append(response.Options, dhcpOption(dhcpOptionClientID, clientID))
	}
	if messageType == dhcpMessageOffer || messageType == dhcpMessageACK {
		ip := net.ParseIP(address).To4()
		if ip != nil {
			copy(response.YIAddr[:], ip)
		}
	}
	if withLease {
		lease := make([]byte, 4)
		binary.BigEndian.PutUint32(lease, dhcpDefaultLeaseSeconds)
		response.Options = append(response.Options, dhcpOption(dhcpOptionLeaseTime, lease))
		response.Options = append(response.Options, dhcpOption(dhcpOptionSubnetMask, []byte{255, 255, 255, 0}))
	}
	raw, err := EncodeDHCP(response)
	if err != nil {
		return
	}
	_, _ = s.conn.WriteToUDP(raw, addr)
}

func (s *DHCPServer) serverIP() net.IP {
	if s != nil && s.conn != nil {
		if udpAddr, ok := s.conn.LocalAddr().(*net.UDPAddr); ok && udpAddr.IP != nil && !udpAddr.IP.IsUnspecified() {
			return udpAddr.IP
		}
	}
	return net.IPv4(127, 0, 0, 1)
}

// Close 关闭 DHCP UDP 监听。
func (s *DHCPServer) Close() error {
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

// DHCPLease 是 DHCP 客户端获取的租约结果。
type DHCPLease struct {
	Address    string
	LeaseUntil time.Time
}

// DHCPClient 是 loopback UDP DHCPv4 客户端测试替身，用于验证 DISCOVER/REQUEST/NAK/FORCERENEW 链路。
type DHCPClient struct {
	scope        Scope
	deviceIDHash string
	serverAddr   *net.UDPAddr
	conn         *net.UDPConn
	timeout      time.Duration
	offeredIP    net.IP
	leasedIP     net.IP
	leaseUntil   time.Time
}

// NewDHCPClient 创建绑定 loopback 的 DHCP 客户端测试替身。
func NewDHCPClient(scope Scope, deviceIDHash, serverAddr string) (*DHCPClient, error) {
	if strings.TrimSpace(deviceIDHash) == "" {
		return nil, fmt.Errorf("%w: device id hash required", ErrInvalid)
	}
	addr, err := net.ResolveUDPAddr("udp", serverAddr)
	if err != nil {
		return nil, fmt.Errorf("%w: resolve dhcp server: %v", ErrInvalid, err)
	}
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		return nil, fmt.Errorf("admission: listen dhcp client: %w", err)
	}
	return &DHCPClient{
		scope: scope, deviceIDHash: deviceIDHash, serverAddr: addr, conn: conn,
		timeout: 500 * time.Millisecond,
	}, nil
}

// Acquire 执行 DISCOVER/OFFER/REQUEST/ACK 获取 DHCP 租约。
func (c *DHCPClient) Acquire(ctx context.Context) (DHCPLease, error) {
	discover := c.message(dhcpMessageDiscover)
	response, err := c.exchange(ctx, discover, dhcpMessageOffer, dhcpMessageNAK)
	if err != nil {
		return DHCPLease{}, err
	}
	if messageType, _ := response.messageType(); messageType == dhcpMessageNAK {
		return DHCPLease{}, ErrDHCPRejected
	}
	c.offeredIP = net.IP(append([]byte(nil), response.YIAddr[:]...))
	return c.requestLease(ctx, c.offeredIP)
}

// Request 在 FORCERENEW 后重新请求租约；阻断策略下返回 ErrDHCPRejected（NAK）。
func (c *DHCPClient) Request(ctx context.Context) (DHCPLease, error) {
	ip := c.leasedIP
	if ip == nil {
		ip = c.offeredIP
	}
	return c.requestLease(ctx, ip)
}

func (c *DHCPClient) requestLease(ctx context.Context, ip net.IP) (DHCPLease, error) {
	request := c.message(dhcpMessageRequest)
	if ip != nil && len(ip.To4()) == 4 {
		request.Options = append(request.Options, dhcpOption(dhcpOptionRequestedIP, ip.To4()))
	}
	request.Options = append(request.Options,
		dhcpOption(dhcpOptionServerID, c.serverAddr.IP.To4()))
	response, err := c.exchange(ctx, request, dhcpMessageACK, dhcpMessageNAK)
	if err != nil {
		return DHCPLease{}, err
	}
	messageType, _ := response.messageType()
	if messageType == dhcpMessageNAK {
		return DHCPLease{}, ErrDHCPRejected
	}
	c.leasedIP = net.IP(append([]byte(nil), response.YIAddr[:]...))
	c.offeredIP = c.leasedIP
	c.leaseUntil = time.Time{}
	if leaseRaw, ok := response.option(dhcpOptionLeaseTime); ok && len(leaseRaw) == 4 {
		seconds := binary.BigEndian.Uint32(leaseRaw)
		c.leaseUntil = time.Now().Add(time.Duration(seconds) * time.Second)
	}
	return DHCPLease{Address: c.leasedIP.String(), LeaseUntil: c.leaseUntil}, nil
}

// WaitForForceRenew 等待服务端发送的 DHCPFORCERENEW（RFC 3203）。
func (c *DHCPClient) WaitForForceRenew(ctx context.Context, timeout time.Duration) (bool, error) {
	if timeout <= 0 {
		timeout = c.timeout
	}
	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	buffer := make([]byte, 1500)
	for {
		_ = c.conn.SetReadDeadline(deadline)
		read, err := c.conn.Read(buffer)
		if err != nil {
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				return false, nil
			}
			return false, err
		}
		message, err := DecodeDHCP(buffer[:read])
		if err != nil {
			continue
		}
		if messageType, ok := message.messageType(); ok && messageType == dhcpMessageForceRenew {
			return true, nil
		}
	}
}

// Close 关闭客户端 UDP 连接。
func (c *DHCPClient) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

func (c *DHCPClient) message(messageType byte) DHCPMessage {
	return DHCPMessage{
		Op: dhcpOpRequest, HType: dhcpHTypeEther, HLen: 0, XID: randomXID(),
		Options: []DHCPOption{
			dhcpOption(dhcpOptionMessageType, []byte{messageType}),
			dhcpOption(dhcpOptionClientID, []byte(c.deviceIDHash)),
		},
	}
}

func (c *DHCPClient) exchange(
	ctx context.Context, message DHCPMessage, expectedTypes ...byte,
) (DHCPMessage, error) {
	raw, err := EncodeDHCP(message)
	if err != nil {
		return DHCPMessage{}, err
	}
	deadline := time.Now().Add(c.timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = c.conn.SetWriteDeadline(deadline)
	if _, err := c.conn.WriteToUDP(raw, c.serverAddr); err != nil {
		return DHCPMessage{}, fmt.Errorf("%w: %v", ErrDHCPTimeout, err)
	}
	_ = c.conn.SetReadDeadline(deadline)
	buffer := make([]byte, 1500)
	for {
		read, err := c.conn.Read(buffer)
		if err != nil {
			return DHCPMessage{}, fmt.Errorf("%w: %v", ErrDHCPTimeout, err)
		}
		response, err := DecodeDHCP(buffer[:read])
		if err != nil {
			continue
		}
		if response.XID != message.XID {
			continue
		}
		messageType, ok := response.messageType()
		if !ok {
			continue
		}
		for _, expected := range expectedTypes {
			if messageType == expected {
				return response, nil
			}
		}
	}
}

func randomXID() uint32 {
	var bytes [4]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return uint32(time.Now().UnixNano())
	}
	return binary.BigEndian.Uint32(bytes[:])
}

func validateScope(requested, configured Scope) error {
	if requested.TenantID == "" || requested.RegionID == "" {
		return fmt.Errorf("%w: tenant and region scope required", ErrInvalid)
	}
	if configured.TenantID == "" || configured.RegionID == "" {
		return fmt.Errorf("%w: configured scope required", ErrInvalid)
	}
	if requested.TenantID != configured.TenantID || requested.RegionID != configured.RegionID {
		return fmt.Errorf("%w: scope mismatch", ErrForbidden)
	}
	return nil
}
