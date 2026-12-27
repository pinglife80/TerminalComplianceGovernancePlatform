package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/fingerprint"
	"github.com/tcgp/data-plane/internal/identity"
	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/l3"
)

// FingerprintClassifier 为事件入库前提供被动指纹分类与低置信度复核记录（FR-IDN-03/05）。
type FingerprintClassifier interface {
	Classify(context.Context, fingerprint.Scope, map[string]any) (fingerprint.Classification, bool, error)
	RecordReviewTx(context.Context, pgx.Tx, fingerprint.Scope, fingerprint.ReviewInput) (fingerprint.Review, error)
}

// PostgresEventSink 在检测前持久化事件与加密设备身份，再调用原下游。
type PostgresEventSink struct {
	pool         *pgxpool.Pool
	deriver      *identity.Deriver
	cipher       *l3.EnvelopeService
	tenantID     string
	regionID     string
	next         ingest.Sink
	fingerprints FingerprintClassifier
}

// PostgresSinkOption 覆盖 PostgresEventSink 的可选能力。
type PostgresSinkOption func(*PostgresEventSink)

// WithFingerprintClassifier 启用被动指纹分类与低置信度人工复核记录。
func WithFingerprintClassifier(classifier FingerprintClassifier) PostgresSinkOption {
	return func(s *PostgresEventSink) {
		if classifier != nil {
			s.fingerprints = classifier
		}
	}
}

func NewPostgresEventSink(pool *pgxpool.Pool, deriver *identity.Deriver, cipher *l3.EnvelopeService,
	tenantID, regionID string, next ingest.Sink, options ...PostgresSinkOption) (*PostgresEventSink, error) {
	if pool == nil || deriver == nil || cipher == nil {
		return nil, errors.New("pipeline: postgres event sink requires pool, identity deriver and L3 cipher")
	}
	if tenantID == "" || regionID == "" {
		return nil, errors.New("pipeline: postgres event sink requires tenant and region")
	}
	sink := &PostgresEventSink{pool: pool, deriver: deriver, cipher: cipher,
		tenantID: tenantID, regionID: regionID, next: next}
	for _, option := range options {
		option(sink)
	}
	return sink, nil
}

