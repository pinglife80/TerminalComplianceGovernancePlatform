package lists

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	csvColumnValue          = "value"
	csvColumnMatchType      = "matchtype"
	csvColumnSource         = "source"
	csvColumnReason         = "reason"
	csvColumnExpireAt       = "expireat"
	csvColumnEffectiveFrom  = "effectivefrom"
	csvColumnEffectiveUntil = "effectiveuntil"
)

type jsonImportRecord struct {
	Value          *string `json:"value"`
	MatchType      *string `json:"matchType"`
	Source         *string `json:"source"`
	Reason         *string `json:"reason"`
	ExpireAt       *string `json:"expireAt"`
	EffectiveFrom  *string `json:"effectiveFrom"`
	EffectiveUntil *string `json:"effectiveUntil"`
}

func parseImportContent(format ImportFormat, content string, maxRows int) ([]parsedRow, error) {
	content = strings.TrimPrefix(content, "\uFEFF")
	if strings.TrimSpace(content) == "" {
		return nil, fmt.Errorf("%w: 导入内容不能为空", ErrValidation)
	}
	switch format {
	case FormatCSV, FormatTSV:
		return parseDelimitedContent(format, content, maxRows)
	case FormatJSON:
		return parseJSONContent(content, maxRows)
	case FormatXLSX:
		return parseXLSXContent(content, maxRows)
	default:
		return nil, fmt.Errorf("%w: 不支持的导入格式", ErrValidation)
	}
}

func parseDelimitedContent(format ImportFormat, content string, maxRows int) ([]parsedRow, error) {
	reader := csv.NewReader(strings.NewReader(content))
	if format == FormatTSV {
		reader.Comma = '\t'
	}
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true

	var header []string
	rows := make([]parsedRow, 0)
	headerRead := false
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: CSV/TSV 解析失败", ErrValidation)
		}
		if !headerRead {
			header, err = normalizeCSVHeader(record)
			if err != nil {
				return nil, err
			}
			headerRead = true
			continue
		}
		if len(record) == 0 {
			continue
		}
		if len(rows) >= maxRows {
			return nil, fmt.Errorf("%w: 导入行数超过上限 %d", ErrValidation, maxRows)
		}
		line, _ := reader.FieldPos(0)
		if line <= 0 {
			line = len(rows) + 2
		}
		input, rowErr := parseDelimitedRecord(header, record, line)
		rows = append(rows, parsedRow{Row: line, Input: input, Err: rowErr})
	}
	if !headerRead {
		return nil, fmt.Errorf("%w: 导入内容缺少表头", ErrValidation)
	}
	return rows, nil
}

func normalizeCSVHeader(record []string) ([]string, error) {
	if len(record) == 0 {
		return nil, fmt.Errorf("%w: 导入内容缺少表头", ErrValidation)
	}
	header := make([]string, len(record))
	seen := make(map[string]bool, len(record))
	for i, raw := range record {
		key := normalizeHeaderKey(raw)
		if key == "" {
			return nil, fmt.Errorf("%w: 表头第 %d 列为空", ErrValidation, i+1)
		}
		if seen[key] {
			return nil, fmt.Errorf("%w: 表头存在重复列 %s", ErrValidation, key)
		}
		seen[key] = true
		header[i] = key
	}
	if !seen[csvColumnValue] {
		return nil, fmt.Errorf("%w: 导入表头缺少 value 列", ErrValidation)
	}
	return header, nil
}

func normalizeHeaderKey(raw string) string {
	trimmed := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF")))
	replacer := strings.NewReplacer("_", "", "-", "", " ", "")
	return replacer.Replace(trimmed)
}

