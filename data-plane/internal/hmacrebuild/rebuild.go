// Package hmacrebuild 在 HMAC 盐轮换双写窗口内重建区域 HMAC 索引。
//
// 设计依据：系统设计 §8.4、STD-DATA-001 §6/§11、STD-DB-001 §11/§12。
// 重建按批解密 L3 密文（仅进程内存）并以当前盐重算索引，同时校验旧索引与配置的上一代盐一致；
// 旧盐不匹配或无法映射的行 fail-closed，不写日志/不输出明文与盐。
package hmacrebuild

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/identity"
	"github.com/tcgp/data-plane/internal/l3"
)

const zeroUUID = "00000000-0000-0000-0000-000000000000"

// ErrRotationInactive 表示未配置上一代 HMAC 盐，重建必须在双写窗口内执行。
var ErrRotationInactive = errors.New("hmacrebuild: HMAC salt rotation window is not active")

// Options 控制批量大小、批间暂停、dry-run 与日志。
type Options struct {
	BatchSize int
	Pause     time.Duration
	DryRun    bool
	Logger    *log.Logger
}

// TableStats 是单表重建统计。
type TableStats struct {
	Scanned  int64
	Updated  int64
	Verified int64
	Unmapped int64
}

// Summary 是本次重建汇总；Unmapped > 0 时不得关闭双写窗口。
type Summary struct {
	Device           TableStats
	IdentityHistory  TableStats
	EventRecord      TableStats
	Compliance       TableStats
	Action           TableStats
	ActionDeadLetter TableStats
	ActionAlert      TableStats
	Alert            TableStats
	Mappings         int
	Unmapped         int64
}

type runner struct {
	pool     *pgxpool.Pool
	cipher   *l3.EnvelopeService
	deriver  *identity.Deriver
	tenantID string
	regionID string
	options  Options
	logger   *log.Logger
	mapping  map[string][]byte
	active   map[string]struct{}
}

// Run 分批重建指定租户/区域的 HMAC 索引；可重跑且按主键游标断点续扫。
func Run(ctx context.Context, pool *pgxpool.Pool, cipher *l3.EnvelopeService,
	deriver *identity.Deriver, tenantID, regionID string, options Options,
) (Summary, error) {
	if pool == nil || cipher == nil || deriver == nil {
		return Summary{}, errors.New("hmacrebuild: pool, L3 cipher and identity deriver are required")
	}
	if tenantID == "" || regionID == "" {
		return Summary{}, errors.New("hmacrebuild: tenant and region are required")
	}
	if !deriver.RotationActive() {
		return Summary{}, ErrRotationInactive
	}
	if options.BatchSize <= 0 {
		options.BatchSize = 200
	}
	if options.Pause < 0 {
		return Summary{}, errors.New("hmacrebuild: pause must not be negative")
	}
	logger := options.Logger
	if logger == nil {
		logger = log.Default()
	}
	r := &runner{
		pool: pool, cipher: cipher, deriver: deriver,
		tenantID: tenantID, regionID: regionID, options: options, logger: logger,
		mapping: make(map[string][]byte), active: make(map[string]struct{}),
	}
	summary := Summary{}
	if err := r.rebuildDevice(ctx, &summary.Device); err != nil {
		return Summary{}, err
	}
	if err := r.rebuildIdentityHistory(ctx, &summary.IdentityHistory); err != nil {
		return Summary{}, err
	}
	derived := []struct {
		table    string
		previous bool
		stats    *TableStats
	}{
		{"event_record", true, &summary.EventRecord},
		{"compliance_result", true, &summary.Compliance},
		{"action", true, &summary.Action},
		{"action_dead_letter", false, &summary.ActionDeadLetter},
		{"action_alert", false, &summary.ActionAlert},
		{"alert", false, &summary.Alert},
	}
	for _, item := range derived {
		if err := r.rebuildDerived(ctx, item.table, item.previous, item.stats); err != nil {
			return Summary{}, err
		}
	}
	summary.Mappings = len(r.mapping)
	for _, stats := range []TableStats{
		summary.Device, summary.IdentityHistory, summary.EventRecord, summary.Compliance,
		summary.Action, summary.ActionDeadLetter, summary.ActionAlert, summary.Alert,
	} {
		summary.Unmapped += stats.Unmapped
	}
	return summary, nil
}

