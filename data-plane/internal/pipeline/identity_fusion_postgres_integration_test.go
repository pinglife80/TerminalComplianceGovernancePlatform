package pipeline_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/l3"
	"github.com/tcgp/data-plane/internal/pipeline"
)

// FR-IDN-02：按来源权重与 24h 时间衰减融合身份字段，并将跨设备冲突写入待确认队列。
func TestPostgresEventSinkFusesIdentityAndRecordsConflict(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}
	tenantID := randomUUID(t)
	regionID := randomUUID(t)
	t.Cleanup(func() { cleanupScope(t, pool, tenantID, regionID) })

	deriver := testIdentityDeriver(t, tenantID)
	kms, err := l3.NewLocalFakeKMS(map[string][]byte{
		"pipeline-test": []byte("pipeline-test-kek-0123456789abcdef"),
	})
	if err != nil {
		t.Fatalf("new fake kms: %v", err)
	}
	cipher, err := l3.NewEnvelopeService(kms, "pipeline-test", nil)
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	sink, err := pipeline.NewPostgresEventSink(pool, deriver, cipher, tenantID, regionID, nil)
	if err != nil {
		t.Fatalf("new sink: %v", err)
	}

	mac := "00:00:5E:00:53:31"
	t1 := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	emit := func(eventID, sourceID, source string, at time.Time, ipHostname string) {
		t.Helper()
		event := ingest.NormalizedEvent{
			EventID: eventID, SourceID: sourceID, SourceType: "http_pull", Source: source,
			Time: at, IngestTime: at, TraceID: "trace-" + eventID,
			DeviceKeys: []ingest.DeviceKey{
				{Type: "mac", Value: mac, Priority: 1},
				{Type: "ip_hostname", Value: ipHostname, Priority: 4},
			},
			Fields:  map[string]any{"event": map[string]any{"type": "presence"}},
			Quality: ingest.Quality{Score: 0.9, SourceTrust: 0.9},
		}
		if emitErr := sink.Emit(ctx, event); emitErr != nil {
			t.Fatalf("emit %s: %v", eventID, emitErr)
		}
	}

	// 控制器高可信观测（1.0 × 0.9）。
	emit("evt-fuse-1", "controller-1", "nac/controller", t1, "192.0.2.10|fuse-ws-01")
	// NetFlow 低可信观测（0.6 × 0.9 = 0.54）发生在 10 分钟后：当前 0.9 衰减后仍高于 0.54，保留原 IP/主机名。
	emit("evt-fuse-2", "netflow-collector", "flow/netflow", t1.Add(10*time.Minute), "192.0.2.20|fuse-ws-02")

	macHMAC, err := deriver.IndexContext(ctx, tenantID, regionID, "mac", mac)
	if err != nil {
		t.Fatalf("index mac: %v", err)
	}
	readDevice := func() (id, ip, hostname string, macScore, ipScore, hostnameScore float64) {
		t.Helper()
		tx, beginErr := pool.Begin(ctx)
		if beginErr != nil {
			t.Fatalf("begin read device: %v", beginErr)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, scopeErr := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
			set_config('tcgp.region_id', $2, true)`, tenantID, regionID); scopeErr != nil {
			t.Fatalf("set read scope: %v", scopeErr)
		}
		var ipCipher, hostnameCipher []byte
		if scanErr := tx.QueryRow(ctx, `SELECT id::text, ip_cipher, hostname_cipher,
			mac_score::float8, ip_score::float8, hostname_score::float8
			FROM device WHERE tenant_id = $1 AND region_id = $2 AND mac_hmac = $3`,
			tenantID, regionID, macHMAC).Scan(
			&id, &ipCipher, &hostnameCipher, &macScore, &ipScore, &hostnameScore); scanErr != nil {
			t.Fatalf("read device: %v", scanErr)
		}
		ipPlain, decryptErr := cipher.Decrypt(ctx, ipCipher)
		if decryptErr != nil {
			t.Fatalf("decrypt ip: %v", decryptErr)
		}
		hostPlain, decryptErr := cipher.Decrypt(ctx, hostnameCipher)
		if decryptErr != nil {
			t.Fatalf("decrypt hostname: %v", decryptErr)
		}
		_ = tx.Commit(ctx)
		return id, ipPlain, hostPlain, macScore, ipScore, hostnameScore
	}
	deviceID, ipPlain, hostPlain, macScore, ipScore, hostnameScore := readDevice()
	if ipPlain != "192.0.2.10" || hostPlain != "fuse-ws-01" || macScore != 0.9 ||
		ipScore != 0.9 || hostnameScore != 0.9 {
		t.Fatalf("after low-trust event ip=%s hostname=%s scores=%v/%v/%v",
			ipPlain, hostPlain, macScore, ipScore, hostnameScore)
	}
	// 低可信观测仍写入身份历史，且 weight 记录解析后的来源权重 0.6。
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin history query: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, tenantID, regionID); err != nil {
		t.Fatalf("set history scope: %v", err)
	}
	var historyCount int
	var latestWeight float64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM device_identity_history
		WHERE tenant_id = $1 AND region_id = $2`, tenantID, regionID).Scan(&historyCount); err != nil {
		t.Fatalf("count history: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT weight::float8 FROM device_identity_history
		WHERE tenant_id = $1 AND region_id = $2 AND field = 'ip'
		ORDER BY observed_at DESC LIMIT 1`, tenantID, regionID).Scan(&latestWeight); err != nil {
		t.Fatalf("query latest history weight: %v", err)
	}
	_ = tx.Rollback(ctx)
	if historyCount != 6 || latestWeight != 0.6 {
		t.Fatalf("history count=%d latest weight=%v", historyCount, latestWeight)
	}

	// 30 小时后 NetFlow 观测：原高可信 IP 已衰减到 0.3789，低于新观测 0.54，允许替换。
	emit("evt-fuse-3", "netflow-collector", "flow/netflow", t1.Add(30*time.Hour), "192.0.2.30|fuse-ws-03")
	if _, ipPlain, hostPlain, _, ipScore, hostnameScore = readDevice(); ipPlain != "192.0.2.30" ||
		hostPlain != "fuse-ws-03" || ipScore != 0.54 || hostnameScore != 0.54 {
		t.Fatalf("after decayed event ip=%s hostname=%s ipScore=%v hostScore=%v",
			ipPlain, hostPlain, ipScore, hostnameScore)
	}

	// 另一台设备已绑定 shared-host，设备 A 上报同主机名应进入待确认队列。
	otherMAC := "00:00:5E:00:53:32"
	otherMacHMAC, err := deriver.IndexContext(ctx, tenantID, regionID, "mac", otherMAC)
	if err != nil {
		t.Fatalf("index other mac: %v", err)
	}
	sharedHMAC, err := deriver.IndexContext(ctx, tenantID, regionID, "hostname", "shared-host")
	if err != nil {
		t.Fatalf("index shared hostname: %v", err)
	}
	otherMacCipher, _ := cipher.Encrypt(ctx, otherMAC)
	sharedCipher, _ := cipher.Encrypt(ctx, "shared-host")
	var otherDeviceID string
	execScoped(t, pool, tenantID, regionID, `INSERT INTO device (
		tenant_id, region_id, mac_cipher, mac_hmac, hostname_cipher, hostname_hmac,
		hostname_score, hostname_observed_at, status, first_seen, last_seen, created_by, updated_by
	) VALUES ($1, $2, $3, $4, $5, $6, 0.9, $7, 'ACTIVE', $7, $7, 'test', 'test')`,
		tenantID, regionID, otherMacCipher, otherMacHMAC,
		sharedCipher, sharedHMAC, t1.Add(29*time.Hour))

	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin other device query: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, tenantID, regionID); err != nil {
		t.Fatalf("set other query scope: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT id::text FROM device
		WHERE tenant_id = $1 AND region_id = $2 AND mac_hmac = $3`,
		tenantID, regionID, otherMacHMAC).Scan(&otherDeviceID); err != nil {
		t.Fatalf("query other device: %v", err)
	}
	_ = tx.Rollback(ctx)

	emit("evt-fuse-4", "controller-1", "nac/controller", t1.Add(31*time.Hour),
		"192.0.2.40|shared-host")
	emit("evt-fuse-5", "controller-1", "nac/controller", t1.Add(32*time.Hour),
		"192.0.2.41|shared-host")

	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin conflict query: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, tenantID, regionID); err != nil {
		t.Fatalf("set conflict scope: %v", err)
	}
	var conflictCount int
	var conflictField, conflictStatus, conflictDeviceID, conflictOtherID string
	var conflictWeight float64
	var conflictCipherLen int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM device_identity_conflict
		WHERE tenant_id = $1 AND region_id = $2 AND status = 'OPEN'`,
		tenantID, regionID).Scan(&conflictCount); err != nil {
		t.Fatalf("count conflicts: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT field, status, device_id::text, conflicting_device_id::text,
		weight::float8, octet_length(value_cipher)
		FROM device_identity_conflict
		WHERE tenant_id = $1 AND region_id = $2 AND status = 'OPEN' LIMIT 1`,
		tenantID, regionID).Scan(&conflictField, &conflictStatus, &conflictDeviceID,
		&conflictOtherID, &conflictWeight, &conflictCipherLen); err != nil {
		t.Fatalf("query conflict: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit conflict verify: %v", err)
	}
	if conflictCount != 1 || conflictField != "hostname" || conflictStatus != "OPEN" ||
		conflictDeviceID != deviceID || conflictOtherID != otherDeviceID ||
		conflictWeight != 1.0 || conflictCipherLen == 0 {
		t.Fatalf("conflict count=%d field=%s status=%s device=%s other=%s weight=%v cipherLen=%d",
			conflictCount, conflictField, conflictStatus, conflictDeviceID, conflictOtherID,
			conflictWeight, conflictCipherLen)
	}
}