func parseDelimitedRecord(header, record []string, line int) (EntryInput, *RowError) {
	if len(record) > len(header) {
		return EntryInput{}, rowError(line, "row", "列数多于表头")
	}
	field := func(key string) string {
		for i, column := range header {
			if column == key && i < len(record) {
				return strings.TrimSpace(record[i])
			}
		}
		return ""
	}
	input := EntryInput{
		Value:  field(csvColumnValue),
		Source: field(csvColumnSource),
		Reason: field(csvColumnReason),
	}
	if raw := field(csvColumnMatchType); raw != "" {
		matchType, ok := ParseMatchType(raw)
		if !ok {
			return input, rowError(line, "matchType", "matchType 必须为 EXACT、WILDCARD、REGEX 或 CIDR")
		}
		input.MatchType = matchType
	}
	var rowErr *RowError
	if input.ExpireAt, rowErr = parseTimeField(field(csvColumnExpireAt), line, "expireAt"); rowErr != nil {
		return input, rowErr
	}
	if input.EffectiveFrom, rowErr = parseTimeField(field(csvColumnEffectiveFrom), line, "effectiveFrom"); rowErr != nil {
		return input, rowErr
	}
	if input.EffectiveUntil, rowErr = parseTimeField(field(csvColumnEffectiveUntil), line, "effectiveUntil"); rowErr != nil {
		return input, rowErr
	}
	return input, nil
}

func parseTimeField(raw string, line int, field string) (*time.Time, *RowError) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, trimmed)
	if err != nil {
		return nil, rowError(line, field, field+" 必须为 RFC3339 时间")
	}
	utc := parsed.UTC()
	return &utc, nil
}

func parseJSONContent(content string, maxRows int) ([]parsedRow, error) {
	trimmed := strings.TrimSpace(content)
	var rawRows []json.RawMessage
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &rawRows); err != nil {
			return nil, fmt.Errorf("%w: JSON 导入内容格式非法", ErrValidation)
		}
	} else {
		decoder := json.NewDecoder(bytes.NewReader([]byte(trimmed)))
		decoder.DisallowUnknownFields()
		var wrapper struct {
			Entries []json.RawMessage `json:"entries"`
		}
		if err := decoder.Decode(&wrapper); err != nil {
			return nil, fmt.Errorf("%w: JSON 顶层必须为数组或 {\"entries\": [...]}", ErrValidation)
		}
		rawRows = wrapper.Entries
	}
	if len(rawRows) > maxRows {
		return nil, fmt.Errorf("%w: 导入行数超过上限 %d", ErrValidation, maxRows)
	}
	rows := make([]parsedRow, 0, len(rawRows))
	for i, raw := range rawRows {
		line := i + 1
		input, rowErr := parseJSONRecord(raw, line)
		rows = append(rows, parsedRow{Row: line, Input: input, Err: rowErr})
	}
	return rows, nil
}

func parseJSONRecord(raw json.RawMessage, line int) (EntryInput, *RowError) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var record jsonImportRecord
	if err := decoder.Decode(&record); err != nil {
		return EntryInput{}, rowError(line, "row", "JSON 行格式非法或包含未知字段")
	}
	input := EntryInput{
		Value:  stringValue(record.Value),
		Source: stringValue(record.Source),
		Reason: stringValue(record.Reason),
	}
	if rawMatchType := strings.TrimSpace(stringValue(record.MatchType)); rawMatchType != "" {
		matchType, ok := ParseMatchType(rawMatchType)
		if !ok {
			return input, rowError(line, "matchType", "matchType 必须为 EXACT、WILDCARD、REGEX 或 CIDR")
		}
		input.MatchType = matchType
	}
	var rowErr *RowError
	if input.ExpireAt, rowErr = parseTimeField(stringValue(record.ExpireAt), line, "expireAt"); rowErr != nil {
		return input, rowErr
	}
	if input.EffectiveFrom, rowErr = parseTimeField(stringValue(record.EffectiveFrom), line, "effectiveFrom"); rowErr != nil {
		return input, rowErr
	}
	if input.EffectiveUntil, rowErr = parseTimeField(stringValue(record.EffectiveUntil), line, "effectiveUntil"); rowErr != nil {
		return input, rowErr
	}
	return input, nil
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
