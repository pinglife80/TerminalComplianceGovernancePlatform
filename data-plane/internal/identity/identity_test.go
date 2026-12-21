package identity

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"testing/quick"

	"github.com/tcgp/data-plane/internal/ingest"
)

const (
	stableMAC   = "00:00:5E:00:53:01"
	certPrint   = "aabbccddeeff00112233445566778899aabbccdd"
	stableIPv6  = "2001:db8::200:5eff:fe00:5301"
	privacyIPv6 = "2001:db8::abcd"
)

var localMAC = "02" + stableMAC[2:]

func testDeriver(t *testing.T) *Deriver {
	t.Helper()
	deriver, err := NewDeriver(bytes.Repeat([]byte{0x42}, 32), bytes.Repeat([]byte{0x24}, 32))
	if err != nil {
		t.Fatalf("NewDeriver: %v", err)
	}
	return deriver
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

func TestNewDeriverRejectsWeakIndependentKeys(t *testing.T) {
	strongKey := bytes.Repeat([]byte{0x42}, 32)
	if _, err := NewDeriver([]byte("short"), strongKey); !errors.Is(err, ErrWeakPepper) {
		t.Fatalf("短 pepper 应返回 ErrWeakPepper，实际 %v", err)
	}
	if _, err := NewDeriver(strongKey, []byte("short")); !errors.Is(err, ErrWeakHMACKey) {
		t.Fatalf("短 HMAC 密钥应返回 ErrWeakHMACKey，实际 %v", err)
	}
}

func TestIdentityPepperAndHMACKeyHaveIndependentDuties(t *testing.T) {
	pepperA := bytes.Repeat([]byte{0x11}, 32)
	pepperB := bytes.Repeat([]byte{0x22}, 32)
	hmacA := bytes.Repeat([]byte{0x33}, 32)
	hmacB := bytes.Repeat([]byte{0x44}, 32)
	input := Input{TenantID: "tenant-a", RegionID: "region-1", Keys: []ingest.DeviceKey{key(KeyTypeMAC, stableMAC)}}
	baseDeriver, err := NewDeriver(pepperA, hmacA)
	if err != nil {
		t.Fatalf("base deriver: %v", err)
	}
	otherHMACDeriver, _ := NewDeriver(pepperA, hmacB)
	otherPepperDeriver, _ := NewDeriver(pepperB, hmacA)
	base := mustDerive(t, baseDeriver, input)
	otherHMAC := mustDerive(t, otherHMACDeriver, input)
	otherPepper := mustDerive(t, otherPepperDeriver, input)
	if base.DeviceID != otherHMAC.DeviceID || bytes.Equal(base.KeyHash, otherHMAC.KeyHash) {
		t.Fatal("HMAC 密钥变化不得影响 device_id，且必须改变字段索引")
	}
	if base.DeviceID == otherPepper.DeviceID || !bytes.Equal(base.KeyHash, otherPepper.KeyHash) {
		t.Fatal("identity pepper 变化必须影响 device_id，且不得影响字段 HMAC")
	}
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
