package snmp

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"time"
)

const (
	pduTagTrapV1        = 0xA4
	pduTagInformRequest = 0xA6
	pduTagTrapV2        = 0xA7

	usmSecurityModel = 3
)

const (
	oidSysDescr           = "1.3.6.1.2.1.1.1.0"
	oidSysObjectID        = "1.3.6.1.2.1.1.2.0"
	oidSysUpTime          = "1.3.6.1.2.1.1.3.0"
	oidSysContact         = "1.3.6.1.2.1.1.4.0"
	oidSysName            = "1.3.6.1.2.1.1.5.0"
	oidSysLocation        = "1.3.6.1.2.1.1.6.0"
	oidSnmpTrapOID        = "1.3.6.1.6.3.1.1.4.1.0"
	oidSnmpTrapEnterprise = "1.3.6.1.6.3.1.1.4.3.0"
	oidSnmpTrapAddress    = "1.3.6.1.6.3.18.1.3.0"
)

// Message 是解析后的 SNMP 报文及其认证上下文；Community/认证口令仅用于鉴权，不写入事件字段。
type Message struct {
	Version       string
	Community     string
	UserName      string
	EngineID      []byte
	EngineBoots   int64
	EngineTime    int64
	Authenticated bool
	Encrypted     bool
	Record        map[string]any
}

// ParseTrap 解析未配置 USM 凭据时的 SNMP v1/v2c Trap/Inform 与 v3 noAuthNoPriv Trap/Inform；
// v3 authNoPriv/authPriv 报文需通过 ParseTrapSecured 校验，未校验路径直接拒绝。
func ParseTrap(packet []byte, remote net.IP, receivedAt time.Time) (Message, error) {
	return parseTrap(packet, remote, receivedAt, nil)
}

// ParseTrapSecured 解析并校验 SNMP 报文：v1/v2c 常量时间比对团体字，v3 校验用户名并按配置执行
// USM authNoPriv（HMAC-MD5/SHA/SHA224/SHA256/SHA384/SHA512）或 authPriv（AES-128-CFB/DES-CBC/3DES-CBC）认证与解密。
func ParseTrapSecured(packet []byte, remote net.IP, receivedAt time.Time, security Security) (Message, error) {
	return parseTrap(packet, remote, receivedAt, &security)
}

