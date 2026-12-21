package enforcement_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tcgp/data-plane/internal/enforcement"
)

const vrpFixtureDir = "testdata/vrp/s5720-v200r011c10spc600"

func readVRPFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(vrpFixtureDir, name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return string(data)
}

func TestParseVRPVersion(t *testing.T) {
	version, err := enforcement.ParseVRPVersion(readVRPFixture(t, "version.txt"))
	if err != nil {
		t.Fatalf("parse version: %v", err)
	}
	if version.VRP != "5.170" {
		t.Fatalf("vrp = %q, want 5.170", version.VRP)
	}
	if version.Model != "S5720S-28P-PWR-LI-AC" {
		t.Fatalf("model = %q", version.Model)
	}
	if version.Firmware != "V200R011C10SPC600" {
		t.Fatalf("firmware = %q", version.Firmware)
	}
}

func TestParseVRPInterfaceConfig(t *testing.T) {
	up, err := enforcement.ParseVRPInterfaceConfig(readVRPFixture(t, "interface-config-up.txt"))
	if err != nil {
		t.Fatalf("parse up config: %v", err)
	}
	if up.Name != "GigabitEthernet0/0/1" || up.Shutdown {
		t.Fatalf("up config = %+v", up)
	}

	shutdown, err := enforcement.ParseVRPInterfaceConfig(readVRPFixture(t, "interface-config-shutdown.txt"))
	if err != nil {
		t.Fatalf("parse shutdown config: %v", err)
	}
	if shutdown.Name != "GigabitEthernet0/0/1" || !shutdown.Shutdown {
		t.Fatalf("shutdown config = %+v", shutdown)
	}
}

func TestParseVRPInterfaceStatus(t *testing.T) {
	down, err := enforcement.ParseVRPInterfaceStatus(readVRPFixture(t, "interface-status-down.txt"))
	if err != nil {
		t.Fatalf("parse down status: %v", err)
	}
	if down.Name != "GigabitEthernet0/0/1" || down.State != "DOWN" {
		t.Fatalf("down status = %+v", down)
	}

	adminDown, err := enforcement.ParseVRPInterfaceStatus(readVRPFixture(t, "interface-status-admindown.txt"))
	if err != nil {
		t.Fatalf("parse admin down status: %v", err)
	}
	if adminDown.State != "Administratively DOWN" {
		t.Fatalf("admin down state = %q", adminDown.State)
	}
}
