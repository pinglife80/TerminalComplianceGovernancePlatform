// Package fluent 解析 Fluentd Forward v1 协议（msgpack 流）为可标准化事件字段（FR-ING-03）。
package fluent

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

const (
	maxCollectionLength = 65536
	maxDepth            = 32
	maxStringLength     = 4 << 20
)

// EventTime 是 msgpack 扩展类型 0（Fluent EventTime：4 字节秒 + 4 字节纳秒）。
type EventTime struct {
	Seconds uint32
	Nanos   uint32
}

// ExtValue 是未识别的 msgpack 扩展类型值。
type ExtValue struct {
	Type int8
	Data []byte
}

// Decoder 从流中逐个解码 msgpack 值；单对象读取字节数超过 maxBytes 时拒绝。
type Decoder struct {
	reader   io.Reader
	maxBytes int
	consumed int
	depth    int
}

func NewDecoder(reader io.Reader, maxBytes int) *Decoder {
	if maxBytes <= 0 {
		maxBytes = maxStringLength
	}
	return &Decoder{reader: reader, maxBytes: maxBytes}
}

// Decode 解码一个完整的 msgpack 值，并重置单对象字节计数。
func (decoder *Decoder) Decode() (any, error) {
	decoder.consumed = 0
	decoder.depth = 0
	return decoder.decodeValue()
}

func (decoder *Decoder) readByte() (byte, error) {
	if decoder.consumed >= decoder.maxBytes {
		return 0, errors.New("fluent: msgpack object exceeds size limit")
	}
	var buffer [1]byte
	if _, err := io.ReadFull(decoder.reader, buffer[:]); err != nil {
		return 0, err
	}
	decoder.consumed++
	return buffer[0], nil
}

func (decoder *Decoder) readN(length int) ([]byte, error) {
	if length < 0 || length > maxStringLength {
		return nil, fmt.Errorf("fluent: invalid msgpack length %d", length)
	}
	if decoder.consumed+length > decoder.maxBytes {
		return nil, errors.New("fluent: msgpack object exceeds size limit")
	}
	buffer := make([]byte, length)
	if _, err := io.ReadFull(decoder.reader, buffer); err != nil {
		return nil, err
	}
	decoder.consumed += length
	return buffer, nil
}

func (decoder *Decoder) readUint(length int) (uint64, error) {
	data, err := decoder.readN(length)
	if err != nil {
		return 0, err
	}
	var value uint64
	for _, item := range data {
		value = (value << 8) | uint64(item)
	}
	return value, nil
}

func (decoder *Decoder) decodeValue() (any, error) {
	if decoder.depth > maxDepth {
		return nil, errors.New("fluent: msgpack nesting too deep")
	}
	marker, err := decoder.readByte()
	if err != nil {
		return nil, err
	}
	switch {
	case marker <= 0x7f:
		return int64(marker), nil
	case marker >= 0xe0:
		return int64(int8(marker)), nil
	case marker >= 0x80 && marker <= 0x8f:
		return decoder.decodeMap(int(marker & 0x0f))
	case marker >= 0x90 && marker <= 0x9f:
		return decoder.decodeArray(int(marker & 0x0f))
	case marker >= 0xa0 && marker <= 0xbf:
		data, err := decoder.readN(int(marker & 0x1f))
		if err != nil {
			return nil, err
		}
		return string(data), nil
	}
	switch marker {
	case 0xc0:
		return nil, nil
	case 0xc2:
		return false, nil
	case 0xc3:
		return true, nil
	case 0xc4:
		length, err := decoder.readUint(1)
		if err != nil {
			return nil, err
		}
		return decoder.readN(int(length))
	case 0xc5:
		length, err := decoder.readUint(2)
		if err != nil {
			return nil, err
		}
		return decoder.readN(int(length))
	case 0xc6:
		length, err := decoder.readUint(4)
		if err != nil {
			return nil, err
		}
		if length > maxStringLength {
			return nil, errors.New("fluent: binary length exceeds limit")
		}
		return decoder.readN(int(length))
	case 0xc7:
		return decoder.decodeExt(1)
	case 0xc8:
		return decoder.decodeExt(2)
	case 0xc9:
		return decoder.decodeExt(4)
	case 0xca:
		bits, err := decoder.readUint(4)
		if err != nil {
			return nil, err
		}
		return float64(math.Float32frombits(uint32(bits))), nil
	case 0xcb:
		bits, err := decoder.readUint(8)
		if err != nil {
			return nil, err
		}
		return math.Float64frombits(bits), nil
	case 0xcc:
		return decoder.readUint(1)
	case 0xcd:
		return decoder.readUint(2)
	case 0xce:
		return decoder.readUint(4)
	case 0xcf:
		return decoder.readUint(8)
	case 0xd0:
		value, err := decoder.readUint(1)
		if err != nil {
			return nil, err
		}
		return int64(int8(value)), nil
	case 0xd1:
		value, err := decoder.readUint(2)
		if err != nil {
			return nil, err
		}
		return int64(int16(value)), nil
	case 0xd2:
		value, err := decoder.readUint(4)
		if err != nil {
			return nil, err
		}
		return int64(int32(value)), nil
	case 0xd3:
		value, err := decoder.readUint(8)
		if err != nil {
			return nil, err
		}
		return int64(value), nil
	case 0xd4:
		return decoder.decodeFixedExt(1)
	case 0xd5:
		return decoder.decodeFixedExt(2)
	case 0xd6:
		return decoder.decodeFixedExt(4)
	case 0xd7:
		return decoder.decodeFixedExt(8)
	case 0xd8:
		return decoder.decodeFixedExt(16)
	case 0xd9:
		length, err := decoder.readUint(1)
		if err != nil {
			return nil, err
		}
		data, err := decoder.readN(int(length))
		if err != nil {
			return nil, err
		}
		return string(data), nil
	case 0xda:
		length, err := decoder.readUint(2)
		if err != nil {
			return nil, err
		}
		data, err := decoder.readN(int(length))
		if err != nil {
			return nil, err
		}
		return string(data), nil
	case 0xdb:
		length, err := decoder.readUint(4)
		if err != nil {
			return nil, err
		}
		if length > maxStringLength {
			return nil, errors.New("fluent: string length exceeds limit")
		}
		data, err := decoder.readN(int(length))
		if err != nil {
			return nil, err
		}
		return string(data), nil
	case 0xdc:
		length, err := decoder.readUint(2)
		if err != nil {
			return nil, err
		}
		return decoder.decodeArray(int(length))
	case 0xdd:
		length, err := decoder.readUint(4)
		if err != nil {
			return nil, err
		}
		if length > maxCollectionLength {
			return nil, errors.New("fluent: array length exceeds limit")
		}
		return decoder.decodeArray(int(length))
	case 0xde:
		length, err := decoder.readUint(2)
		if err != nil {
			return nil, err
		}
		return decoder.decodeMap(int(length))
	case 0xdf:
		length, err := decoder.readUint(4)
		if err != nil {
			return nil, err
		}
		if length > maxCollectionLength {
			return nil, errors.New("fluent: map length exceeds limit")
		}
		return decoder.decodeMap(int(length))
	default:
		return nil, fmt.Errorf("fluent: unsupported msgpack marker 0x%02x", marker)
	}
}

