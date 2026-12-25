package ippool

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/l3"
)

// PostgresStore 使用 V25 ip_pool 表持久化 IP 池，并解密设备当前 IP 计算利用率。
type PostgresStore struct {
	pool   *pgxpool.Pool
	cipher *l3.EnvelopeService
}

func NewPostgresStore(pool *pgxpool.Pool, cipher *l3.EnvelopeService) *PostgresStore {
	return &PostgresStore{pool: pool, cipher: cipher}
}

var _ Store = (*PostgresStore)(nil)

const poolSelectColumns = `pool_id, tenant_id::text, region_id::text, name, cidr, vlan,
	description, created_by, created_at, updated_by, updated_at`

func (s *PostgresStore) Create(ctx context.Context, scope Scope, pool Pool) (Pool, error) {
	if s == nil || s.pool == nil {
		return Pool{}, errors.New("ippool: postgres store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Pool{}, fmt.Errorf("ippool: begin create pool: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setPoolScope(ctx, tx, scope); err != nil {
		return Pool{}, err
	}
	row := tx.QueryRow(ctx, `
		INSERT INTO ip_pool (
			pool_id, tenant_id, region_id, name, cidr, vlan, description,
			created_by, created_at, updated_by, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING `+poolSelectColumns,
		pool.PoolID, scope.TenantID, scope.RegionID, pool.Name, pool.CIDR, pool.VLAN,
		pool.Description, pool.CreatedBy, pool.CreatedAt, pool.UpdatedBy, pool.UpdatedAt)
	saved, err := scanPool(row)
	if err != nil {
		if isUniqueViolation(err) {
			return Pool{}, ErrConflict
		}
		return Pool{}, fmt.Errorf("ippool: insert pool: %w", err)
	}
	saved.TotalAddresses = pool.TotalAddresses
	ips, err := s.deviceIPsTx(ctx, tx, scope)
	if err != nil {
		return Pool{}, err
	}
	saved.UsedAddresses = countUsed(saved.CIDR, ips)
	saved.Utilization = utilization(saved.UsedAddresses, saved.TotalAddresses)
	if err := tx.Commit(ctx); err != nil {
		return Pool{}, fmt.Errorf("ippool: commit create pool: %w", err)
	}
	return saved, nil
}

func (s *PostgresStore) List(ctx context.Context, scope Scope) ([]Pool, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("ippool: postgres store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("ippool: begin list pools: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setPoolScope(ctx, tx, scope); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT `+poolSelectColumns+`
		FROM ip_pool WHERE tenant_id = $1 AND region_id = $2 ORDER BY lower(name), pool_id`,
		scope.TenantID, scope.RegionID)
	if err != nil {
		return nil, fmt.Errorf("ippool: query pools: %w", err)
	}
	defer rows.Close()
	items := []Pool{}
	for rows.Next() {
		item, scanErr := scanPool(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("ippool: scan pool: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ippool: iterate pools: %w", err)
	}
	rows.Close()
	ips, err := s.deviceIPsTx(ctx, tx, scope)
	if err != nil {
		return nil, err
	}
	for index := range items {
		ones := 0
		if _, network, parseErr := net.ParseCIDR(items[index].CIDR); parseErr == nil {
			ones, _ = network.Mask.Size()
		}
		items[index].TotalAddresses = totalAddresses(ones)
		items[index].UsedAddresses = countUsed(items[index].CIDR, ips)
		items[index].Utilization = utilization(items[index].UsedAddresses, items[index].TotalAddresses)
	}
	sort.SliceStable(items, func(i, j int) bool {
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("ippool: commit list pools: %w", err)
	}
	return items, nil
}

func (s *PostgresStore) deviceIPsTx(
	ctx context.Context, tx pgx.Tx, scope Scope,
) ([]net.IP, error) {
	rows, err := tx.Query(ctx, `SELECT ip_cipher FROM device
		WHERE tenant_id = $1 AND region_id = $2 AND deleted_at IS NULL
		  AND ip_cipher IS NOT NULL
		ORDER BY id LIMIT 50000`, scope.TenantID, scope.RegionID)
	if err != nil {
		return nil, fmt.Errorf("ippool: query device ips: %w", err)
	}
	defer rows.Close()
	ips := make([]net.IP, 0)
	for rows.Next() {
		var cipher []byte
		if err := rows.Scan(&cipher); err != nil {
			return nil, fmt.Errorf("ippool: scan device ip: %w", err)
		}
		if s.cipher == nil || len(cipher) == 0 {
			continue
		}
		plaintext, decryptErr := s.cipher.Decrypt(ctx, cipher)
		if decryptErr != nil {
			continue
		}
		parsed := net.ParseIP(strings.TrimSpace(plaintext))
		if parsed == nil || parsed.To4() == nil {
			continue
		}
		ips = append(ips, parsed.To4())
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ippool: iterate device ips: %w", err)
	}
	return ips, nil
}

func countUsed(cidr string, ips []net.IP) int {
	_, network, err := net.ParseCIDR(cidr)
	if err != nil {
		return 0
	}
	unique := make(map[string]struct{})
	for _, ip := range ips {
		if network.Contains(ip) {
			unique[ip.String()] = struct{}{}
		}
	}
	return len(unique)
}

func setPoolScope(ctx context.Context, tx pgx.Tx, scope Scope) error {
	if scope.TenantID == "" || scope.RegionID == "" {
		return fmt.Errorf("%w: tenant and region scope are required", ErrInvalid)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		return fmt.Errorf("ippool: set tenant and region scope: %w", err)
	}
	return nil
}

func scanPool(row interface{ Scan(...any) error }) (Pool, error) {
	var pool Pool
	var createdAt, updatedAt time.Time
	if err := row.Scan(
		&pool.PoolID, &pool.TenantID, &pool.RegionID, &pool.Name, &pool.CIDR,
		&pool.VLAN, &pool.Description, &pool.CreatedBy, &createdAt,
		&pool.UpdatedBy, &updatedAt,
	); err != nil {
		return Pool{}, err
	}
	pool.CreatedAt = createdAt.UTC()
	pool.UpdatedAt = updatedAt.UTC()
	return pool, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
