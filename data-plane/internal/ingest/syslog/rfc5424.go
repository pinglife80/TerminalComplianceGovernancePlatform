// Package syslog 实现 RFC5424 报文解析与 UDP/TCP 接入。
package syslog

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const maxPRI = 191

// Message 是 RFC5424 解析结果；空字符串表示报文中的 NILVALUE。
type Message struct {
	Facility         int
	Severity         int
	Timestamp        time.Time
	TimestampMissing bool
	Hostname         string
	AppName          string
	ProcID           string
	MsgID            string
	StructuredData   map[string]map[string]string
	Message          string
}

// ParseRFC5424 解析单条 RFC5424 报文。
func ParseRFC5424(input []byte) (Message, error) {
	line := strings.TrimSpace(string(input))
	if line == "" {
		return Message{}, fmt.Errorf("syslog: empty message")
	}
	msg := Message{StructuredData: map[string]map[string]string{}}
	rest, err := parsePRI(line, &msg)
	if err != nil {
		return Message{}, err
	}
	rest, err = parseVersion(rest)
	if err != nil {
		return Message{}, err
	}
	rest, err = parseTimestamp(rest, &msg)
	if err != nil {
		return Message{}, err
	}
	rest, err = parseHeaderFields(rest, &msg)
	if err != nil {
		return Message{}, err
	}
	msg.StructuredData, msg.Message, err = parseStructuredData(rest)
	if err != nil {
		return Message{}, err
	}
	return msg, nil
}

func parsePRI(line string, msg *Message) (string, error) {
	if line[0] != '<' {
		return "", fmt.Errorf("syslog: missing PRI")
	}
	end := strings.IndexByte(line, '>')
	if end < 0 {
		return "", fmt.Errorf("syslog: unterminated PRI")
	}
	pri, err := strconv.Atoi(line[1:end])
	if err != nil || pri < 0 || pri > maxPRI {
		return "", fmt.Errorf("syslog: invalid PRI %q", line[1:end])
	}
	msg.Facility = pri / 8
	msg.Severity = pri % 8
	return line[end+1:], nil
}

func parseVersion(rest string) (string, error) {
	next, version, err := cutToken(rest)
	if err != nil {
		return "", err
	}
	if version != "1" {
		return "", fmt.Errorf("syslog: unsupported version %q", version)
	}
	return next, nil
}

func parseTimestamp(rest string, msg *Message) (string, error) {
	next, value, err := cutToken(rest)
	if err != nil {
		return "", err
	}
	if value == "-" {
		msg.TimestampMissing = true
		return next, nil
	}
	timestamp, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return "", fmt.Errorf("syslog: invalid timestamp %q: %w", value, err)
	}
	msg.Timestamp = timestamp.UTC()
	return next, nil
}

func parseHeaderFields(rest string, msg *Message) (string, error) {
	fields := []*string{&msg.Hostname, &msg.AppName, &msg.ProcID, &msg.MsgID}
	for _, field := range fields {
		next, value, err := cutToken(rest)
		if err != nil {
			return "", err
		}
		if value != "-" {
			*field = value
		}
		rest = next
	}
	return rest, nil
}

func cutToken(input string) (string, string, error) {
	index := strings.IndexByte(input, ' ')
	if index <= 0 {
		return "", "", fmt.Errorf("syslog: missing header field")
	}
	return input[index+1:], input[:index], nil
}

func parseStructuredData(rest string) (map[string]map[string]string, string, error) {
	elements := map[string]map[string]string{}
	if rest == "" {
		return nil, "", fmt.Errorf("syslog: missing structured data")
	}
	if rest[0] == '-' {
		return elements, trimMessage(rest[1:]), nil
	}
	if rest[0] != '[' {
		return nil, "", fmt.Errorf("syslog: invalid structured data")
	}
	index := 0
	for index < len(rest) && rest[index] == '[' {
		consumed, id, params, err := parseSDElement(rest[index:])
		if err != nil {
			return nil, "", err
		}
		elements[id] = params
		index += consumed
	}
	if index == len(rest) {
		return elements, "", nil
	}
	if rest[index] != ' ' {
		return nil, "", fmt.Errorf("syslog: structured data must be followed by space")
	}
	return elements, trimMessage(rest[index:]), nil
}

func parseSDElement(input string) (int, string, map[string]string, error) {
	index := 1
	start := index
	for index < len(input) && input[index] != ' ' && input[index] != ']' {
		index++
	}
	if index == start {
		return 0, "", nil, fmt.Errorf("syslog: empty structured data id")
	}
	id := input[start:index]
	params := map[string]string{}
	for {
		if index >= len(input) {
			return 0, "", nil, fmt.Errorf("syslog: unterminated structured data")
		}
		if input[index] == ']' {
			return index + 1, id, params, nil
		}
		if input[index] != ' ' {
			return 0, "", nil, fmt.Errorf("syslog: invalid structured data element")
		}
		index++
		next, name, value, err := parseSDParam(input, index)
		if err != nil {
			return 0, "", nil, err
		}
		params[name] = value
		index = next
	}
}

func parseSDParam(input string, index int) (int, string, string, error) {
	start := index
	for index < len(input) && input[index] != '=' && input[index] != ']' {
		index++
	}
	if index == start {
		return 0, "", "", fmt.Errorf("syslog: empty structured data param")
	}
	if index >= len(input) || input[index] != '=' {
		return 0, "", "", fmt.Errorf("syslog: structured data param missing value")
	}
	name := input[start:index]
	index++
	if index >= len(input) || input[index] != '"' {
		return 0, "", "", fmt.Errorf("syslog: structured data param must be quoted")
	}
	index++
	var value strings.Builder
	for index < len(input) {
		switch input[index] {
		case '\\':
			index++
			if index >= len(input) {
				return 0, "", "", fmt.Errorf("syslog: dangling escape in structured data")
			}
			value.WriteByte(input[index])
			index++
		case '"':
			return index + 1, name, value.String(), nil
		case ']':
			return 0, "", "", fmt.Errorf("syslog: unescaped ] in structured data")
		default:
			value.WriteByte(input[index])
			index++
		}
	}
	return 0, "", "", fmt.Errorf("syslog: unterminated structured data param")
}

func trimMessage(input string) string {
	return strings.TrimPrefix(strings.TrimLeft(input, " "), "\uFEFF")
}
