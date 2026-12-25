// Package tacacs 解析 TACACS+ 计费请求报文为可标准化 JSON 事件（FR-ING-01 原生接入）。
package tacacs

import (
	"crypto/md5"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

const (
	headerLength        = 12
	majorVersionTACACS  = 0xC
	typeAccounting      = 3
	flagUnencrypted     = 0x01
	maxBodyLength       = 65535
	maxArguments        = 64
	maxFieldTextLength  = 512
	acctRequestMinBytes = 9
)

var typeNames = map[byte]string{
	1: "AUTHENTICATION",
	2: "AUTHORIZATION",
	3: "ACCOUNTING",
}

// ParseAccountingRequest 校验 TACACS+ 计费请求头并解密、解析正文；仅接受已加密的
// Accounting-Request（type=3），未加密报文与其它类型明确拒绝。
func ParseAccountingRequest(
	packet []byte, secret string, remote net.IP, receivedAt time.Time,
) (map[string]any, error) {
	if secret == "" {
		return nil, errors.New("tacacs: shared secret is required")
	}
	if len(packet) < headerLength {
		return nil, errors.New("tacacs: packet too short")
	}
	version := packet[0]
	packetType := packet[1]
	seqNo := packet[2]
	flags := packet[3]
	sessionID := packet[4:8]
	dataLength := int(binary.BigEndian.Uint32(packet[8:12]))
	if version>>4 != majorVersionTACACS {
		return nil, fmt.Errorf("tacacs: unsupported major version 0x%02x", version)
	}
	if flags&flagUnencrypted != 0 {
		return nil, errors.New("tacacs: unencrypted packet is not accepted")
	}
	if packetType != typeAccounting {
		return nil, fmt.Errorf("tacacs: unsupported packet type %d", packetType)
	}
	if dataLength < acctRequestMinBytes || dataLength > maxBodyLength {
		return nil, errors.New("tacacs: invalid body length")
	}
	if len(packet) != headerLength+dataLength {
		return nil, errors.New("tacacs: body length mismatch")
	}
	body := cryptBody(packet[headerLength:], sessionID, secret, version, seqNo)
	if len(body) < acctRequestMinBytes {
		return nil, errors.New("tacacs: truncated accounting body")
	}
	acctFlags := body[0]
	authenMethod := body[1]
	privLevel := body[2]
	authenType := body[3]
	authenService := body[4]
	userLength := int(body[5])
	portLength := int(body[6])
	remoteLength := int(body[7])
	argCount := int(body[8])
	if argCount > maxArguments {
		return nil, errors.New("tacacs: too many accounting arguments")
	}
	offset := acctRequestMinBytes
	required := offset + userLength + portLength + remoteLength
	if required > len(body) {
		return nil, errors.New("tacacs: truncated accounting fields")
	}
	user := cleanText(body[offset : offset+userLength])
	offset += userLength
	port := cleanText(body[offset : offset+portLength])
	offset += portLength
	remoteAddress := cleanText(body[offset : offset+remoteLength])
	offset += remoteLength
	arguments := make([]string, 0, argCount)
	argumentMap := make(map[string]string, argCount)
	for index := 0; index < argCount; index++ {
		if offset >= len(body) {
			return nil, errors.New("tacacs: truncated accounting argument length")
		}
		argLength := int(body[offset])
		offset++
		if offset+argLength > len(body) {
			return nil, errors.New("tacacs: truncated accounting argument")
		}
		arg := cleanText(body[offset : offset+argLength])
		offset += argLength
		arguments = append(arguments, arg)
		if key, value, found := strings.Cut(arg, "="); found {
			key = strings.TrimSpace(key)
			if key != "" {
				argumentMap[key] = strings.TrimSpace(value)
			}
		}
	}
	if offset != len(body) {
		return nil, errors.New("tacacs: trailing bytes in accounting body")
	}
	record := map[string]any{
		"time":                  receivedAt.UTC().Format(time.RFC3339Nano),
		"tacacs.type":           typeNames[packetType],
		"tacacs.seq_no":         uint64(seqNo),
		"tacacs.header_flags":   uint64(flags),
		"tacacs.flags":          uint64(acctFlags),
		"tacacs.authen_method":  uint64(authenMethod),
		"tacacs.priv_lvl":       uint64(privLevel),
		"tacacs.authen_type":    uint64(authenType),
		"tacacs.authen_service": uint64(authenService),
		"tacacs.user":           user,
		"tacacs.port":           port,
		"tacacs.rem_addr":       remoteAddress,
		"tacacs.args":           arguments,
		"tacacs.arguments":      argumentMap,
	}
	if user != "" {
		record["account"] = user
	}
	if acctFlags&0x02 != 0 {
		record["tacacs.accounting_start"] = true
	}
	if acctFlags&0x04 != 0 {
		record["tacacs.accounting_stop"] = true
	}
	if acctFlags&0x08 != 0 {
		record["tacacs.accounting_watchdog"] = true
	}
	if acctFlags&0x01 != 0 {
		record["tacacs.accounting_more"] = true
	}
	if service := argumentMap["service"]; service != "" {
		record["tacacs.service"] = service
	}
	if cmd := argumentMap["cmd"]; cmd != "" {
		record["tacacs.cmd"] = cmd
	}
	if taskID := argumentMap["task_id"]; taskID != "" {
		record["tacacs.task_id"] = taskID
	}
	if startTime, ok := argumentMap["start_time"]; ok {
		record["tacacs.start_time"] = startTime
	}
	if elapsed, ok := argumentMap["elapsed_time"]; ok {
		record["tacacs.elapsed_time"] = elapsed
	}
	if remote != nil && !remote.IsUnspecified() {
		record["source"] = remote.String()
		record["tacacs.peer_ip"] = remote.String()
	} else if remoteAddress != "" {
		record["source"] = remoteAddress
	}
	return record, nil
}

// cryptBody 按 TACACS+ 规范使用共享密钥与 MD5 链对正文字节做异或混淆（加解密同一操作）。
func cryptBody(body, sessionID []byte, secret string, version, seqNo byte) []byte {
	base := make([]byte, 0, len(sessionID)+len(secret)+2)
	base = append(base, sessionID...)
	base = append(base, []byte(secret)...)
	base = append(base, version, seqNo)
	// TACACS+ 协议固定使用 MD5 链式混淆。
	pad := md5.Sum(base) // lgtm[go/weak-sensitive-data-hashing]
	crypted := make([]byte, len(body))
	for offset := 0; offset < len(body); offset += 16 {
		blockLength := 16
		if remaining := len(body) - offset; remaining < blockLength {
			blockLength = remaining
		}
		for index := 0; index < blockLength; index++ {
			crypted[offset+index] = body[offset+index] ^ pad[index]
		}
		next := make([]byte, 0, len(pad)+len(base))
		next = append(next, pad[:]...)
		next = append(next, base...)
		pad = md5.Sum(next)
	}
	return crypted
}

func cleanText(value []byte) string {
	text := strings.TrimSpace(strings.Map(func(char rune) rune {
		if char < 0x20 || char == 0x7f {
			return -1
		}
		return char
	}, string(value)))
	if len(text) > maxFieldTextLength {
		text = text[:maxFieldTextLength]
	}
	return text
}