func (decoder *Decoder) decodeArray(length int) ([]any, error) {
	if length < 0 || length > maxCollectionLength {
		return nil, errors.New("fluent: array length exceeds limit")
	}
	decoder.depth++
	defer func() { decoder.depth-- }()
	result := make([]any, 0, length)
	for index := 0; index < length; index++ {
		value, err := decoder.decodeValue()
		if err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, nil
}

func (decoder *Decoder) decodeMap(length int) (map[string]any, error) {
	if length < 0 || length > maxCollectionLength {
		return nil, errors.New("fluent: map length exceeds limit")
	}
	decoder.depth++
	defer func() { decoder.depth-- }()
	result := make(map[string]any, length)
	for index := 0; index < length; index++ {
		keyValue, err := decoder.decodeValue()
		if err != nil {
			return nil, err
		}
		var key string
		switch typed := keyValue.(type) {
		case string:
			key = typed
		case []byte:
			key = string(typed)
		default:
			return nil, errors.New("fluent: map key must be string")
		}
		value, err := decoder.decodeValue()
		if err != nil {
			return nil, err
		}
		result[key] = value
	}
	return result, nil
}

func (decoder *Decoder) decodeExt(lengthBytes int) (any, error) {
	length, err := decoder.readUint(lengthBytes)
	if err != nil {
		return nil, err
	}
	if length > maxStringLength {
		return nil, errors.New("fluent: ext length exceeds limit")
	}
	return decoder.decodeFixedExt(int(length))
}

func (decoder *Decoder) decodeFixedExt(length int) (any, error) {
	typeByte, err := decoder.readByte()
	if err != nil {
		return nil, err
	}
	data, err := decoder.readN(length)
	if err != nil {
		return nil, err
	}
	if int8(typeByte) == 0 && len(data) == 8 {
		return EventTime{
			Seconds: binary.BigEndian.Uint32(data[0:4]),
			Nanos:   binary.BigEndian.Uint32(data[4:8]),
		}, nil
	}
	return ExtValue{Type: int8(typeByte), Data: data}, nil
}

// decodeBytes 从内存字节中解码单个 msgpack 值，要求没有尾随多余字节。
func decodeBytes(data []byte, maxBytes int) (any, error) {
	decoder := NewDecoder(&byteReader{data: data}, maxBytes)
	value, err := decoder.Decode()
	if err != nil {
		return nil, err
	}
	if decoder.consumed != len(data) {
		return nil, errors.New("fluent: trailing bytes after msgpack object")
	}
	return value, nil
}

type byteReader struct {
	data []byte
	pos  int
}

func (reader *byteReader) Read(target []byte) (int, error) {
	if reader.pos >= len(reader.data) {
		return 0, io.EOF
	}
	copied := copy(target, reader.data[reader.pos:])
	reader.pos += copied
	return copied, nil
}

// EncodeAck 编码 Fluent Forward 确认帧 {"ack": chunk}。
func EncodeAck(chunk string) []byte {
	result := []byte{0x81}
	result = append(result, encodeString("ack")...)
	return append(result, encodeString(chunk)...)
}

func encodeString(text string) []byte {
	length := len(text)
	switch {
	case length <= 31:
		return append([]byte{byte(0xa0 | length)}, text...)
	case length <= 0xff:
		return append([]byte{0xd9, byte(length)}, text...)
	case length <= 0xffff:
		return append([]byte{0xda, byte(length >> 8), byte(length)}, text...)
	default:
		return append([]byte{0xdb, byte(length >> 24), byte(length >> 16), byte(length >> 8), byte(length)}, text...)
	}
}
