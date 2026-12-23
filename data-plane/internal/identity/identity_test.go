package identity

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"testing/quick"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/l3"
)

const (
	stableMAC   = "00:00:5E:00:53:01"
	certPrint   = "aabbccddeeff00112233445566778899aabbccdd"
	stableIPv6  = "2001:db8::200:5eff:fe00:5301"
	privacyIPv6 = "2001:db8::abcd"
)

var localMAC = "02" + stableMAC[2:]

func newTestDeriver(t *testing.T, pepper []byte, tenantMasters map[string][]byte) *Deriver {
	t.Helper()
	kms, err := l3.NewLocalFakeKMSWithHMACKeys(nil, tenantMasters)
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	tenantKeyIDs := make(map[string]string, len(tenantMasters))
	for tenantID := range tenantMasters {
		tenantKeyIDs[tenantID] = tenantID
	}
	source, err := l3.NewKMSHMACSaltSource(kms, tenantKeyIDs)
	if err != nil {
		t.Fatalf("new KMS HMAC salt source: %v", err)
	}
	deriver, err := NewDeriver(pepper, source)
	if err != nil {
		t.Fatalf("NewDeriver: %v", err)
	}
	return deriver
}

func testTenantMasters() map[string][]byte {
	return map[string][]byte{
		"tenant-a": bytes.Repeat([]byte{0x24}, 32),
		"tenant-b": bytes.Repeat([]byte{0x25}, 32),
	}
}

func testDeriver(t *testing.T) *Deriver {
	t.Helper()
	return newTestDeriver(t, bytes.Repeat([]byte{0x42}, 32), testTenantMasters())
}

func key(keyType, value string) ingest.DeviceKey {
	return ingest.DeviceKey{Type: keyType, Value: value}
}

func mustDerive(t *testing.T, deriver *Deriver, in Input) Result {
	t.Helper()
	result, err := deriver.Derive(in)
	if err != nil {
		t.Fatalf("Derive: %v", err)
	}
	return result
}