func (r *runner) rebuildDevice(ctx context.Context, stats *TableStats) error {
	cursor := zeroUUID
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		tx, err := r.begin(ctx)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id::text,
				mac_cipher, mac_hmac, mac_hmac_previous,
				ip_cipher, ip_hmac, ip_hmac_previous,
				hostname_cipher, hostname_hmac, hostname_hmac_previous
			FROM device
			WHERE tenant_id = $1 AND region_id = $2 AND id > $3::uuid
			ORDER BY id LIMIT $4`, r.tenantID, r.regionID, cursor, r.options.BatchSize)
		if err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("hmacrebuild: scan device: %w", err)
		}
		type deviceRow struct {
			id                                     string
			macCipher, macHash, macPrev            []byte
			ipCipher, ipHash, ipPrev               []byte
			hostnameCipher, hostnameHash, hostPrev []byte
		}
		batch := make([]deviceRow, 0, r.options.BatchSize)
		for rows.Next() {
			var row deviceRow
			if err := rows.Scan(&row.id, &row.macCipher, &row.macHash, &row.macPrev,
				&row.ipCipher, &row.ipHash, &row.ipPrev,
				&row.hostnameCipher, &row.hostnameHash, &row.hostPrev); err != nil {
				rows.Close()
				_ = tx.Rollback(ctx)
				return fmt.Errorf("hmacrebuild: read device batch: %w", err)
			}
			batch = append(batch, row)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			_ = tx.Rollback(ctx)
			return fmt.Errorf("hmacrebuild: iterate device batch: %w", err)
		}
		rows.Close()
		if len(batch) == 0 {
			_ = tx.Commit(ctx)
			return nil
		}
		for _, row := range batch {
			stats.Scanned++
			macPair, err := r.reconcile(ctx, "mac", row.macCipher, row.macHash, row.macPrev)
			if err != nil {
				_ = tx.Rollback(ctx)
				return fmt.Errorf("hmacrebuild: device %s mac: %w", row.id, err)
			}
			ipPair, err := r.reconcile(ctx, "ip", row.ipCipher, row.ipHash, row.ipPrev)
			if err != nil {
				_ = tx.Rollback(ctx)
				return fmt.Errorf("hmacrebuild: device %s ip: %w", row.id, err)
			}
			hostPair, err := r.reconcile(ctx, "hostname", row.hostnameCipher, row.hostnameHash, row.hostPrev)
			if err != nil {
				_ = tx.Rollback(ctx)
				return fmt.Errorf("hmacrebuild: device %s hostname: %w", row.id, err)
			}
			changed := !bytes.Equal(row.macHash, macPair.Active) || !bytes.Equal(row.macPrev, macPair.Previous) ||
				!bytes.Equal(row.ipHash, ipPair.Active) || !bytes.Equal(row.ipPrev, ipPair.Previous) ||
				!bytes.Equal(row.hostnameHash, hostPair.Active) || !bytes.Equal(row.hostPrev, hostPair.Previous)
			if changed && !r.options.DryRun {
				if _, err := tx.Exec(ctx, `UPDATE device SET
						mac_hmac = $3, mac_hmac_previous = $4,
						ip_hmac = $5, ip_hmac_previous = $6,
						hostname_hmac = $7, hostname_hmac_previous = $8
					WHERE tenant_id = $1 AND region_id = $2 AND id = $9::uuid`,
					r.tenantID, r.regionID,
					nullable(macPair.Active), nullable(macPair.Previous),
					nullable(ipPair.Active), nullable(ipPair.Previous),
					nullable(hostPair.Active), nullable(hostPair.Previous), row.id); err != nil {
					_ = tx.Rollback(ctx)
					return fmt.Errorf("hmacrebuild: update device %s: %w", row.id, err)
				}
			}
			if changed {
				stats.Updated++
			} else {
				stats.Verified++
			}
			r.recordDeviceMappings(macPair, ipPair, hostPair)
		}
		cursor = batch[len(batch)-1].id
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("hmacrebuild: commit device batch: %w", err)
		}
		r.logger.Printf("hmacrebuild table=device cursor=%s scanned=%d updated=%d verified=%d",
			cursor, stats.Scanned, stats.Updated, stats.Verified)
		if err := r.pause(ctx); err != nil {
			return err
		}
	}
}

func (r *runner) rebuildIdentityHistory(ctx context.Context, stats *TableStats) error {
	cursor := zeroUUID
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		tx, err := r.begin(ctx)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id::text, field, value_cipher, value_hmac, value_hmac_previous
			FROM device_identity_history
			WHERE tenant_id = $1 AND region_id = $2 AND id > $3::uuid
			ORDER BY id LIMIT $4`, r.tenantID, r.regionID, cursor, r.options.BatchSize)
		if err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("hmacrebuild: scan device_identity_history: %w", err)
		}
		type historyRow struct {
			id, field       string
			valueCipher     []byte
			valueHash, prev []byte
		}
		batch := make([]historyRow, 0, r.options.BatchSize)
		for rows.Next() {
			var row historyRow
			if err := rows.Scan(&row.id, &row.field, &row.valueCipher, &row.valueHash, &row.prev); err != nil {
				rows.Close()
				_ = tx.Rollback(ctx)
				return fmt.Errorf("hmacrebuild: read history batch: %w", err)
			}
			batch = append(batch, row)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			_ = tx.Rollback(ctx)
			return fmt.Errorf("hmacrebuild: iterate history batch: %w", err)
		}
		rows.Close()
		if len(batch) == 0 {
			_ = tx.Commit(ctx)
			return nil
		}
		for _, row := range batch {
			stats.Scanned++
			pair, err := r.reconcile(ctx, row.field, row.valueCipher, row.valueHash, row.prev)
			if err != nil {
				_ = tx.Rollback(ctx)
				return fmt.Errorf("hmacrebuild: identity history %s: %w", row.id, err)
			}
			changed := !bytes.Equal(row.valueHash, pair.Active) || !bytes.Equal(row.prev, pair.Previous)
			if changed && !r.options.DryRun {
				if _, err := tx.Exec(ctx, `UPDATE device_identity_history
					SET value_hmac = $3, value_hmac_previous = $4
					WHERE tenant_id = $1 AND region_id = $2 AND id = $5::uuid`,
					r.tenantID, r.regionID, nullable(pair.Active), nullable(pair.Previous), row.id); err != nil {
					_ = tx.Rollback(ctx)
					return fmt.Errorf("hmacrebuild: update identity history %s: %w", row.id, err)
				}
			}
			if changed {
				stats.Updated++
			} else {
				stats.Verified++
			}
			r.recordMapping(pair)
		}
		cursor = batch[len(batch)-1].id
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("hmacrebuild: commit history batch: %w", err)
		}
		r.logger.Printf("hmacrebuild table=device_identity_history cursor=%s scanned=%d updated=%d verified=%d",
			cursor, stats.Scanned, stats.Updated, stats.Verified)
		if err := r.pause(ctx); err != nil {
			return err
		}
	}
}

