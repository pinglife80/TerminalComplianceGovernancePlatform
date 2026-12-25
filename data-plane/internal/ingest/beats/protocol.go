// Package beats 解析 Beats/Lumberjack v2 协议帧（Filebeat/Logstash 转发）为可标准化事件字段（FR-ING-05/03）。
package beats

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

const (
	// Version2 是 Lumberjack v2 协议版本字节。
	Version2 = byte('2')
	// FrameWindow 是窗口大小帧（客户端握手）。
	FrameWindow = byte('W')
	// FrameData 是键值对数据帧。
	FrameData = byte('D')
	// FrameJSON 是 JSON 数据帧。
	FrameJSON = byte('J')
	// FrameCompressed 是 zlib 压缩数据帧。
	FrameCompressed = byte('C')
	// FrameAck 是服务端确认帧。
	FrameAck = byte('A')

	maxPayloadBytes    = 4 << 20
	maxInflatedBytes   = 16 << 20
	maxPairs           = 256
	maxKeyBytes        = 256
	maxValueBytes      = 1 << 20
	defaultReadBuffer  = 64 * 1024
	minimumFrameLength = 11
)

// Frame 是解码后的 Beats 协议帧；仅数据帧包含 Record。
type Frame struct {
	Type       byte
	Sequence   uint32
	WindowSize uint32
	Record     map[string]any
}

// Decoder 从流中逐个读取 Beats/Lumberjack v2 帧。
type Decoder struct {
	reader          io.Reader
	maxPayloadBytes int
}

func NewDecoder(reader io.Reader, maxPayloadBytes int) *Decoder {
	if maxPayloadBytes <= 0 {
		maxPayloadBytes = maxPayloadBytesDefault()
	}
	return &Decoder{reader: reader, maxPayloadBytes: maxPayloadBytes}
}

func maxPayloadBytesDefault() int {
	return maxPayloadBytes
}

// Next 读取下一个帧；窗口帧也作为独立帧返回，由调用方忽略后继续读取。
func (decoder *Decoder) Next() (Frame, error) {
	var header [2]byte
	if _, err := io.ReadFull(decoder.reader, header[:]); err != nil {
		return Frame{}, err
	}
	if header[0] != Version2 {
		return Frame{}, fmt.Errorf("beats: unsupported protocol version 0x%02x", header[0])
	}
	frameType := header[1]
	switch frameType {
	case FrameWindow:
		window, err := readUint32(decoder.reader)
		if err != nil {
			return Frame{}, fmt.Errorf("beats: invalid window frame: %w", err)
		}
		return Frame{Type: FrameWindow, WindowSize: window}, nil
	case FrameData, FrameJSON, FrameCompressed:
		var rest [8]byte
		if _, err := io.ReadFull(decoder.reader, rest[:]); err != nil {
			return Frame{}, fmt.Errorf("beats: truncated frame header: %w", err)
		}
		sequence := binary.BigEndian.Uint32(rest[0:4])
		length := binary.BigEndian.Uint32(rest[4:8])
		if int(length) < 0 || int(length) > decoder.maxPayloadBytes {
			return Frame{}, fmt.Errorf("beats: frame payload length %d exceeds limit %d", length, decoder.maxPayloadBytes)
		}
		payload := make([]byte, length)
		if _, err := io.ReadFull(decoder.reader, payload); err != nil {
			return Frame{}, fmt.Errorf("beats: truncated frame payload: %w", err)
		}
		record, err := decodeFrameRecord(frameType, payload, decoder.maxPayloadBytes)
		if err != nil {
			return Frame{}, err
		}
		return Frame{Type: frameType, Sequence: sequence, Record: record}, nil
	default:
		return Frame{}, fmt.Errorf("beats: unsupported frame type 0x%02x", frameType)
	}
}

func readUint32(reader io.Reader) (uint32, error) {
	var buffer [4]byte
	if _, err := io.ReadFull(reader, buffer[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(buffer[:]), nil
}

func decodeFrameRecord(frameType byte, payload []byte, maxPayload int) (map[string]any, error) {
	switch frameType {
	case FrameData:
		return ParsePairs(payload)
	case FrameJSON:
		return parseJSONObject(payload)
	case FrameCompressed:
		inflated, err := inflate(payload, maxInflatedBytes)
		if err != nil {
			return nil, err
		}
		if record, err := parseJSONObject(inflated); err == nil {
			return record, nil
		}
		return ParsePairs(inflated)
	default:
		return nil, fmt.Errorf("beats: unsupported data frame 0x%02x", frameType)
	}
}

func parseJSONObject(payload []byte) (map[string]any, error) {
	trimmed := bytes.TrimSpace(payload)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, errors.New("beats: JSON frame must be an object")
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	record := map[string]any{}
	if err := decoder.Decode(&record); err != nil {
		return nil, fmt.Errorf("beats: invalid JSON frame: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return nil, errors.New("beats: trailing data after JSON frame")
	}
	if len(record) == 0 {
		return nil, errors.New("beats: empty JSON frame")
	}
	return record, nil
}

// ParsePairs 解析 Lumberjack 键值对载荷（每对为 keyLen(4BE)+key+valueLen(4BE)+value）。
func ParsePairs(data []byte) (map[string]any, error) {
	record := map[string]any{}
	pos := 0
	for pos < len(data) {
		if len(record) >= maxPairs {
			return nil, errors.New("beats: too many key/value pairs")
		}
		key, err := readLengthPrefixed(data, &pos, maxKeyBytes)
		if err != nil {
			return nil, fmt.Errorf("beats: invalid pair key: %w", err)
		}
		value, err := readLengthPrefixed(data, &pos, maxValueBytes)
		if err != nil {
			return nil, fmt.Errorf("beats: invalid pair value: %w", err)
		}
		keyText := string(key)
		if keyText == "" {
			return nil, errors.New("beats: empty pair key")
		}
		if _, exists := record[keyText]; exists {
			return nil, fmt.Errorf("beats: duplicate pair key %q", keyText)
		}
		record[keyText] = string(value)
	}
	if len(record) == 0 {
		return nil, errors.New("beats: empty data frame")
	}
	return record, nil
}

func readLengthPrefixed(data []byte, pos *int, limit int) ([]byte, error) {
	if *pos+4 > len(data) {
		return nil, errors.New("truncated length prefix")
	}
	length := int(binary.BigEndian.Uint32(data[*pos : *pos+4]))
	*pos += 4
	if length < 0 || length > limit {
		return nil, fmt.Errorf("length %d exceeds limit %d", length, limit)
	}
	if *pos+length > len(data) {
		return nil, errors.New("truncated value")
	}
	value := data[*pos : *pos+length]
	*pos += length
	return value, nil
}

func inflate(data []byte, limit int) ([]byte, error) {
	reader, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("beats: invalid zlib payload: %w", err)
	}
	defer reader.Close()
	inflated, err := io.ReadAll(io.LimitReader(reader, int64(limit)+1))
	if err != nil {
		return nil, fmt.Errorf("beats: inflate zlib payload: %w", err)
	}
	if len(inflated) > limit {
		return nil, errors.New("beats: inflated payload exceeds limit")
	}
	return inflated, nil
}

// EncodeAck 编码服务端确认帧（version '2' + 'A' + 4 字节序号）。
func EncodeAck(sequence uint32) []byte {
	return []byte{
		Version2, FrameAck,
		byte(sequence >> 24), byte(sequence >> 16), byte(sequence >> 8), byte(sequence),
	}
}
