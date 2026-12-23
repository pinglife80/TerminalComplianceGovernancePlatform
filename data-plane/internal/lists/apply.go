package lists

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

type parsedRow struct {
	Row   int
	Input EntryInput
	Err   *RowError
}

type applyOutcome struct {
	total   int
	created int
	updated int
	skipped int
	failed  int
	errors  []RowError
	changed bool
	version int64
}

type applyAction int

const (
	actionFailed applyAction = iota
	actionCreated
	actionUpdated
	actionSkipped
)

// applyRows 逐行校验并写入条目；按模式执行 CREATE/UPDATE/SKIP 语义，
// 逐行错误只回传行号与原因，绝不回显 L3 明文（STD-DATA-001 §6）。
func (s *Service) applyRows(
	ctx context.Context,
	_ Scope,
	actor string,
	list *List,
	rows []parsedRow,
	mode ImportMode,
	defaultSource string,
) (applyOutcome, error) {
	outcome := applyOutcome{errors: []RowError{}, version: list.Version}
	if len(list.TargetRegions) == 0 {
		return outcome, fmt.Errorf("%w: 名单缺少目标区域", ErrValidation)
	}
	dekVersion := list.CurrentDEKVersion
	if dekVersion <= 0 {
		dekVersion = 1
		list.CurrentDEKVersion = 1
	}
	var dek []byte
	for i, region := range list.TargetRegions {
		key, err := s.store.GetVersionKey(ctx, list.TenantID, list.ID, dekVersion, region)
		if err != nil {
			return outcome, fmt.Errorf("lists: version key for region %s: %w", region, err)
		}
		if i == 0 {
			dek, err = s.envelope.UnwrapDEK(ctx, list.TenantID, list.ID, region, key)
			if err != nil {
				return outcome, err
			}
		}
	}
	defer clear(dek)

	now := s.now().UTC()
	newListVersion := list.Version + 1
	canonicalRegion := list.TargetRegions[0]
	for _, row := range rows {
		outcome.total++
		if row.Err != nil {
			outcome.failed++
			outcome.errors = append(outcome.errors, *row.Err)
			continue
		}
		action, rowErr, err := s.applyRow(
			ctx, *list, row, mode, defaultSource, dek, dekVersion,
			canonicalRegion, newListVersion, actor, now)
		if err != nil {
			return applyOutcome{}, err
		}
		if rowErr != nil {
			outcome.failed++
			outcome.errors = append(outcome.errors, *rowErr)
			continue
		}
		switch action {
		case actionCreated:
			outcome.created++
			outcome.changed = true
		case actionUpdated:
			outcome.updated++
			outcome.changed = true
		case actionSkipped:
			outcome.skipped++
		}
	}
	if outcome.changed {
		list.Version = newListVersion
		list.UpdatedAt = now
		list.UpdatedBy = actor
		if err := s.store.UpdateList(ctx, *list); err != nil {
			return applyOutcome{}, err
		}
		s.invalidateList(*list)
		outcome.version = list.Version
	}
	return outcome, nil
}