func parseTrap(packet []byte, remote net.IP, receivedAt time.Time, security *Security) (Message, error) {
	root, next, err := parseBER(packet, 0, 0)
	if err != nil {
		return Message{}, err
	}
	if next != len(packet) {
		return Message{}, errors.New("snmp: trailing bytes after message")
	}
	if err := requireSequence(root, 3); err != nil {
		return Message{}, err
	}
	versionNumber, err := parseBERInteger(root.children[0])
	if err != nil {
		return Message{}, err
	}
	var (
		versionName   string
		community     string
		userName      string
		contextName   string
		pdu           berValue
		engineID      []byte
		engineBoots   int64
		engineTime    int64
		authenticated bool
		encrypted     bool
	)
	switch versionNumber {
	case 0, 1:
		if len(root.children) != 3 {
			return Message{}, errors.New("snmp: invalid v1/v2c message structure")
		}
		if versionNumber == 0 {
			versionName = "v1"
		} else {
			versionName = "v2c"
		}
		if root.children[1].tag != berTagOctetString {
			return Message{}, errors.New("snmp: community must be an octet string")
		}
		community = string(root.children[1].data)
		if security != nil && (security.Community == "" ||
			subtle.ConstantTimeCompare([]byte(community), []byte(security.Community)) != 1) {
			return Message{}, errors.New("snmp: community mismatch")
		}
		pdu = root.children[2]
	case 3:
		if len(root.children) != 4 {
			return Message{}, errors.New("snmp: invalid v3 message structure")
		}
		versionName = "v3"
		header := root.children[1]
		if err := requireSequence(header, 4); err != nil {
			return Message{}, fmt.Errorf("snmp: v3 header: %w", err)
		}
		if _, err := parseBERInteger(header.children[0]); err != nil {
			return Message{}, err
		}
		if _, err := parseBERInteger(header.children[1]); err != nil {
			return Message{}, err
		}
		flags := header.children[2]
		if flags.tag != berTagOctetString || len(flags.data) != 1 {
			return Message{}, errors.New("snmp: invalid v3 msgFlags")
		}
		authFlag := flags.data[0]&0x01 != 0
		privFlag := flags.data[0]&0x02 != 0
		if privFlag && !authFlag {
			return Message{}, errors.New("snmp: v3 privacy requires authentication")
		}
		securityModel, err := parseBERInteger(header.children[3])
		if err != nil {
			return Message{}, err
		}
		if securityModel != usmSecurityModel {
			return Message{}, errors.New("snmp: unsupported v3 security model")
		}
		securityParameters := root.children[2]
		if securityParameters.tag != berTagOctetString {
			return Message{}, errors.New("snmp: invalid v3 security parameters")
		}
		usm, usmEnd, err := parseBERAt(securityParameters.data, 0, 0, securityParameters.dataStart)
		if err != nil {
			return Message{}, err
		}
		if usmEnd != len(securityParameters.data) {
			return Message{}, errors.New("snmp: trailing data in v3 security parameters")
		}
		if err := requireSequence(usm, 6); err != nil {
			return Message{}, fmt.Errorf("snmp: v3 USM parameters: %w", err)
		}
		for index, child := range usm.children {
			switch index {
			case 1, 2:
				if child.tag != berTagInteger {
					return Message{}, errors.New("snmp: invalid v3 USM parameters")
				}
			default:
				if child.tag != berTagOctetString {
					return Message{}, errors.New("snmp: invalid v3 USM parameters")
				}
			}
		}
		engineID = append([]byte(nil), usm.children[0].data...)
		if len(engineID) == 0 || len(engineID) > 32 {
			return Message{}, errors.New("snmp: invalid v3 USM engine ID")
		}
		if engineBoots, err = parseBERInteger(usm.children[1]); err != nil {
			return Message{}, err
		}
		if engineTime, err = parseBERInteger(usm.children[2]); err != nil {
			return Message{}, err
		}
		if engineBoots < 0 || engineTime < 0 {
			return Message{}, errors.New("snmp: invalid v3 USM engine time")
		}
		userName = decodeDisplayString(usm.children[3].data)
		messageData := root.children[3]
		if security == nil {
			if authFlag || privFlag {
				return Message{}, errors.New("snmp: v3 authentication requires security configuration")
			}
			if len(usm.children[4].data) != 0 || len(usm.children[5].data) != 0 {
				return Message{}, errors.New("snmp: v3 auth/priv parameters are not supported")
			}
			if messageData.tag == berTagOctetString {
				return Message{}, errors.New("snmp: v3 encrypted payload is not supported")
			}
			contextName, pdu, err = parseScopedPDU(messageData)
			if err != nil {
				return Message{}, err
			}
		} else {
			if security.V3User == "" {
				return Message{}, errors.New("snmp: v3 user not configured")
			}
			if authFlag {
				if security.V3AuthPassphrase == "" {
					return Message{}, errors.New("snmp: v3 authentication passphrase not configured")
				}
				if err := verifyUSMAuthentication(packet, usm, *security, engineID); err != nil {
					return Message{}, err
				}
				authenticated = true
			} else {
				if security.V3AuthPassphrase != "" {
					return Message{}, errors.New("snmp: v3 authentication required")
				}
				if subtle.ConstantTimeCompare(usm.children[3].data, []byte(security.V3User)) != 1 {
					return Message{}, errors.New("snmp: v3 user mismatch")
				}
				if len(usm.children[4].data) != 0 || len(usm.children[5].data) != 0 {
					return Message{}, errors.New("snmp: v3 auth/priv parameters are not supported")
				}
			}
			if privFlag {
				if security.V3PrivPassphrase == "" {
					return Message{}, errors.New("snmp: v3 privacy passphrase not configured")
				}
				if messageData.tag != berTagOctetString {
					return Message{}, errors.New("snmp: v3 encrypted payload must be an octet string")
				}
				plaintext, err := decryptUSMScopedPDU(
					messageData.data, *security, engineID, engineBoots, engineTime, usm.children[5].data,
				)
				if err != nil {
					return Message{}, err
				}
				scoped, scopedEnd, err := parseBER(plaintext, 0, 0)
				if err != nil {
					return Message{}, err
				}
				if scopedEnd != len(plaintext) {
					padding := plaintext[scopedEnd:]
					if !usmPrivacyAllowsPadding(*security) || len(padding) >= 8 || !allZeroBytes(padding) {
						return Message{}, errors.New("snmp: trailing bytes after v3 scoped PDU")
					}
				}
				contextName, pdu, err = parseScopedPDU(scoped)
				if err != nil {
					return Message{}, err
				}
				encrypted = true
			} else {
				if security.V3PrivPassphrase != "" {
					return Message{}, errors.New("snmp: v3 privacy required")
				}
				contextName, pdu, err = parseScopedPDU(messageData)
				if err != nil {
					return Message{}, err
				}
			}
		}
	default:
		return Message{}, fmt.Errorf("snmp: unsupported version %d", versionNumber)
	}

	record := map[string]any{
		"time":         receivedAt.UTC().Format(time.RFC3339Nano),
		"snmp.version": versionName,
	}
	if userName != "" {
		record["snmp.user_name"] = userName
	}
	if contextName != "" {
		record["snmp.context_name"] = contextName
	}
	agentAddress, err := parsePDU(pdu, record)
	if err != nil {
		return Message{}, err
	}
	if remote != nil && (remote.IsGlobalUnicast() || remote.IsPrivate() || remote.IsLoopback()) {
		record["snmp.peer_ip"] = remote.String()
	}
	if sysName, ok := record["snmp.sys_name"].(string); ok && sysName != "" {
		record["sysname"] = sysName
		record["source"] = sysName
	} else if agentAddress != "" {
		record["snmp.agent_addr"] = agentAddress
		record["source"] = agentAddress
	} else if remote != nil {
		if ipv4 := remote.To4(); ipv4 != nil && !ipv4.Equal(net.IPv4zero) {
			record["source"] = ipv4.String()
		}
	}
	return Message{
		Version: versionName, Community: community, UserName: userName,
		EngineID: engineID, EngineBoots: engineBoots, EngineTime: engineTime,
		Authenticated: authenticated, Encrypted: encrypted, Record: record,
	}, nil
}