func (r *runner) rebuildDerived(ctx context.Context, table string, hasPrevious bool, stats *TableStats) error {
	query := fmt.Sprintf(`SELECT id::text, device_id_hash, device_id_hash_previous
		FROM %s WHERE tenant_id = $1 AND region_id = $2 AND id > $3::uuid
		ORDER BY id LIMIT $4`, table)
	if !hasPrevious {
		query = fmt.Sprintf(`SELECT id::text, device_id_hash, NULL::bytea
			FROM %s WHERE tenant_id = $1 AND region_id = $2 AND id > $3::uuid
			ORDER BY id LIMIT $4`, table)
	}
	cursor := zeroUUID
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		tx, err := r.begin(ctx)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, query, r.tenantID, r.regionID, cursor, r.options.BatchSize)
		if err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("hmacrebuild: scan %s: %w", table, err)
		}
		type derivedRow struct {
			id            string
			current, prev []byte
		}
		batch := make([]derivedRow, 0, r.options.BatchSize)
		for rows.Next() {
			var row derivedRow
			if err := rows.Scan(&row.id, &row.current, &row.prev); err != nil {
				rows.Close()
				_ = tx.Rollback(ctx)
				return fmt.Errorf("hmacrebuild: read %s batch: %w", table, err)
			}
			batch = append(batch, row)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			_ = tx.Rollback(ctx)
			return fmt.Errorf("hmacrebuild: iterate %s batch: %w", table, err)
		}
		rows.Close()
		if len(batch) == 0 {
			_ = tx.Commit(ctx)
			return nil
		}
		for _, row := range batch {
			stats.Scanned++
			switch {
			case len(row.current) == 0 && len(row.prev) == 0:
				stats.Verified++
			case len(row.prev) > 0:
				if len(row.current) == 0 {
					_ = tx.Rollback(ctx)
					return fmt.Errorf("hmacrebuild: %s row %s has previous hash without active hash", table, row.id)
				}
				if err := addMapping(r.mapping, r.active, row.prev, row.current); err != nil {
					_ = tx.Rollback(ctx)
					return fmt.Errorf("hmacrebuild: %s row %s: %w", table, row.id, err)
				}
				stats.Verified++
			default:
				newHash, mapped := r.mapping[string(row.current)]
				if !mapped {
					if _, active := r.active[string(row.current)]; active {
						stats.Verified++
						continue
					}
					stats.Unmapped++
					continue
				}
				if !r.options.DryRun {
					update := fmt.Sprintf(`UPDATE %s SET device_id_hash = $4, device_id_hash_previous = $5
						WHERE tenant_id = $1 AND region_id = $2 AND id = $3::uuid`, table)
					args := []any{r.tenantID, r.regionID, row.id, nullable(newHash), nullable(row.current)}
					if !hasPrevious {
						update = fmt.Sprintf(`UPDATE %s SET device_id_hash = $4
							WHERE tenant_id = $1 AND region_id = $2 AND id = $3::uuid`, table)
						args = []any{r.tenantID, r.regionID, row.id, nullable(newHash)}
					}
					if _, err := tx.Exec(ctx, update, args...); err != nil {
						_ = tx.Rollback(ctx)
						return fmt.Errorf("hmacrebuild: update %s %s: %w", table, row.id, err)
					}
				}
				stats.Updated++
			}
		}
		cursor = batch[len(batch)-1].id
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("hmacrebuild: commit %s batch: %w", table, err)
		}
		r.logger.Printf("hmacrebuild table=%s cursor=%s scanned=%d updated=%d verified=%d unmapped=%d",
			table, cursor, stats.Scanned, stats.Updated, stats.Verified, stats.Unmapped)
		if err := r.pause(ctx); err != nil {
			return err
		}
	}
}