func (s *PostgresEventSink) Emit(ctx context.Context, event ingest.NormalizedEvent) error {
	deviceAttested, natObserved := identity.ObservationFlags(event.Fields)
	derived, err := s.deriver.DeriveContext(ctx, identity.Input{
		TenantID: s.tenantID, RegionID: s.regionID, Keys: event.DeviceKeys,
		DeviceAttested: deviceAttested, NATObserved: natObserved,
	})
	if errors.Is(err, identity.ErrNoStableKey) {
		return s.emitNext(ctx, event)
	}
	if err != nil {
		return fmt.Errorf("pipeline: derive event device: %w", err)
	}
	if event.EventID == "" || event.SourceID == "" {
		return errors.New("pipeline: persistent event requires event_id and source_id")
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("pipeline: encode event payload hash: %w", err)
	}
	payloadHash := sha256.Sum256(payload)
	seen := event.IngestTime.UTC()
	if seen.IsZero() {
		seen = time.Now().UTC()
	}
	previousHash := derived.PreviousKeyHash
	scope := fingerprint.Scope{TenantID: s.tenantID, RegionID: s.regionID}
	var classification fingerprint.Classification
	classified := false
	if s.fingerprints != nil {
		result, matched, classErr := s.fingerprints.Classify(ctx, scope, event.Fields)
		if classErr == nil && matched {
			classification = result
			classified = true
		}
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("pipeline: begin event persistence: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, s.tenantID, s.regionID); err != nil {
		return fmt.Errorf("pipeline: set event persistence scope: %w", err)
	}
	var classificationPtr *fingerprint.Classification
	if classified {
		classificationPtr = &classification
	}
	observation := observationForEvent(event, seen)
	deviceID, bindings, err := s.upsertDevice(
		ctx, tx, event, derived, seen, observation, classificationPtr)
	if err != nil {
		return err
	}

	if err := s.recordIdentityHistory(ctx, tx, deviceID, bindings, observation); err != nil {
		return err
	}
	if err := s.recordIdentityConflicts(ctx, tx, deviceID, bindings, observation); err != nil {
		return err
	}
	if classified && classification.ReviewRequired && s.fingerprints != nil {
		if _, err := s.fingerprints.RecordReviewTx(ctx, tx, scope, fingerprint.ReviewInput{
			DeviceID:           deviceID,
			DeviceIDHash:       hex.EncodeToString(derived.KeyHash),
			EventID:            event.EventID,
			FingerprintID:      classification.FingerprintID,
			ObservedType:       classification.DeviceType,
			ObservedConfidence: classification.Confidence,
			SignalType:         classification.SignalType,
			SignalValue:        classification.SignalValue,
		}); err != nil {
			return fmt.Errorf("pipeline: record fingerprint review: %w", err)
		}
	}
	eventType := stringifyField(event.Fields["event.type"])
	if eventType == "" {
		eventType = event.SourceType
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO event_record (
			event_id, tenant_id, region_id, event_type, source_id, device_id_hash,
			event_time, ingest_time, quality_score, payload_ref, payload_hash,
			idempotency_key, trace_id, created_by, device_id_hash_previous
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $1,
			NULLIF($12, ''), 'ingest-pipeline', $13)
		ON CONFLICT (tenant_id, region_id, event_id) DO NOTHING`,
		event.EventID, s.tenantID, s.regionID, truncateText(eventType, 64), event.SourceID,
		derived.KeyHash, event.Time.UTC(), seen, event.Quality.Score,
		"normalized://"+event.EventID, payloadHash[:], event.TraceID, nullableBytes(previousHash)); err != nil {
		return fmt.Errorf("pipeline: insert event record: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE compliance_result SET device_id = $5::uuid
		WHERE tenant_id = $1 AND region_id = $2 AND device_id IS NULL
		  AND (device_id_hash = $3 OR ($4::bytea IS NOT NULL AND device_id_hash = $4)
		       OR device_id_hash_previous = $3
		       OR ($4::bytea IS NOT NULL AND device_id_hash_previous = $4))`,
		s.tenantID, s.regionID, derived.KeyHash, nullableBytes(previousHash), deviceID); err != nil {
		return fmt.Errorf("pipeline: link existing results to device: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("pipeline: commit event persistence: %w", err)
	}
	return s.emitNext(ctx, event)
}

type identityObservation struct {
	source       string
	sourceWeight float64
	quality      float64
	baseScore    float64
	observedAt   time.Time
	reference    time.Time
}

func observationForEvent(event ingest.NormalizedEvent, seen time.Time) identityObservation {
	observedAt := event.Time.UTC()
	if observedAt.IsZero() {
		observedAt = seen.UTC()
	}
	reference := seen.UTC()
	if reference.IsZero() || observedAt.After(reference) {
		reference = observedAt
	}
	source := strings.TrimSpace(event.SourceID)
	if source == "" {
		source = strings.TrimSpace(event.SourceType)
	}
	if source == "" {
		source = "unknown"
	}
	source = truncateText(source, 64)
	weight := identity.SourceWeight(
		event.SourceType, event.SourceID, event.Source, event.Quality.SourceTrust)
	quality := identity.QualityFactor(event.Quality.Score, event.Quality.SourceTrust)
	return identityObservation{
		source:       source,
		sourceWeight: weight,
		quality:      quality,
		baseScore:    identity.BaseScore(weight, quality),
		observedAt:   observedAt,
		reference:    reference,
	}
}

func (s *PostgresEventSink) upsertDevice(ctx context.Context, tx pgx.Tx,
	event ingest.NormalizedEvent, derived identity.Result, seen time.Time,
	observation identityObservation, classification *fingerprint.Classification) (string, []identityBinding, error) {
	var mac, ip, hostname string
	for _, key := range event.DeviceKeys {
		switch key.Type {
		case "mac":
			mac = key.Value
		case "ip_hostname":
			parts := strings.SplitN(key.Value, "|", 2)
			if len(parts) == 2 {
				ip, hostname = parts[0], parts[1]
			}
		case "hostname", "sysname":
			if hostname == "" {
				hostname = key.Value
			}
		}
	}
	macCipher, err := s.encrypt(ctx, mac)
	if err != nil {
		return "", nil, err
	}
	ipCipher, err := s.encrypt(ctx, ip)
	if err != nil {
		return "", nil, err
	}
	hostnameCipher, err := s.encrypt(ctx, hostname)
	if err != nil {
		return "", nil, err
	}
	macIndex, err := s.indexPair(ctx, mac, "mac")
	if err != nil {
		return "", nil, err
	}
	ipIndex, err := s.indexPair(ctx, ip, "ip")
	if err != nil {
		return "", nil, err
	}
	hostnameIndex, err := s.indexPair(ctx, hostname, "hostname")
	if err != nil {
		return "", nil, err
	}
	bindings := make([]identityBinding, 0, 3)
	if len(macIndex.Active) > 0 {
		bindings = append(bindings, identityBinding{
			field: "mac", cipher: macCipher, hmac: macIndex.Active, previous: macIndex.Previous,
		})
	}
	if len(ipIndex.Active) > 0 {
		bindings = append(bindings, identityBinding{
			field: "ip", cipher: ipCipher, hmac: ipIndex.Active, previous: ipIndex.Previous,
		})
	}
	if len(hostnameIndex.Active) > 0 {
		bindings = append(bindings, identityBinding{
			field: "hostname", cipher: hostnameCipher, hmac: hostnameIndex.Active,
			previous: hostnameIndex.Previous,
		})
	}
	deviceType := truncateText(stringifyField(event.Fields["device.type"]), 32)
	deviceGroup := truncateText(strings.TrimSpace(stringifyField(event.Fields["device.group"])), 64)
	if deviceGroup == "" {
		deviceGroup = "default"
	}
	confidence := event.Quality.Score
	if classification != nil {
		if classification.DeviceType != "" {
			deviceType = truncateText(classification.DeviceType, 32)
		}
		confidence = classification.Confidence
	}
	profile := extractDeviceProfile(event, classification)
	macHashes := collectHashes(macIndex.Active, macIndex.Previous)
	deviceHashes := collectHashes(derived.KeyHash, derived.PreviousKeyHash)
	existingID, found, viaAlias, err := s.findDevice(ctx, tx, macHashes, deviceHashes,
		derived.KeyType, ipIndex, hostnameIndex)
	if err != nil {
		return "", nil, err
	}
	if found && viaAlias {
		// 通过人工合并别名命中目标设备时仅刷新观测，不改写目标已有身份字段（FR-IDN-01）。
		if _, err := tx.Exec(ctx, `
			UPDATE device SET
				device_type = COALESCE(NULLIF($3, ''), device_type),
				confidence = $4,
				vendor = COALESCE(NULLIF($7, ''), vendor),
				model = COALESCE(NULLIF($8, ''), model),
				os_type = COALESCE(NULLIF($9, ''), os_type),
				os_version = COALESCE(NULLIF($10, ''), os_version),
				open_ports = COALESCE(NULLIF($11, '')::jsonb, open_ports),
				device_group = COALESCE(NULLIF($12, ''), device_group),
				status = 'ACTIVE', last_seen = $5,
				updated_at = now(), updated_by = 'ingest-pipeline', version = version + 1
			WHERE tenant_id = $1 AND region_id = $2 AND id = $6`,
			s.tenantID, s.regionID, deviceType, confidence, seen, existingID,
			profile.Vendor, profile.Model, profile.OSType, profile.OSVersion, profile.OpenPorts,
			deviceGroup); err != nil {
			return "", nil, fmt.Errorf("pipeline: refresh merged alias device: %w", err)
		}
		return existingID, bindings, nil
	}
	if found {
		if err := s.updateFusedDevice(
			ctx, tx, existingID, bindings, observation, deviceType, confidence, profile, seen, deviceGroup); err != nil {
			return "", nil, err
		}
		return existingID, bindings, nil
	}
	_, hasMac := bindingForField(bindings, "mac")
	_, hasIP := bindingForField(bindings, "ip")
	_, hasHostname := bindingForField(bindings, "hostname")
	macScore, macObserved := float64(0), any(nil)
	if hasMac {
		macScore, macObserved = observation.baseScore, observation.observedAt
	}
	ipScore, ipObserved := float64(0), any(nil)
	if hasIP {
		ipScore, ipObserved = observation.baseScore, observation.observedAt
	}
	hostnameScore, hostnameObserved := float64(0), any(nil)
	if hasHostname {
		hostnameScore, hostnameObserved = observation.baseScore, observation.observedAt
	}
	var deviceID string
	err = tx.QueryRow(ctx, `
		INSERT INTO device (
			tenant_id, region_id,
			mac_cipher, mac_hmac, mac_hmac_previous, mac_score, mac_observed_at,
			ip_cipher, ip_hmac, ip_hmac_previous, ip_score, ip_observed_at,
			hostname_cipher, hostname_hmac, hostname_hmac_previous, hostname_score, hostname_observed_at,
			device_type, confidence, vendor, model, os_type, os_version, open_ports,
			status, first_seen, last_seen, created_by, updated_by, device_group
		) VALUES ($1, $2,
			$3, $4, $5, $6, $7::timestamptz,
			$8, $9, $10, $11, $12::timestamptz,
			$13, $14, $15, $16, $17::timestamptz,
			NULLIF($18, ''), $19, NULLIF($20, ''), NULLIF($21, ''), NULLIF($22, ''),
			NULLIF($23, ''), NULLIF($24, '')::jsonb,
			'ACTIVE', $25, $25, 'ingest-pipeline', 'ingest-pipeline', $26)
		ON CONFLICT (tenant_id, region_id, mac_hmac)
			WHERE mac_hmac IS NOT NULL AND deleted_at IS NULL
		DO NOTHING
		RETURNING id`, s.tenantID, s.regionID,
		macCipher, macIndex.Active, nullableBytes(macIndex.Previous), macScore, macObserved,
		ipCipher, ipIndex.Active, nullableBytes(ipIndex.Previous), ipScore, ipObserved,
		hostnameCipher, hostnameIndex.Active, nullableBytes(hostnameIndex.Previous),
		hostnameScore, hostnameObserved,
		deviceType, confidence, profile.Vendor, profile.Model, profile.OSType,
		profile.OSVersion, profile.OpenPorts, seen, deviceGroup).Scan(&deviceID)
	if errors.Is(err, pgx.ErrNoRows) {
		existingID, found, _, findErr := s.findDevice(ctx, tx, macHashes, deviceHashes,
			derived.KeyType, ipIndex, hostnameIndex)
		if findErr == nil && found {
			if updateErr := s.updateFusedDevice(
				ctx, tx, existingID, bindings, observation, deviceType, confidence, profile, seen, deviceGroup); updateErr != nil {
				return "", nil, updateErr
			}
			return existingID, bindings, nil
		}
		if findErr != nil {
			return "", nil, findErr
		}
	}
	if err != nil {
		return "", nil, fmt.Errorf("pipeline: upsert event device: %w", err)
	}
	return deviceID, bindings, nil
}

type currentBinding struct {
	cipher     []byte
	hmac       []byte
	score      float64
	observedAt pgtype.Timestamptz
}

func (s *PostgresEventSink) updateFusedDevice(
	ctx context.Context,
	tx pgx.Tx,
	deviceID string,
	bindings []identityBinding,
	observation identityObservation,
	deviceType string,
	confidence float64,
	profile deviceProfile,
	seen time.Time,
	deviceGroup string,
) error {
	var current [3]currentBinding
	if err := tx.QueryRow(ctx, `
		SELECT mac_cipher, mac_hmac, COALESCE(mac_score, 0)::float8, mac_observed_at,
		       ip_cipher, ip_hmac, COALESCE(ip_score, 0)::float8, ip_observed_at,
		       hostname_cipher, hostname_hmac, COALESCE(hostname_score, 0)::float8, hostname_observed_at
		FROM device
		WHERE tenant_id = $1 AND region_id = $2 AND id = $3::uuid AND deleted_at IS NULL
		FOR UPDATE`, s.tenantID, s.regionID, deviceID).Scan(
		&current[0].cipher, &current[0].hmac, &current[0].score, &current[0].observedAt,
		&current[1].cipher, &current[1].hmac, &current[1].score, &current[1].observedAt,
		&current[2].cipher, &current[2].hmac, &current[2].score, &current[2].observedAt,
	); err != nil {
		return fmt.Errorf("pipeline: load existing device bindings: %w", err)
	}
	fieldIndex := map[string]int{"mac": 0, "ip": 1, "hostname": 2}
	var args [15]any
	for _, binding := range bindings {
		index, ok := fieldIndex[binding.field]
		if !ok || len(binding.hmac) == 0 {
			continue
		}
		var currentObserved *time.Time
		if current[index].observedAt.Valid {
			value := current[index].observedAt.Time.UTC()
			currentObserved = &value
		}
		if !identity.ShouldReplace(
			current[index].score, currentObserved, observation.baseScore,
			observation.observedAt, observation.reference) {
			continue
		}
		base := index * 5
		args[base] = binding.cipher
		args[base+1] = binding.hmac
		args[base+2] = nullableBytes(binding.previous)
		args[base+3] = observation.baseScore
		args[base+4] = observation.observedAt
	}
	if _, err := tx.Exec(ctx, `
		UPDATE device SET
			mac_cipher = COALESCE($4, mac_cipher),
			mac_hmac = COALESCE($5, mac_hmac),
			mac_hmac_previous = COALESCE($6, mac_hmac_previous),
			mac_score = COALESCE($7::numeric, mac_score),
			mac_observed_at = COALESCE($8::timestamptz, mac_observed_at),
			ip_cipher = COALESCE($9, ip_cipher),
			ip_hmac = COALESCE($10, ip_hmac),
			ip_hmac_previous = COALESCE($11, ip_hmac_previous),
			ip_score = COALESCE($12::numeric, ip_score),
			ip_observed_at = COALESCE($13::timestamptz, ip_observed_at),
			hostname_cipher = COALESCE($14, hostname_cipher),
			hostname_hmac = COALESCE($15, hostname_hmac),
			hostname_hmac_previous = COALESCE($16, hostname_hmac_previous),
			hostname_score = COALESCE($17::numeric, hostname_score),
			hostname_observed_at = COALESCE($18::timestamptz, hostname_observed_at),
			device_type = COALESCE(NULLIF($19, ''), device_type),
			confidence = $20,
			vendor = COALESCE(NULLIF($22, ''), vendor),
			model = COALESCE(NULLIF($23, ''), model),
			os_type = COALESCE(NULLIF($24, ''), os_type),
			os_version = COALESCE(NULLIF($25, ''), os_version),
			open_ports = COALESCE(NULLIF($26, '')::jsonb, open_ports),
			device_group = COALESCE(NULLIF($27, ''), device_group),
			status = 'ACTIVE', last_seen = $21,
			updated_at = now(), updated_by = 'ingest-pipeline', version = device.version + 1
		WHERE tenant_id = $1 AND region_id = $2 AND id = $3::uuid`,
		s.tenantID, s.regionID, deviceID,
		args[0], args[1], args[2], args[3], args[4],
		args[5], args[6], args[7], args[8], args[9],
		args[10], args[11], args[12], args[13], args[14],
		deviceType, confidence, seen,
		profile.Vendor, profile.Model, profile.OSType, profile.OSVersion, profile.OpenPorts,
		deviceGroup); err != nil {
		return fmt.Errorf("pipeline: update fused existing device: %w", err)
	}
	return nil
}

func bindingForField(bindings []identityBinding, field string) (identityBinding, bool) {
	for _, binding := range bindings {
		if binding.field == field {
			return binding, true
		}
	}
	return identityBinding{}, false
}

type identityBinding struct {
	field    string
	cipher   []byte
	hmac     []byte
	previous []byte
}

// recordIdentityHistory 将本次观测到的 MAC/IP/主机名绑定写入身份历史（FR-IDN-04/02），
// L3 字段仍仅落密文与 HMAC 索引，按唯一索引幂等；weight 记录解析后的来源可信度权重。
func (s *PostgresEventSink) recordIdentityHistory(
	ctx context.Context,
	tx pgx.Tx,
	deviceID string,
	bindings []identityBinding,
	observation identityObservation,
) error {
	if len(bindings) == 0 {
		return nil
	}
	for _, binding := range bindings {
		if _, err := tx.Exec(ctx, `
			INSERT INTO device_identity_history (
				tenant_id, region_id, device_id, field, value_cipher, value_hmac,
				value_hmac_previous, source, weight, observed_at, created_by
			) VALUES ($1, $2, $3::uuid, $4, $5, $6, $7, $8, $9, $10, 'ingest-pipeline')
			ON CONFLICT (tenant_id, region_id, device_id, field, value_hmac, observed_at) DO NOTHING`,
			s.tenantID, s.regionID, deviceID, binding.field, binding.cipher, binding.hmac,
			nullableBytes(binding.previous), observation.source, observation.sourceWeight,
			observation.observedAt); err != nil {
			return fmt.Errorf("pipeline: record identity history %s: %w", binding.field, err)
		}
	}
	return nil
}

// recordIdentityConflicts 检测同一字段值是否已绑定到其他设备，若是则写入待确认队列（FR-IDN-02）。
func (s *PostgresEventSink) recordIdentityConflicts(
	ctx context.Context,
	tx pgx.Tx,
	deviceID string,
	bindings []identityBinding,
	observation identityObservation,
) error {
	for _, binding := range bindings {
		if len(binding.hmac) == 0 || len(binding.cipher) == 0 {
			continue
		}
		column, previousColumn, ok := conflictFieldColumns(binding.field)
		if !ok {
			continue
		}
		rows, err := tx.Query(ctx, `SELECT id::text FROM device
			WHERE tenant_id = $1 AND region_id = $2 AND deleted_at IS NULL
			  AND id <> $3::uuid AND (`+column+` = $4 OR `+previousColumn+` = $4)
			ORDER BY last_seen DESC NULLS LAST, id LIMIT 20`,
			s.tenantID, s.regionID, deviceID, binding.hmac)
		if err != nil {
			return fmt.Errorf("pipeline: query conflicting devices %s: %w", binding.field, err)
		}
		conflictingIDs := make([]string, 0, 4)
		for rows.Next() {
			var otherID string
			if scanErr := rows.Scan(&otherID); scanErr != nil {
				rows.Close()
				return fmt.Errorf("pipeline: scan conflicting device: %w", scanErr)
			}
			conflictingIDs = append(conflictingIDs, otherID)
		}
		if rowsErr := rows.Err(); rowsErr != nil {
			rows.Close()
			return fmt.Errorf("pipeline: iterate conflicting devices: %w", rowsErr)
		}
		rows.Close()
		for _, otherID := range conflictingIDs {
			if _, err := tx.Exec(ctx, `
				INSERT INTO device_identity_conflict (
					tenant_id, region_id, device_id, conflicting_device_id, field,
					value_cipher, value_hmac, source, weight, observed_at, created_by
				) VALUES ($1, $2, $3::uuid, $4::uuid, $5, $6, $7, $8, $9, $10, 'ingest-pipeline')
				ON CONFLICT (tenant_id, region_id, device_id, conflicting_device_id, field, value_hmac)
					WHERE status = 'OPEN' DO NOTHING`,
				s.tenantID, s.regionID, deviceID, otherID, binding.field, binding.cipher,
				binding.hmac, observation.source, observation.sourceWeight,
				observation.observedAt); err != nil {
				return fmt.Errorf("pipeline: record identity conflict %s: %w", binding.field, err)
			}
		}
	}
	return nil
}

func conflictFieldColumns(field string) (string, string, bool) {
	switch field {
	case "mac":
		return "mac_hmac", "mac_hmac_previous", true
	case "ip":
		return "ip_hmac", "ip_hmac_previous", true
	case "hostname":
		return "hostname_hmac", "hostname_hmac_previous", true
	default:
		return "", "", false
	}
}

func (s *PostgresEventSink) findDevice(ctx context.Context, tx pgx.Tx,
	macHashes, deviceHashes [][]byte, keyType string, ipIndex, hostnameIndex identity.IndexPair) (string, bool, bool, error) {
	if len(macHashes) == 0 && len(deviceHashes) == 0 {
		return "", false, false, nil
	}
	// 按主键类型拆分为简单等值查询，确保参数化执行计划稳定命中索引；
	// 避免 OR 夹杂相关 EXISTS 在 10k 设备规模下退化为全表扫描（含每行合并别名子查询）。
	lookup := func(query string, args ...any) (string, bool, error) {
		var id string
		err := tx.QueryRow(ctx, query, args...).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", false, nil
		}
		if err != nil {
			return "", false, fmt.Errorf("pipeline: find existing device: %w", err)
		}
		return id, true, nil
	}
	const (
		devicePrefix = `SELECT id FROM device
			WHERE tenant_id = $1 AND region_id = $2 AND deleted_at IS NULL AND `
		deviceOrder = ` ORDER BY last_seen DESC NULLS LAST, id LIMIT 1`
	)
	switch {
	case keyType == identity.KeyTypeIPHostname && len(ipIndex.Active) > 0 && len(hostnameIndex.Active) > 0:
		// ip:hostname 主键的 device_id_hash 由组合键派生，不等于 COALESCE(mac,hostname,ip) 任一单列 HMAC，
		// 需按 (ip_hmac, hostname_hmac) 成对匹配，否则同一设备每条事件都会被重复建档并触发身份冲突。
		if id, found, err := lookup(devicePrefix+`ip_hmac = $3 AND hostname_hmac = $4`+deviceOrder,
			s.tenantID, s.regionID, ipIndex.Active, hostnameIndex.Active); err != nil || found {
			return id, found, false, err
		}
		if len(ipIndex.Previous) > 0 && len(hostnameIndex.Previous) > 0 {
			if id, found, err := lookup(devicePrefix+`ip_hmac_previous = $3 AND hostname_hmac_previous = $4`+deviceOrder,
				s.tenantID, s.regionID, ipIndex.Previous, hostnameIndex.Previous); err != nil || found {
				return id, found, false, err
			}
		}
	case len(macHashes) > 0:
		// MAC 主键的 device_id_hash 与 mac_hmac 相等，只需匹配当前/轮换前列。
		if list, hashes := placeholderList(3, macHashes); list != "" {
			args := append([]any{s.tenantID, s.regionID}, hashes...)
			if id, found, err := lookup(devicePrefix+`mac_hmac IN (`+list+`)`+deviceOrder, args...); err != nil || found {
				return id, found, false, err
			}
			if id, found, err := lookup(devicePrefix+`mac_hmac_previous IN (`+list+`)`+deviceOrder, args...); err != nil || found {
				return id, found, false, err
			}
		}
	default:
		if list, hashes := placeholderList(3, deviceHashes); list != "" {
			args := append([]any{s.tenantID, s.regionID}, hashes...)
			if id, found, err := lookup(devicePrefix+`COALESCE(mac_hmac, hostname_hmac, ip_hmac) IN (`+list+`)`+deviceOrder, args...); err != nil || found {
				return id, found, false, err
			}
			if id, found, err := lookup(devicePrefix+`COALESCE(mac_hmac_previous, hostname_hmac_previous, ip_hmac_previous) IN (`+list+`)`+deviceOrder, args...); err != nil || found {
				return id, found, false, err
			}
		}
	}
	allHashes := make([][]byte, 0, len(macHashes)+len(deviceHashes))
	allHashes = append(allHashes, macHashes...)
	allHashes = append(allHashes, deviceHashes...)
	list, hashes := placeholderList(3, allHashes)
	if list == "" {
		return "", false, false, nil
	}
	aliasQuery := `SELECT d.id FROM device_merge_history m
		JOIN device d ON d.id = m.target_device_id
		 AND d.tenant_id = m.tenant_id AND d.region_id = m.region_id AND d.deleted_at IS NULL
		WHERE m.tenant_id = $1 AND m.region_id = $2 AND m.status = 'MERGED'
		  AND m.source_hash IN (` + list + `)
		ORDER BY d.last_seen DESC NULLS LAST, d.id LIMIT 1`
	args := append([]any{s.tenantID, s.regionID}, hashes...)
	if id, found, err := lookup(aliasQuery, args...); err != nil || found {
		return id, found, true, err
	}
	return "", false, false, nil
}

func placeholderList(start int, hashes [][]byte) (string, []any) {
	placeholders := make([]string, len(hashes))
	args := make([]any, 0, len(hashes))
	for index, hash := range hashes {
		placeholders[index] = fmt.Sprintf("$%d", start+index)
		args = append(args, hash)
	}
	return strings.Join(placeholders, ","), args
}

func (s *PostgresEventSink) encrypt(ctx context.Context, value string) ([]byte, error) {
	if value == "" {
		return nil, nil
	}
	ciphertext, err := s.cipher.Encrypt(ctx, value)
	if err != nil {
		return nil, fmt.Errorf("pipeline: encrypt device identity: %w", err)
	}
	return ciphertext, nil
}

func (s *PostgresEventSink) indexPair(ctx context.Context, value, field string) (identity.IndexPair, error) {
	if value == "" {
		return identity.IndexPair{}, nil
	}
	pair, err := s.deriver.IndexPairContext(ctx, s.tenantID, s.regionID, field, value)
	if err != nil {
		return identity.IndexPair{}, fmt.Errorf("pipeline: index device identity: %w", err)
	}
	return pair, nil
}

func collectHashes(values ...[]byte) [][]byte {
	seen := make(map[string]struct{}, len(values))
	result := make([][]byte, 0, len(values))
	for _, value := range values {
		if len(value) == 0 {
			continue
		}
		key := string(value)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, value)
	}
	return result
}

func nullableBytes(value []byte) any {
	if len(value) == 0 {
		return nil
	}
	return value
}

func (s *PostgresEventSink) emitNext(ctx context.Context, event ingest.NormalizedEvent) error {
	if s.next == nil {
		return nil
	}
	return s.next.Emit(ctx, event)
}

func stringifyField(value any) string {
	text, _ := value.(string)
	return strings.TrimSpace(text)
}

func truncateText(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}
