package auditarchive

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/tcgp/data-plane/internal/regionaudit"
)

var archiveHeader = []string{
	"tenant_id", "region_id", "chain_scope", "seq_no", "actor", "action", "resource",
	"before_state", "after_state", "result", "trace_id", "prev_hash", "hash",
	"occurred_at", "watermark",
}

// EncodeRecords 将审计记录导出为 gzip 压缩 CSV（列式可读），每行带固定水印列。
func EncodeRecords(records []Record, watermark string) ([]byte, error) {
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	csvWriter := csv.NewWriter(writer)
	if err := csvWriter.Write(archiveHeader); err != nil {
		return nil, fmt.Errorf("auditarchive: write csv header: %w", err)
	}
	for _, record := range records {
		row := []string{
			record.TenantID,
			record.RegionID,
			record.ChainScope,
			strconv.FormatInt(record.Sequence, 10),
			record.Actor,
			record.Action,
			record.Resource,
			record.BeforeState,
			record.AfterState,
			record.Result,
			record.TraceID,
			record.PreviousHash,
			record.Hash,
			record.OccurredAt.UTC().Format(time.RFC3339Nano),
			watermark,
		}
		if err := csvWriter.Write(row); err != nil {
			return nil, fmt.Errorf("auditarchive: write csv row: %w", err)
		}
	}
	csvWriter.Flush()
	if err := csvWriter.Error(); err != nil {
		return nil, fmt.Errorf("auditarchive: flush csv: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("auditarchive: close gzip: %w", err)
	}
	return buffer.Bytes(), nil
}

// DecodeRecords 解析归档 CSV gzip，并返回文件内水印值。
func DecodeRecords(data []byte) ([]Record, string, error) {
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("auditarchive: open gzip archive: %w", err)
	}
	defer reader.Close()
	csvReader := csv.NewReader(reader)
	csvReader.FieldsPerRecord = len(archiveHeader)
	rows, err := csvReader.ReadAll()
	if err != nil {
		return nil, "", fmt.Errorf("auditarchive: read csv archive: %w", err)
	}
	if len(rows) == 0 {
		return nil, "", errors.New("auditarchive: archive is empty")
	}
	for index, column := range archiveHeader {
		if rows[0][index] != column {
			return nil, "", fmt.Errorf("auditarchive: unexpected header column %d: %s", index, rows[0][index])
		}
	}
	records := make([]Record, 0, len(rows)-1)
	watermark := ""
	for _, row := range rows[1:] {
		seq, err := strconv.ParseInt(row[3], 10, 64)
		if err != nil {
			return nil, "", fmt.Errorf("auditarchive: parse seq_no: %w", err)
		}
		occurredAt, err := time.Parse(time.RFC3339Nano, row[13])
		if err != nil {
			return nil, "", fmt.Errorf("auditarchive: parse occurred_at: %w", err)
		}
		watermark = row[14]
		records = append(records, Record{
			TenantID:     row[0],
			RegionID:     row[1],
			ChainScope:   row[2],
			Sequence:     seq,
			Actor:        row[4],
			Action:       row[5],
			Resource:     row[6],
			BeforeState:  row[7],
			AfterState:   row[8],
			Result:       row[9],
			TraceID:      row[10],
			PreviousHash: row[11],
			Hash:         row[12],
			OccurredAt:   occurredAt.UTC(),
		})
	}
	return records, watermark, nil
}

func recordHash(previous []byte, record Record) ([]byte, error) {
	return regionaudit.Hash(previous, regionaudit.Entry{
		Scope:      regionaudit.Scope{TenantID: record.TenantID, RegionID: record.RegionID},
		Actor:      record.Actor,
		Action:     record.Action,
		Resource:   record.Resource,
		Before:     []byte(record.BeforeState),
		After:      []byte(record.AfterState),
		Result:     record.Result,
		TraceID:    record.TraceID,
		OccurredAt: record.OccurredAt,
	}, record.ChainScope, record.Sequence, record.OccurredAt)
}

// verifyRecordSegment 校验一段连续审计记录的序号、前序哈希与内容哈希。
// 返回最后一条记录哈希与问题列表；不要求首条 prev_hash 为全零以支持归档分段校验。
func verifyRecordSegment(records []Record) (string, []string) {
	problems := []string{}
	if len(records) == 0 {
		return strings.Repeat("0", sha256.Size*2), []string{"归档记录为空"}
	}
	first := records[0]
	expectedSeq := first.Sequence
	expectedPrev, err := hex.DecodeString(first.PreviousHash)
	if err != nil || len(expectedPrev) != sha256.Size {
		problems = append(problems, "首条记录 prev_hash 非法")
		expectedPrev = make([]byte, sha256.Size)
	}
	rootHash := first.PreviousHash
	for index, record := range records {
		if index > 0 {
			if record.ChainScope != first.ChainScope || record.TenantID != first.TenantID || record.RegionID != first.RegionID {
				problems = append(problems, fmt.Sprintf("链域或数据域不一致: seq=%d", record.Sequence))
			}
			if record.Sequence != expectedSeq+1 {
				problems = append(problems, fmt.Sprintf("seq_no 不连续: 期望 %d, 实际 %d", expectedSeq+1, record.Sequence))
			}
			if !strings.EqualFold(record.PreviousHash, rootHash) {
				problems = append(problems, fmt.Sprintf("prev_hash 断裂: seq=%d", record.Sequence))
			}
		}
		previous, err := hex.DecodeString(record.PreviousHash)
		if err != nil || len(previous) != sha256.Size {
			problems = append(problems, fmt.Sprintf("prev_hash 非法: seq=%d", record.Sequence))
			previous = make([]byte, sha256.Size)
		}
		computed, err := recordHash(previous, record)
		if err != nil {
			problems = append(problems, fmt.Sprintf("状态 JSON 非法: seq=%d %v", record.Sequence, err))
		} else if !strings.EqualFold(hex.EncodeToString(computed), record.Hash) {
			problems = append(problems, fmt.Sprintf("hash 不匹配: seq=%d", record.Sequence))
		}
		rootHash = record.Hash
		expectedSeq = record.Sequence
	}
	return rootHash, problems
}

func readAllLimited(reader io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("auditarchive: object exceeds size limit")
	}
	return data, nil
}
