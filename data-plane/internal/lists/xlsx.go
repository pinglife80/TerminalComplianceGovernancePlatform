package lists

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

const (
	maxXLSXPartBytes = 16 << 20
	maxXLSXSharedLen = 200000
)

// parseXLSXContent 解析 base64 编码的 .xlsx 工作簿首张工作表，复用 CSV 的表头与逐行校验。
// 仅读取单元格值，不执行宏、公式或外部链接；非法/损坏文件统一返回 ErrValidation。
func parseXLSXContent(content string, maxRows int) ([]parsedRow, error) {
	raw := strings.TrimSpace(content)
	if strings.HasPrefix(strings.ToLower(raw), "data:") {
		if idx := strings.Index(raw, ","); idx >= 0 {
			raw = raw[idx+1:]
		}
	}
	raw = strings.Join(strings.Fields(raw), "")
	if raw == "" {
		return nil, fmt.Errorf("%w: XLSX 的 content 必须为 base64 编码", ErrValidation)
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: XLSX 的 content 必须为合法 base64 编码", ErrValidation)
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: XLSX 文件损坏或不是有效的 Excel 工作簿", ErrValidation)
	}
	files := make(map[string]*zip.File, len(archive.File))
	for _, file := range archive.File {
		files[strings.ToLower(strings.TrimPrefix(file.Name, "/"))] = file
	}
	shared, err := readXLSXSharedStrings(files)
	if err != nil {
		return nil, err
	}
	sheetName := selectXLSXSheet(files)
	if sheetName == "" {
		return nil, fmt.Errorf("%w: XLSX 缺少工作表", ErrValidation)
	}
	sheetData, err := readZipFile(files[sheetName])
	if err != nil {
		return nil, fmt.Errorf("%w: 读取 XLSX 工作表失败", ErrValidation)
	}
	var sheet xlsxWorksheet
	if err := xml.Unmarshal(sheetData, &sheet); err != nil {
		return nil, fmt.Errorf("%w: 解析 XLSX 工作表失败", ErrValidation)
	}

	var header []string
	headerRead := false
	rows := make([]parsedRow, 0, len(sheet.Rows))
	for index, rawRow := range sheet.Rows {
		record := xlsxRowValues(rawRow, shared)
		line := rawRow.R
		if line <= 0 {
			line = index + 1
		}
		allBlank := true
		for _, cell := range record {
			if strings.TrimSpace(cell) != "" {
				allBlank = false
				break
			}
		}
		if allBlank {
			continue
		}
		if !headerRead {
			var err error
			header, err = normalizeCSVHeader(record)
			if err != nil {
				return nil, err
			}
			headerRead = true
			continue
		}
		if len(rows) >= maxRows {
			return nil, fmt.Errorf("%w: 导入行数超过上限 %d", ErrValidation, maxRows)
		}
		input, rowErr := parseDelimitedRecord(header, record, line)
		rows = append(rows, parsedRow{Row: line, Input: input, Err: rowErr})
	}
	if !headerRead {
		return nil, fmt.Errorf("%w: 导入内容缺少表头", ErrValidation)
	}
	return rows, nil
}

type xlsxWorksheet struct {
	Rows []xlsxRow `xml:"sheetData>row"`
}

type xlsxRow struct {
	R     int        `xml:"r,attr"`
	Cells []xlsxCell `xml:"c"`
}

type xlsxCell struct {
	Ref    string `xml:"r,attr"`
	Type   string `xml:"t,attr"`
	Value  string `xml:"v"`
	Inline string `xml:"is>t"`
}

func selectXLSXSheet(files map[string]*zip.File) string {
	if _, ok := files["xl/worksheets/sheet1.xml"]; ok {
		return "xl/worksheets/sheet1.xml"
	}
	names := make([]string, 0)
	for name := range files {
		if strings.HasPrefix(name, "xl/worksheets/") && strings.HasSuffix(name, ".xml") {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return ""
	}
	sort.Strings(names)
	return names[0]
}

func readXLSXSharedStrings(files map[string]*zip.File) ([]string, error) {
	file, ok := files["xl/sharedstrings.xml"]
	if !ok {
		return nil, nil
	}
	data, err := readZipFile(file)
	if err != nil {
		return nil, fmt.Errorf("%w: 读取 XLSX 共享字符串失败", ErrValidation)
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	shared := make([]string, 0)
	var current strings.Builder
	inItem := false
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: 解析 XLSX 共享字符串失败", ErrValidation)
		}
		switch value := token.(type) {
		case xml.StartElement:
			if value.Name.Local == "si" {
				if len(shared) >= maxXLSXSharedLen {
					return nil, fmt.Errorf("%w: XLSX 共享字符串超过上限", ErrValidation)
				}
				current.Reset()
				inItem = true
			}
		case xml.CharData:
			if inItem {
				current.Write([]byte(value))
			}
		case xml.EndElement:
			if value.Name.Local == "si" && inItem {
				shared = append(shared, current.String())
				inItem = false
			}
		}
	}
	return shared, nil
}

func readZipFile(file *zip.File) ([]byte, error) {
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(io.LimitReader(reader, maxXLSXPartBytes+1))
}

func xlsxRowValues(row xlsxRow, shared []string) []string {
	maxCol := -1
	type positioned struct {
		index int
		value string
	}
	cells := make([]positioned, 0, len(row.Cells))
	nextIndex := 0
	for _, cell := range row.Cells {
		index := xlsxColumnIndex(cell.Ref)
		if index < 0 {
			index = nextIndex
		}
		nextIndex = index + 1
		if index > maxCol {
			maxCol = index
		}
		value := cell.Value
		switch cell.Type {
		case "s":
			if parsed, err := strconv.Atoi(strings.TrimSpace(cell.Value)); err == nil && parsed >= 0 && parsed < len(shared) {
				value = shared[parsed]
			} else {
				value = ""
			}
		case "inlineStr":
			value = cell.Inline
		}
		cells = append(cells, positioned{index: index, value: value})
	}
	if maxCol < 0 {
		return nil
	}
	record := make([]string, maxCol+1)
	for _, cell := range cells {
		record[cell.index] = cell.value
	}
	return record
}

func xlsxColumnIndex(ref string) int {
	if ref == "" {
		return -1
	}
	index := 0
	letters := 0
	for _, ch := range ref {
		switch {
		case ch >= 'A' && ch <= 'Z':
			index = index*26 + int(ch-'A') + 1
			letters++
		case ch >= 'a' && ch <= 'z':
			index = index*26 + int(ch-'a') + 1
			letters++
		default:
			goto done
		}
	}
done:
	if letters == 0 {
		return -1
	}
	return index - 1
}