func allZeroBytes(data []byte) bool {
	for _, value := range data {
		if value != 0 {
			return false
		}
	}
	return true
}

func parseScopedPDU(messageData berValue) (string, berValue, error) {
	if err := requireSequence(messageData, 3); err != nil {
		return "", berValue{}, fmt.Errorf("snmp: v3 scoped PDU: %w", err)
	}
	if messageData.children[0].tag != berTagOctetString || messageData.children[1].tag != berTagOctetString {
		return "", berValue{}, errors.New("snmp: invalid v3 scoped PDU")
	}
	return decodeDisplayString(messageData.children[1].data), messageData.children[2], nil
}

func parsePDU(pdu berValue, record map[string]any) (string, error) {
	switch pdu.tag {
	case pduTagTrapV1:
		if len(pdu.children) != 6 {
			return "", errors.New("snmp: invalid v1 trap PDU")
		}
		enterprise, err := parseBEROID(pdu.children[0])
		if err != nil {
			return "", err
		}
		agentAddress := ""
		if pdu.children[1].tag == berTagIPAddress && len(pdu.children[1].data) == 4 {
			agentAddress = net.IP(pdu.children[1].data).String()
		}
		genericTrap, err := parseBERInteger(pdu.children[2])
		if err != nil {
			return "", err
		}
		specificTrap, err := parseBERInteger(pdu.children[3])
		if err != nil {
			return "", err
		}
		uptime, err := parseBERUnsigned(pdu.children[4])
		if err != nil {
			return "", err
		}
		record["snmp.pdu_type"] = "TRAP_V1"
		record["snmp.trap_enterprise"] = enterprise
		record["snmp.generic_trap"] = genericTrap
		record["snmp.specific_trap"] = specificTrap
		record["snmp.sys_uptime"] = uptime
		if err := parseVarBinds(pdu.children[5], record); err != nil {
			return "", err
		}
		return agentAddress, nil
	case pduTagTrapV2, pduTagInformRequest:
		if len(pdu.children) != 4 {
			return "", errors.New("snmp: invalid v2 trap/inform PDU")
		}
		requestID, err := parseBERInteger(pdu.children[0])
		if err != nil {
			return "", err
		}
		errorStatus, err := parseBERInteger(pdu.children[1])
		if err != nil {
			return "", err
		}
		errorIndex, err := parseBERInteger(pdu.children[2])
		if err != nil {
			return "", err
		}
		if pdu.tag == pduTagTrapV2 {
			record["snmp.pdu_type"] = "TRAP_V2"
		} else {
			record["snmp.pdu_type"] = "INFORM_REQUEST"
		}
		record["snmp.request_id"] = requestID
		record["snmp.error_status"] = errorStatus
		record["snmp.error_index"] = errorIndex
		if err := parseVarBinds(pdu.children[3], record); err != nil {
			return "", err
		}
		return "", nil
	default:
		return "", fmt.Errorf("snmp: unsupported PDU type 0x%02x", pdu.tag)
	}
}

func parseVarBinds(list berValue, record map[string]any) error {
	if list.tag != berTagSequence {
		return errors.New("snmp: variable bindings must be a sequence")
	}
	varbinds := make(map[string]any, len(list.children))
	for _, item := range list.children {
		if item.tag != berTagSequence || len(item.children) != 2 {
			return errors.New("snmp: invalid variable binding")
		}
		oid, err := parseBEROID(item.children[0])
		if err != nil {
			return err
		}
		value, err := decodeBERValue(item.children[1])
		if err != nil {
			return err
		}
		varbinds[oid] = value
		applyKnownOID(oid, value, record)
	}
	if len(varbinds) > 0 {
		record["snmp.varbinds"] = varbinds
	}
	return nil
}

func applyKnownOID(oid string, value any, record map[string]any) {
	switch oid {
	case oidSysDescr:
		record["snmp.sys_descr"] = value
	case oidSysObjectID:
		record["snmp.sys_object_id"] = value
	case oidSysUpTime:
		record["snmp.sys_uptime"] = value
	case oidSysContact:
		record["snmp.sys_contact"] = value
	case oidSysName:
		record["snmp.sys_name"] = value
	case oidSysLocation:
		record["snmp.sys_location"] = value
	case oidSnmpTrapOID:
		record["snmp.trap_oid"] = value
	case oidSnmpTrapEnterprise:
		record["snmp.trap_enterprise"] = value
	case oidSnmpTrapAddress:
		record["snmp.trap_agent_addr"] = value
	}
}