func (s *Service) applyRow(
	ctx context.Context,
	list List,
	row parsedRow,
	mode ImportMode,
	defaultSource string,
	dek []byte,
	dekVersion int,
	canonicalRegion string,
	newListVersion int64,
	actor string,
	now time.Time,
) (applyAction, *RowError, error) {
	input := row.Input
	matchType := input.MatchType
	if matchType == "" {
		matchType = list.MatchType
	}
	if !matchType.Valid() {
		return actionFailed, rowError(row.Row, "matchType", "matchType 必须为 EXACT、WILDCARD、REGEX 或 CIDR"), nil
	}
	value, err := ValidateMatchValue(matchType, input.Value)
	if err != nil {
		return actionFailed, rowError(row.Row, "value", validationReason(err)), nil
	}
	source := strings.TrimSpace(input.Source)
	if source == "" {
		source = defaultSource
	}
	if err := ValidateSource(source); err != nil {
		return actionFailed, rowError(row.Row, "source", validationReason(err)), nil
	}
	reason := strings.TrimSpace(input.Reason)
	if err := ValidateReason(reason); err != nil {
		return actionFailed, rowError(row.Row, "reason", validationReason(err)), nil
	}
	if err := ValidateWindow(input.EffectiveFrom, input.EffectiveUntil, input.ExpireAt); err != nil {
		return actionFailed, rowError(row.Row, "effectiveFrom", validationReason(err)), nil
	}
	hmacCanonical, err := s.envelope.HMACValue(ctx, list.TenantID, canonicalRegion, value)
	if err != nil {
		return actionFailed, nil, err
	}
	existing, exists, err := s.store.GetEntryByHMAC(
		ctx, list.TenantID, list.ID, canonicalRegion, matchType, hmacCanonical)
	if err != nil {
		return actionFailed, nil, err
	}
	if mode == ModeCreate && exists {
		return actionFailed, rowError(row.Row, "value", "条目已存在（CREATE 模式）"), nil
	}
	if mode == ModeUpdate && !exists {
		return actionFailed, rowError(row.Row, "value", "条目不存在（UPDATE 模式）"), nil
	}
	if mode == ModeSkip && exists {
		return actionSkipped, nil, nil
	}
	entryID := existing.ID
	if !exists {
		entryID = s.idGen("ent")
	}
	for _, region := range list.TargetRegions {
		ciphertext, valueHMAC, err := s.envelope.EncryptValue(
			ctx, list.TenantID, list.ID, region, dekVersion, dek, value)
		if err != nil {
			return actionFailed, nil, err
		}
		if exists {
			current, err := s.store.GetEntryByID(ctx, list.TenantID, list.ID, region, entryID)
			if errors.Is(err, ErrNotFound) {
				// 目标区域副本缺失时按原 entryId 修复插入。
				entry := newEntryRecord(list, region, entryID, matchType, ciphertext, valueHMAC,
					source, reason, input, dekVersion, newListVersion, actor, now)
				if err := s.store.PutEntry(ctx, entry); err != nil {
					return actionFailed, nil, err
				}
				continue
			}
			if err != nil {
				return actionFailed, nil, err
			}
			updateEntryRecord(&current, matchType, ciphertext, valueHMAC, source, reason,
				input, dekVersion, newListVersion, actor, now)
			if err := s.store.UpdateEntry(ctx, current); err != nil {
				return actionFailed, nil, err
			}
			continue
		}
		entry := newEntryRecord(list, region, entryID, matchType, ciphertext, valueHMAC,
			source, reason, input, dekVersion, newListVersion, actor, now)
		if err := s.store.PutEntry(ctx, entry); err != nil {
			return actionFailed, nil, err
		}
	}
	if exists {
		return actionUpdated, nil, nil
	}
	return actionCreated, nil, nil
}

func newEntryRecord(
	list List,
	region, entryID string,
	matchType MatchType,
	ciphertext, valueHMAC []byte,
	source, reason string,
	input EntryInput,
	dekVersion int,
	listVersion int64,
	actor string,
	now time.Time,
) Entry {
	return Entry{
		ID: entryID, ListID: list.ID, TenantID: list.TenantID, RegionID: region,
		MatchType: matchType, ValueCipher: ciphertext, ValueHMAC: valueHMAC,
		Source: source, State: EntryActive, Reason: reason,
		ExpireAt: copyTime(input.ExpireAt), EffectiveFrom: copyTime(input.EffectiveFrom),
		EffectiveUntil: copyTime(input.EffectiveUntil), ListVersion: listVersion,
		DEKVersion: dekVersion, CreatedBy: actor, UpdatedBy: actor,
		CreatedAt: now, UpdatedAt: now,
	}
}

func updateEntryRecord(
	entry *Entry,
	matchType MatchType,
	ciphertext, valueHMAC []byte,
	source, reason string,
	input EntryInput,
	dekVersion int,
	listVersion int64,
	actor string,
	now time.Time,
) {
	entry.MatchType = matchType
	entry.ValueCipher = ciphertext
	entry.ValueHMAC = valueHMAC
	entry.Source = source
	entry.Reason = reason
	entry.ExpireAt = copyTime(input.ExpireAt)
	entry.EffectiveFrom = copyTime(input.EffectiveFrom)
	entry.EffectiveUntil = copyTime(input.EffectiveUntil)
	entry.State = EntryActive
	entry.ExpiredAt = nil
	entry.ListVersion = listVersion
	entry.DEKVersion = dekVersion
	entry.UpdatedBy = actor
	entry.UpdatedAt = now
}

func rowError(row int, field, reason string) *RowError {
	return &RowError{Row: row, Field: field, Reason: reason}
}

func validationReason(err error) string {
	if err == nil {
		return ""
	}
	message := err.Error()
	return strings.TrimPrefix(message, ErrValidation.Error()+": ")
}