func (r *runner) reconcile(ctx context.Context, field string, ciphertext, storedActive, storedPrevious []byte) (
	identity.IndexPair, error,
) {
	if len(ciphertext) == 0 {
		if len(storedActive) > 0 || len(storedPrevious) > 0 {
			return identity.IndexPair{}, errors.New("stored index exists without ciphertext")
		}
		return identity.IndexPair{}, nil
	}
	plaintext, err := r.cipher.Decrypt(ctx, ciphertext)
	if err != nil {
		return identity.IndexPair{}, fmt.Errorf("decrypt %s ciphertext: %w", field, err)
	}
	if plaintext == "" {
		return identity.IndexPair{}, errors.New("decrypted value is empty")
	}
	pair, err := r.deriver.IndexPairContext(ctx, r.tenantID, r.regionID, field, plaintext)
	if err != nil {
		return identity.IndexPair{}, err
	}
	if len(pair.Previous) == 0 {
		return identity.IndexPair{}, ErrRotationInactive
	}
	switch {
	case len(storedPrevious) > 0:
		if !bytes.Equal(storedActive, pair.Active) || !bytes.Equal(storedPrevious, pair.Previous) {
			return identity.IndexPair{}, errors.New("stored active/previous indexes do not match previous salt configuration")
		}
	case len(storedActive) == 0:
		return identity.IndexPair{}, errors.New("stored index missing for encrypted value")
	case bytes.Equal(storedActive, pair.Previous):
		// 轮换前旧行：主列仍是上一代索引，重建时切换到当前盐并保留上一代。
	case bytes.Equal(storedActive, pair.Active):
		// 滚动升级期间已写入当前盐但未写上一代的过渡行，补齐上一代即可。
	default:
		return identity.IndexPair{}, errors.New("stored index does not match active or previous salt")
	}
	return pair, nil
}

func (r *runner) recordDeviceMappings(pairs ...identity.IndexPair) {
	for _, pair := range pairs {
		r.recordMapping(pair)
	}
}

func (r *runner) recordMapping(pair identity.IndexPair) {
	if len(pair.Active) == 0 || len(pair.Previous) == 0 {
		return
	}
	if _, exists := r.active[string(pair.Active)]; !exists {
		r.active[string(pair.Active)] = struct{}{}
	}
	// 同一旧值在同一字段下确定性映射到同一新值；冲突时保留首个并在重建阶段校验。
	if _, exists := r.mapping[string(pair.Previous)]; !exists {
		r.mapping[string(pair.Previous)] = append([]byte(nil), pair.Active...)
	}
}

func addMapping(mapping map[string][]byte, active map[string]struct{}, oldHash, newHash []byte) error {
	if len(oldHash) == 0 || len(newHash) == 0 {
		return nil
	}
	if existing, ok := mapping[string(oldHash)]; ok && !bytes.Equal(existing, newHash) {
		return errors.New("conflicting HMAC index mapping")
	}
	mapping[string(oldHash)] = append([]byte(nil), newHash...)
	active[string(newHash)] = struct{}{}
	return nil
}

func (r *runner) begin(ctx context.Context) (pgx.Tx, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("hmacrebuild: begin batch transaction: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, r.tenantID, r.regionID); err != nil {
		_ = tx.Rollback(ctx)
		return nil, fmt.Errorf("hmacrebuild: set tenant and region scope: %w", err)
	}
	return tx, nil
}

func (r *runner) pause(ctx context.Context) error {
	if r.options.Pause <= 0 {
		return nil
	}
	timer := time.NewTimer(r.options.Pause)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func nullable(value []byte) any {
	if len(value) == 0 {
		return nil
	}
	return value
}