func TestDerivePriorityAndExclusions(t *testing.T) {
	deriver := testDeriver(t)
	allKeys := []ingest.DeviceKey{
		key(KeyTypeMAC, stableMAC),
		key(KeyTypeCertFingerprint, certPrint),
		key(KeyTypeAccount, "Alice"),
		key(KeyTypeIPHostname, "192.0.2.8|host-1"),
		key(KeyTypeSysName, "switch-1"),
	}
	cases := []struct {
		name          string
		in            Input
		wantType      string
		wantUserBound bool
		wantErr       error
	}{
		{
			name:     "mac 优先",
			in:       Input{TenantID: "tenant-a", RegionID: "region-1", Keys: allKeys, DeviceAttested: true},
			wantType: KeyTypeMAC,
		},
		{
			name: "无 MAC 时使用证书指纹",
			in: Input{TenantID: "tenant-a", RegionID: "region-1", Keys: []ingest.DeviceKey{
				key(KeyTypeCertFingerprint, certPrint),
				key(KeyTypeAccount, "alice"),
				key(KeyTypeIPHostname, "192.0.2.8|host-1"),
			}, DeviceAttested: true},
			wantType: KeyTypeCertFingerprint,
		},
		{
			name: "设备证明后账号可用并标记 user_bound",
			in: Input{TenantID: "tenant-a", RegionID: "region-1", Keys: []ingest.DeviceKey{
				key(KeyTypeAccount, "alice"),
				key(KeyTypeIPHostname, "192.0.2.8|host-1"),
			}, DeviceAttested: true},
			wantType:      KeyTypeAccount,
			wantUserBound: true,
		},
		{
			name: "未设备证明的账号跳过",
			in: Input{TenantID: "tenant-a", RegionID: "region-1", Keys: []ingest.DeviceKey{
				key(KeyTypeAccount, "alice"),
				key(KeyTypeIPHostname, "192.0.2.8|host-1"),
			}},
			wantType: KeyTypeIPHostname,
		},
		{
			name: "回退 sysName",
			in: Input{TenantID: "tenant-a", RegionID: "region-1", Keys: []ingest.DeviceKey{
				key(KeyTypeSysName, "switch-1"),
			}},
			wantType: KeyTypeSysName,
		},
		{
			name: "本地管理位 MAC 不作为稳定键",
			in: Input{TenantID: "tenant-a", RegionID: "region-1", Keys: []ingest.DeviceKey{
				key(KeyTypeMAC, localMAC),
				key(KeyTypeCertFingerprint, certPrint),
			}},
			wantType: KeyTypeCertFingerprint,
		},
		{
			name: "随机化 MAC 类型被排除",
			in: Input{TenantID: "tenant-a", RegionID: "region-1", Keys: []ingest.DeviceKey{
				key("mac_randomized", localMAC),
				key(KeyTypeSysName, "switch-1"),
			}},
			wantType: KeyTypeSysName,
		},
		{
			name: "NAT 后地址不作为稳定键",
			in: Input{TenantID: "tenant-a", RegionID: "region-1", Keys: []ingest.DeviceKey{
				key(KeyTypeIPHostname, "192.0.2.9|host-1"),
				key(KeyTypeSysName, "switch-1"),
			}, NATObserved: true},
			wantType: KeyTypeSysName,
		},
		{
			name: "IPv6 隐私地址不作为稳定键",
			in: Input{TenantID: "tenant-a", RegionID: "region-1", Keys: []ingest.DeviceKey{
				key(KeyTypeIPHostname, privacyIPv6+"|host-1"),
				key(KeyTypeSysName, "switch-1"),
			}},
			wantType: KeyTypeSysName,
		},
		{
			name: "IPv6 EUI-64 地址可作稳定键",
			in: Input{TenantID: "tenant-a", RegionID: "region-1", Keys: []ingest.DeviceKey{
				key(KeyTypeIPHostname, stableIPv6+"|host-1"),
			}},
			wantType: KeyTypeIPHostname,
		},
		{
			name:    "无可用稳定键",
			in:      Input{TenantID: "tenant-a", RegionID: "region-1", Keys: []ingest.DeviceKey{key("hostname", "host-1")}},
			wantErr: ErrNoStableKey,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			result, err := deriver.Derive(testCase.in)
			if testCase.wantErr != nil {
				if !errors.Is(err, testCase.wantErr) {
					t.Fatalf("Derive() error = %v, want %v", err, testCase.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Derive() error = %v", err)
			}
			if result.KeyType != testCase.wantType {
				t.Fatalf("KeyType = %q, want %q", result.KeyType, testCase.wantType)
			}
			if result.UserBound != testCase.wantUserBound {
				t.Fatalf("UserBound = %v, want %v", result.UserBound, testCase.wantUserBound)
			}
			if len(result.DeviceID) != deviceIDLength {
				t.Fatalf("DeviceID length = %d, want %d", len(result.DeviceID), deviceIDLength)
			}
			if !validDeviceID(result.DeviceID) {
				t.Fatalf("DeviceID %q 不是合法 base32 小写串", result.DeviceID)
			}
			if len(result.KeyHash) != 32 {
				t.Fatalf("KeyHash length = %d, want 32", len(result.KeyHash))
			}
		})
	}
}

func TestDeriveRequiresTenantAndRegion(t *testing.T) {
	deriver := testDeriver(t)
	keys := []ingest.DeviceKey{key(KeyTypeMAC, stableMAC)}
	if _, err := deriver.Derive(Input{RegionID: "region-1", Keys: keys}); !errors.Is(err, ErrEmptyTenant) {
		t.Fatalf("缺租户应返回 ErrEmptyTenant，实际 %v", err)
	}
	if _, err := deriver.Derive(Input{TenantID: "tenant-a", Keys: keys}); !errors.Is(err, ErrEmptyRegion) {
		t.Fatalf("缺区域应返回 ErrEmptyRegion，实际 %v", err)
	}
}

func TestNewDeriverRejectsWeakPepperAndMissingSaltSource(t *testing.T) {
	if _, err := NewDeriver([]byte("short"), testSaltSourceStub{}); !errors.Is(err, ErrWeakPepper) {
		t.Fatalf("短 pepper 应返回 ErrWeakPepper，实际 %v", err)
	}
	if _, err := NewDeriver(bytes.Repeat([]byte{0x42}, 32), nil); !errors.Is(err, ErrMissingSaltSource) {
		t.Fatalf("缺失盐源应返回 ErrMissingSaltSource，实际 %v", err)
	}
}

type testSaltSourceStub struct{}

func (testSaltSourceStub) HMACSalt(context.Context, string, string) ([]byte, error) {
	return bytes.Repeat([]byte{0x33}, 32), nil
}

func TestIdentityPepperAndHMACSaltHaveIndependentDuties(t *testing.T) {
	pepperA := bytes.Repeat([]byte{0x11}, 32)
	pepperB := bytes.Repeat([]byte{0x22}, 32)
	hmacA := map[string][]byte{"tenant-a": bytes.Repeat([]byte{0x33}, 32)}
	hmacB := map[string][]byte{"tenant-a": bytes.Repeat([]byte{0x44}, 32)}
	input := Input{TenantID: "tenant-a", RegionID: "region-1", Keys: []ingest.DeviceKey{key(KeyTypeMAC, stableMAC)}}
	baseDeriver := newTestDeriver(t, pepperA, hmacA)
	otherHMACDeriver := newTestDeriver(t, pepperA, hmacB)
	otherPepperDeriver := newTestDeriver(t, pepperB, hmacA)
	base := mustDerive(t, baseDeriver, input)
	otherHMAC := mustDerive(t, otherHMACDeriver, input)
	otherPepper := mustDerive(t, otherPepperDeriver, input)
	if base.DeviceID != otherHMAC.DeviceID || bytes.Equal(base.KeyHash, otherHMAC.KeyHash) {
		t.Fatal("租户主密钥变化不得影响 device_id，且必须改变字段索引")
	}
	if base.DeviceID == otherPepper.DeviceID || !bytes.Equal(base.KeyHash, otherPepper.KeyHash) {
		t.Fatal("identity pepper 变化必须影响 device_id，且不得影响字段 HMAC")
	}
}

func TestHMACSaltDerivedFromKMSKDFAndCached(t *testing.T) {
	pepper := bytes.Repeat([]byte{0x42}, 32)
	masters := map[string][]byte{"tenant-a": bytes.Repeat([]byte{0x71}, 32)}
	source := &countingSaltSource{inner: newTestDeriver(t, pepper, masters).salts}
	deriver, err := NewDeriver(pepper, source)
	if err != nil {
		t.Fatalf("NewDeriver: %v", err)
	}
	if err := deriver.Prepare(t.Context(), "tenant-a", "region-1"); err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if source.calls != 1 {
		t.Fatalf("Prepare should derive salt once, calls=%d", source.calls)
	}
	if _, err := deriver.Index("tenant-a", "region-1", "mac", stableMAC); err != nil {
		t.Fatalf("Index: %v", err)
	}
	if _, err := deriver.Derive(Input{TenantID: "tenant-a", RegionID: "region-1",
		Keys: []ingest.DeviceKey{key(KeyTypeMAC, stableMAC)}}); err != nil {
		t.Fatalf("Derive: %v", err)
	}
	if source.calls != 1 {
		t.Fatalf("salt should be cached per tenant/region in memory, calls=%d", source.calls)
	}
	if _, err := deriver.Index("tenant-a", "region-2", "mac", stableMAC); err != nil {
		t.Fatalf("Index other region: %v", err)
	}
	if source.calls != 2 {
		t.Fatalf("different region should derive a new salt, calls=%d", source.calls)
	}
}

func TestHMACSaltSourceFailureFailsClosed(t *testing.T) {
	deriver, err := NewDeriver(bytes.Repeat([]byte{0x42}, 32), failingSaltSource{})
	if err != nil {
		t.Fatalf("NewDeriver: %v", err)
	}
	if _, err := deriver.Index("tenant-a", "region-1", "mac", stableMAC); !errors.Is(err, l3.ErrUnknownKey) {
		t.Fatalf("salt failure error = %v", err)
	}
	if err := deriver.Prepare(t.Context(), "tenant-a", "region-1"); !errors.Is(err, l3.ErrUnknownKey) {
		t.Fatalf("Prepare salt failure error = %v", err)
	}
}

type countingSaltSource struct {
	inner HMACSaltSource
	calls int
}

func (s *countingSaltSource) HMACSalt(ctx context.Context, tenantID, regionID string) ([]byte, error) {
	s.calls++
	return s.inner.HMACSalt(ctx, tenantID, regionID)
}

type failingSaltSource struct{}

func (failingSaltSource) HMACSalt(context.Context, string, string) ([]byte, error) {
	return nil, l3.ErrUnknownKey
}

func TestDeriveStableAcrossOrder(t *testing.T) {
	deriver := testDeriver(t)
	keys := []ingest.DeviceKey{
		key(KeyTypeMAC, stableMAC),
		key(KeyTypeCertFingerprint, certPrint),
		key(KeyTypeSysName, "switch-1"),
	}
	base := mustDerive(t, deriver, Input{TenantID: "tenant-a", RegionID: "region-1", Keys: keys})
	reversed := []ingest.DeviceKey{keys[2], keys[1], keys[0]}
	shuffled := mustDerive(t, deriver, Input{TenantID: "tenant-a", RegionID: "region-1", Keys: reversed})

	if base.DeviceID != shuffled.DeviceID {
		t.Fatalf("相同输入顺序不同导致 DeviceID 漂移：%s vs %s", base.DeviceID, shuffled.DeviceID)
	}
	if !bytes.Equal(base.KeyHash, shuffled.KeyHash) {
		t.Fatal("相同输入顺序不同导致 KeyHash 漂移")
	}
}

func TestDeriveTenantAndRegionIsolation(t *testing.T) {
	deriver := testDeriver(t)
	keys := []ingest.DeviceKey{key(KeyTypeMAC, stableMAC)}
	base := mustDerive(t, deriver, Input{TenantID: "tenant-a", RegionID: "region-1", Keys: keys})
	otherTenant := mustDerive(t, deriver, Input{TenantID: "tenant-b", RegionID: "region-1", Keys: keys})
	otherRegion := mustDerive(t, deriver, Input{TenantID: "tenant-a", RegionID: "region-2", Keys: keys})

	if base.DeviceID == otherTenant.DeviceID || bytes.Equal(base.KeyHash, otherTenant.KeyHash) {
		t.Fatal("相同 MAC 在不同租户产生相同标识，违反租户隔离")
	}
	if base.DeviceID == otherRegion.DeviceID || bytes.Equal(base.KeyHash, otherRegion.KeyHash) {
		t.Fatal("相同 MAC 在不同区域产生相同标识，违反区域隔离")
	}
}

func TestDeviceIDsUniquePerMAC(t *testing.T) {
	deriver := testDeriver(t)
	random := rand.New(rand.NewSource(20261219))
	seenMACs := make(map[string]struct{}, 512)
	seenIDs := make(map[string]string, 512)
	for index := 0; index < 512; index++ {
		mac := fmt.Sprintf("00:00:5e:00:53:%02x", random.Intn(256))
		if _, exists := seenMACs[mac]; exists {
			continue
		}
		seenMACs[mac] = struct{}{}
		result := mustDerive(t, deriver, Input{
			TenantID: "tenant-a",
			RegionID: "region-1",
			Keys:     []ingest.DeviceKey{key(KeyTypeMAC, mac)},
		})
		if previous, exists := seenIDs[result.DeviceID]; exists && previous != mac {
			t.Fatalf("不同 MAC %s 与 %s 产生相同 device_id", previous, mac)
		}
		seenIDs[result.DeviceID] = mac
	}
}

func TestPropertyRandomizedMACNeverStable(t *testing.T) {
	deriver := testDeriver(t)
	property := func(raw [6]byte) bool {
		raw = [6]byte{0x00, 0x00, 0x5e, 0x00, 0x53, raw[5]}
		raw[0] |= 0x02
		mac := formatMAC(raw)
		_, err := deriver.Derive(Input{
			TenantID: "tenant-a",
			RegionID: "region-1",
			Keys:     []ingest.DeviceKey{key(KeyTypeMAC, mac)},
		})
		if !errors.Is(err, ErrNoStableKey) {
			return false
		}
		result, err := deriver.Derive(Input{
			TenantID: "tenant-a",
			RegionID: "region-1",
			Keys: []ingest.DeviceKey{
				key(KeyTypeMAC, mac),
				key(KeyTypeSysName, "switch-1"),
			},
		})
		return err == nil && result.KeyType == KeyTypeSysName
	}
	if err := quick.Check(property, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatalf("随机化 MAC 属性失败：%v", err)
	}
}

func TestPropertyDeterministicUnderPermutation(t *testing.T) {
	deriver := testDeriver(t)
	property := func(first, second uint32) bool {
		mac := fmt.Sprintf("00:00:5e:00:53:%02x", first&0xff)
		keys := []ingest.DeviceKey{
			key(KeyTypeMAC, mac),
			key(KeyTypeCertFingerprint, fmt.Sprintf("%040x", uint64(first)<<16|uint64(second))),
			key(KeyTypeSysName, fmt.Sprintf("host-%d", second)),
		}
		left := mustDerive(t, deriver, Input{TenantID: "tenant-a", RegionID: "region-1", Keys: keys})
		reversed := []ingest.DeviceKey{keys[2], keys[1], keys[0]}
		right := mustDerive(t, deriver, Input{TenantID: "tenant-a", RegionID: "region-1", Keys: reversed})
		return left.DeviceID == right.DeviceID && bytes.Equal(left.KeyHash, right.KeyHash)
	}
	if err := quick.Check(property, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatalf("确定性属性失败：%v", err)
	}
}

func TestPropertyCandidateConflictDeterministic(t *testing.T) {
	deriver := testDeriver(t)
	property := func(first, second uint64) bool {
		macA := uniqueMAC(first)
		macB := uniqueMAC(second)
		result := mustDerive(t, deriver, Input{
			TenantID: "tenant-a",
			RegionID: "region-1",
			Keys:     []ingest.DeviceKey{key(KeyTypeMAC, macA), key(KeyTypeMAC, macB)},
		})
		expectedMAC := macA
		if macB < macA {
			expectedMAC = macB
		}
		single := mustDerive(t, deriver, Input{
			TenantID: "tenant-a",
			RegionID: "region-1",
			Keys:     []ingest.DeviceKey{key(KeyTypeMAC, expectedMAC)},
		})
		conflict := macA != macB
		return result.KeyType == KeyTypeMAC &&
			result.Conflict == conflict &&
			result.DeviceID == single.DeviceID
	}
	if err := quick.Check(property, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatalf("候选键冲突属性失败：%v", err)
	}
}

func TestIndexProperties(t *testing.T) {
	deriver := testDeriver(t)
	base, err := deriver.Index("tenant-a", "region-1", "mac", stableMAC)
	if err != nil {
		t.Fatalf("Index: %v", err)
	}
	if len(base) != 32 {
		t.Fatalf("索引长度 = %d, want 32", len(base))
	}
	formatted, err := deriver.Index("tenant-a", "region-1", "mac", "00-00-5E-00-53-01")
	if err != nil {
		t.Fatalf("Index: %v", err)
	}
	if !bytes.Equal(base, formatted) {
		t.Fatal("MAC 格式差异不应改变 HMAC 索引")
	}
	otherTenant, _ := deriver.Index("tenant-b", "region-1", "mac", stableMAC)
	otherRegion, _ := deriver.Index("tenant-a", "region-2", "mac", stableMAC)
	if bytes.Equal(base, otherTenant) || bytes.Equal(base, otherRegion) {
		t.Fatal("跨租户或跨区域索引相同，违反不可关联要求")
	}
	otherField, _ := deriver.Index("tenant-a", "region-1", "hostname", stableMAC)
	if bytes.Equal(base, otherField) {
		t.Fatal("不同字段的索引不应相同")
	}
	if _, err := deriver.Index("tenant-a", "region-1", "mac", "not-a-mac"); !errors.Is(err, ErrInvalidIndexValue) {
		t.Fatalf("非法 MAC 应返回 ErrInvalidIndexValue，实际 %v", err)
	}
	if _, err := deriver.Index("tenant-a", "region-1", "", stableMAC); !errors.Is(err, ErrEmptyIndexField) {
		t.Fatalf("空字段应返回 ErrEmptyIndexField，实际 %v", err)
	}
}

func TestDeriveKeyHashMatchesIndex(t *testing.T) {
	deriver := testDeriver(t)
	result := mustDerive(t, deriver, Input{
		TenantID: "tenant-a",
		RegionID: "region-1",
		Keys:     []ingest.DeviceKey{key(KeyTypeMAC, stableMAC)},
	})
	index, err := deriver.Index("tenant-a", "region-1", KeyTypeMAC, stableMAC)
	if err != nil {
		t.Fatalf("Index: %v", err)
	}
	if !bytes.Equal(result.KeyHash, index) {
		t.Fatal("Derive 的 KeyHash 应与 MAC 字段索引一致，便于 device_id_hash 关联")
	}
}

func TestStableMacLocallyAdministered(t *testing.T) {
	if _, ok := canonicalMAC(localMAC); !ok {
		t.Fatal("本地位 MAC 应能规范化")
	}
	if !locallyAdministered(localMAC) {
		t.Fatal("02 开头的 MAC 应判定为本地管理位")
	}
	if locallyAdministered(stableMAC) {
		t.Fatal("00 开头的 MAC 不应判定为本地管理位")
	}
}

func TestHMACSaltRotationDualIndexAndPrepareFailClosed(t *testing.T) {
	oldMaster := bytes.Repeat([]byte{0x91}, 32)
	newMaster := bytes.Repeat([]byte{0x92}, 32)
	kms, err := l3.NewLocalFakeKMSWithHMACKeys(nil, map[string][]byte{"tenant-a": oldMaster})
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	if _, err := kms.RotateHMACKey("tenant-a", newMaster); err != nil {
		t.Fatalf("rotate hmac key: %v", err)
	}
	source, err := l3.NewRotatingKMSHMACSaltSource(kms, map[string]l3.TenantSaltConfig{
		"tenant-a": {ActiveKeyID: "tenant-a", PreviousVersion: "1"},
	})
	if err != nil {
		t.Fatalf("new rotating source: %v", err)
	}
	deriver, err := NewDeriver(bytes.Repeat([]byte{0x42}, 32), source)
	if err != nil {
		t.Fatalf("NewDeriver: %v", err)
	}
	if !deriver.RotationActive() {
		t.Fatal("deriver must report active rotation window")
	}
	if err := deriver.Prepare(t.Context(), "tenant-a", "region-1"); err != nil {
		t.Fatalf("Prepare rotation window: %v", err)
	}
	result := mustDerive(t, deriver, Input{
		TenantID: "tenant-a", RegionID: "region-1",
		Keys: []ingest.DeviceKey{key(KeyTypeMAC, stableMAC)},
	})
	if len(result.KeyHash) != 32 || len(result.PreviousKeyHash) != 32 ||
		bytes.Equal(result.KeyHash, result.PreviousKeyHash) {
		t.Fatalf("rotating Derive must expose distinct active/previous hashes: active=%d previous=%d",
			len(result.KeyHash), len(result.PreviousKeyHash))
	}
	pair, err := deriver.IndexPairContext(t.Context(), "tenant-a", "region-1", KeyTypeMAC, stableMAC)
	if err != nil {
		t.Fatalf("IndexPairContext: %v", err)
	}
	if !bytes.Equal(pair.Active, result.KeyHash) || !bytes.Equal(pair.Previous, result.PreviousKeyHash) {
		t.Fatal("IndexPairContext must match Derive key hashes")
	}
	active, err := deriver.Index("tenant-a", "region-1", KeyTypeMAC, stableMAC)
	if err != nil || !bytes.Equal(active, pair.Active) {
		t.Fatalf("Index must return active generation: err=%v", err)
	}
	oldKMS, err := l3.NewLocalFakeKMSWithHMACKeys(nil, map[string][]byte{"tenant-a": oldMaster})
	if err != nil {
		t.Fatalf("new old fake KMS: %v", err)
	}
	oldSource, err := l3.NewKMSHMACSaltSource(oldKMS, map[string]string{"tenant-a": "tenant-a"})
	if err != nil {
		t.Fatalf("new old salt source: %v", err)
	}
	oldDeriver, err := NewDeriver(bytes.Repeat([]byte{0x42}, 32), oldSource)
	if err != nil {
		t.Fatalf("NewDeriver old: %v", err)
	}
	oldResult := mustDerive(t, oldDeriver, Input{
		TenantID: "tenant-a", RegionID: "region-1",
		Keys: []ingest.DeviceKey{key(KeyTypeMAC, stableMAC)},
	})
	if !bytes.Equal(oldResult.KeyHash, pair.Previous) {
		t.Fatal("previous salt index must equal pre-rotation active index")
	}
	if oldDeriver.RotationActive() {
		t.Fatal("non-rotating deriver must not report rotation window")
	}
	if oldResult.PreviousKeyHash != nil {
		t.Fatal("non-rotating Derive must not expose previous hash")
	}

	sameSaltSource, err := l3.NewRotatingKMSHMACSaltSource(kms, map[string]l3.TenantSaltConfig{
		"tenant-a": {ActiveKeyID: "tenant-a", PreviousVersion: "2"},
	})
	if err != nil {
		t.Fatalf("new same-salt source: %v", err)
	}
	sameDeriver, err := NewDeriver(bytes.Repeat([]byte{0x42}, 32), sameSaltSource)
	if err != nil {
		t.Fatalf("NewDeriver same: %v", err)
	}
	if err := sameDeriver.Prepare(t.Context(), "tenant-a", "region-1"); !errors.Is(err, ErrSameHMACSalt) {
		t.Fatalf("same active/previous salt error = %v, want ErrSameHMACSalt", err)
	}
	badVersionSource, err := l3.NewRotatingKMSHMACSaltSource(kms, map[string]l3.TenantSaltConfig{
		"tenant-a": {ActiveKeyID: "tenant-a", PreviousVersion: "9"},
	})
	if err != nil {
		t.Fatalf("new bad-version source: %v", err)
	}
	badDeriver, err := NewDeriver(bytes.Repeat([]byte{0x42}, 32), badVersionSource)
	if err != nil {
		t.Fatalf("NewDeriver bad version: %v", err)
	}
	if err := badDeriver.Prepare(t.Context(), "tenant-a", "region-1"); err == nil {
		t.Fatal("missing previous salt version must fail closed at Prepare")
	}
}

func validDeviceID(value string) bool {
	if value != strings.ToLower(value) {
		return false
	}
	for _, char := range value {
		if (char < 'a' || char > 'z') && (char < '2' || char > '7') {
			return false
		}
	}
	return true
}

func formatMAC(raw [6]byte) string {
	return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x",
		raw[0], raw[1], raw[2], raw[3], raw[4], raw[5])
}

func uniqueMAC(value uint64) string {
	return fmt.Sprintf("00:00:5e:00:53:%02x", value&0xff)
}
