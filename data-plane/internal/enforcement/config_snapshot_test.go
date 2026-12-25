package enforcement_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/tcgp/data-plane/internal/enforcement"
)

const (
	snapshotTenant = "11111111-1111-4111-8111-111111111111"
	snapshotRegion = "22222222-2222-4222-8222-222222222222"
)

var snapshotScope = enforcement.CommandScope{TenantID: snapshotTenant, RegionID: snapshotRegion}

type recordingSnapshotAudit struct {
	mu       sync.Mutex
	created  []enforcement.ConfigSnapshot
	restored []enforcement.ConfigSnapshotRestoreResult
}

func (r *recordingSnapshotAudit) RecordConfigSnapshotCreated(
	_ context.Context, _ enforcement.CommandScope, _ string, snapshot enforcement.ConfigSnapshot,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.created = append(r.created, snapshot)
	return nil
}

func (r *recordingSnapshotAudit) RecordConfigSnapshotRestored(
	_ context.Context,
	_ enforcement.CommandScope,
	_ string,
	_ enforcement.ConfigSnapshot,
	_ enforcement.ConfigSnapshot,
	result enforcement.ConfigSnapshotRestoreResult,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.restored = append(r.restored, result)
	return nil
}

type noopRollbackAdapter struct {
	*enforcement.Simulator
}

func (a *noopRollbackAdapter) Rollback(
	context.Context, enforcement.Action, []enforcement.ACLEntry,
) error {
	return nil
}

type failingReadbackAdapter struct{}

func (failingReadbackAdapter) Capability(string) enforcement.DeviceCapability {
	return enforcement.DeviceCapability{Readback: true}
}

func (failingReadbackAdapter) Apply(context.Context, enforcement.Action) (enforcement.ExecutionResult, error) {
	return enforcement.ExecutionResult{}, errors.New("not implemented")
}

func (failingReadbackAdapter) Readback(context.Context, string) ([]enforcement.ACLEntry, error) {
	return nil, enforcement.ErrConnectTimeout
}

func (failingReadbackAdapter) Rollback(context.Context, enforcement.Action, []enforcement.ACLEntry) error {
	return nil
}

type recordingSnapshotRecorder struct {
	mu      sync.Mutex
	calls   int
	device  string
	command string
	entries []enforcement.ACLEntry
}

func (r *recordingSnapshotRecorder) CapturePreCommand(
	_ context.Context,
	_ enforcement.CommandScope,
	deviceHash, commandID string,
	entries []enforcement.ACLEntry,
) (enforcement.ConfigSnapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	r.device = deviceHash
	r.command = commandID
	r.entries = append([]enforcement.ACLEntry{}, entries...)
	return enforcement.ConfigSnapshot{SnapshotID: "snap-0000000000000000", DeviceIDHash: deviceHash}, nil
}

func TestConfigSnapshotCaptureDiffAndRestore(t *testing.T) {
	ctx := context.Background()
	simulator := newSimulator()
	if _, err := simulator.Apply(ctx, baseAction()); err != nil {
		t.Fatalf("seed device state: %v", err)
	}
	audit := &recordingSnapshotAudit{}
	service := enforcement.NewConfigSnapshotService(simulator, enforcement.NewMemorySnapshotStore(), audit)

	first, err := service.Capture(ctx, snapshotScope, testDevice, "基线配置", "合规基线快照", "operator-a")
	if err != nil {
		t.Fatalf("capture: %v", err)
	}
	if first.Source != enforcement.SnapshotSourceManual || first.EntryCount != 1 ||
		len(first.Checksum) != 64 || first.CapturedBy != "operator-a" {
		t.Fatalf("unexpected snapshot: %+v", first)
	}
	if len(audit.created) != 1 || audit.created[0].SnapshotID != first.SnapshotID {
		t.Fatalf("snapshot create audit = %+v", audit.created)
	}

	quarantine := baseAction()
	quarantine.ActionType = enforcement.ActionQuarantine
	quarantine.Target = ""
	if _, err := simulator.Apply(ctx, quarantine); err != nil {
		t.Fatalf("apply second action: %v", err)
	}

	diff, err := service.Diff(ctx, snapshotScope, testDevice, first.SnapshotID, "current")
	if err != nil {
		t.Fatalf("diff: %v", err)
	}
	if diff.Identical || len(diff.Added) != 1 || diff.Added[0].Action != "VLAN" ||
		len(diff.Removed) != 0 || diff.Against != "current" {
		t.Fatalf("unexpected diff: %+v", diff)
	}

	second, err := service.Capture(ctx, snapshotScope, testDevice, "变更后", "", "operator-b")
	if err != nil {
		t.Fatalf("capture second: %v", err)
	}
	pairDiff, err := service.Diff(ctx, snapshotScope, testDevice, first.SnapshotID, second.SnapshotID)
	if err != nil {
		t.Fatalf("diff snapshots: %v", err)
	}
	if pairDiff.Identical || len(pairDiff.Added) != 1 || pairDiff.Against != second.SnapshotID {
		t.Fatalf("unexpected pair diff: %+v", pairDiff)
	}
	sameDiff, err := service.Diff(ctx, snapshotScope, testDevice, first.SnapshotID, first.SnapshotID)
	if err != nil || !sameDiff.Identical {
		t.Fatalf("same snapshot diff = %+v err=%v", sameDiff, err)
	}

	restore, err := service.Restore(ctx, snapshotScope, testDevice, first.SnapshotID,
		"恢复基线", "operator-c")
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if !restore.Verified || restore.SnapshotID != first.SnapshotID || restore.EntryCount != 1 ||
		restore.PreRestoreSnapshotID == "" || restore.RestoredBy != "operator-c" {
		t.Fatalf("unexpected restore result: %+v", restore)
	}
	state := simulator.State(testDevice)
	if len(state) != 1 || state[0] != (enforcement.ACLEntry{Action: "DENY", Value: "192.0.2.0/24"}) {
		t.Fatalf("device state after restore = %+v", state)
	}
	if len(audit.restored) != 1 || audit.restored[0].PreRestoreSnapshotID != restore.PreRestoreSnapshotID {
		t.Fatalf("restore audit = %+v", audit.restored)
	}

	list, err := service.List(ctx, snapshotScope, testDevice)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("snapshot list = %+v", list)
	}
	var preRestore *enforcement.ConfigSnapshot
	for index := range list {
		if list[index].Source == enforcement.SnapshotSourcePreRestore {
			preRestore = &list[index]
		}
	}
	if preRestore == nil || preRestore.EntryCount != 2 || preRestore.SnapshotID != restore.PreRestoreSnapshotID {
		t.Fatalf("missing pre-restore snapshot: %+v", list)
	}

	preEntries := []enforcement.ACLEntry{
		{Action: "DENY", Value: "203.0.113.0/24"},
		{Action: "DENY", Value: "192.0.2.0/24"},
	}
	commandSnapshot, err := service.CapturePreCommand(ctx, snapshotScope, testDevice, "cmd-pre-1", preEntries)
	if err != nil {
		t.Fatalf("capture pre-command: %v", err)
	}
	if commandSnapshot.Source != enforcement.SnapshotSourcePreCommand ||
		commandSnapshot.CommandID != "cmd-pre-1" || commandSnapshot.EntryCount != 2 {
		t.Fatalf("unexpected pre-command snapshot: %+v", commandSnapshot)
	}
	duplicate, err := service.CapturePreCommand(ctx, snapshotScope, testDevice, "cmd-pre-1", preEntries)
	if err != nil || duplicate.SnapshotID != commandSnapshot.SnapshotID {
		t.Fatalf("idempotent pre-command snapshot = %+v err=%v", duplicate, err)
	}

	if _, err := service.Capture(ctx, snapshotScope, "short", "", "", "operator-a"); !errors.Is(err, enforcement.ErrSnapshotInvalid) {
		t.Fatalf("invalid hash err = %v", err)
	}
	if _, err := service.Capture(ctx, snapshotScope, testDevice, strings.Repeat("x", 129), "", "operator-a"); !errors.Is(err, enforcement.ErrSnapshotInvalid) {
		t.Fatalf("long label err = %v", err)
	}
	if _, err := service.Capture(ctx, snapshotScope, testDevice, "", strings.Repeat("y", 513), "operator-a"); !errors.Is(err, enforcement.ErrSnapshotInvalid) {
		t.Fatalf("long reason err = %v", err)
	}
	if _, err := service.Diff(ctx, snapshotScope, testDevice, "snap-1111111111111111", "current"); !errors.Is(err, enforcement.ErrSnapshotNotFound) {
		t.Fatalf("missing snapshot err = %v", err)
	}
	if _, err := service.Restore(ctx, snapshotScope, testDevice, "bad-id", "", "operator-a"); !errors.Is(err, enforcement.ErrSnapshotInvalid) {
		t.Fatalf("bad snapshot id err = %v", err)
	}
	failing := enforcement.NewConfigSnapshotService(
		failingReadbackAdapter{}, enforcement.NewMemorySnapshotStore(), audit)
	if _, err := failing.Capture(ctx, snapshotScope, testDevice, "", "", "operator-a"); !errors.Is(err, enforcement.ErrSnapshotUpstream) {
		t.Fatalf("upstream err = %v", err)
	}
}

func TestConfigSnapshotRestoreVerificationFailure(t *testing.T) {
	ctx := context.Background()
	simulator := newSimulator()
	adapter := &noopRollbackAdapter{Simulator: simulator}
	audit := &recordingSnapshotAudit{}
	service := enforcement.NewConfigSnapshotService(adapter, enforcement.NewMemorySnapshotStore(), audit)
	baseline, err := service.Capture(ctx, snapshotScope, testDevice, "空配置", "", "operator-a")
	if err != nil {
		t.Fatalf("capture: %v", err)
	}
	if _, err := simulator.Apply(ctx, baseAction()); err != nil {
		t.Fatalf("apply: %v", err)
	}
	result, err := service.Restore(ctx, snapshotScope, testDevice, baseline.SnapshotID, "恢复失败演练", "operator-b")
	if !errors.Is(err, enforcement.ErrSnapshotRestoreFailed) {
		t.Fatalf("restore err = %v, want ErrSnapshotRestoreFailed", err)
	}
	if result.Verified {
		t.Fatalf("result must not be verified: %+v", result)
	}
	if len(audit.restored) != 1 || audit.restored[0].Verified {
		t.Fatalf("failure audit = %+v", audit.restored)
	}
}

func TestConfigSnapshotHandlerRoutesAndValidation(t *testing.T) {
	ctx := context.Background()
	simulator := newSimulator()
	if _, err := simulator.Apply(ctx, baseAction()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	service := enforcement.NewConfigSnapshotService(
		simulator, enforcement.NewMemorySnapshotStore(), &recordingSnapshotAudit{})

	create := enforcement.NewConfigSnapshotCreateHandler(service)
	list := enforcement.NewConfigSnapshotListHandler(service)
	diff := enforcement.NewConfigSnapshotDiffHandler(service)
	restore := enforcement.NewConfigSnapshotRestoreHandler(service)

	viewerCreate := httptest.NewRequest(http.MethodPost,
		"/api/v1/devices/"+testDevice+"/config-snapshots", strings.NewReader(`{}`))
	setSnapshotRequest(viewerCreate, "VIEWER", "viewer-1")
	viewerCreate.SetPathValue("deviceIdHash", testDevice)
	viewerResp := httptest.NewRecorder()
	create.ServeHTTP(viewerResp, viewerCreate)
	if viewerResp.Code != http.StatusForbidden {
		t.Fatalf("VIEWER create status = %d body=%s", viewerResp.Code, viewerResp.Body.String())
	}

	badHash := httptest.NewRequest(http.MethodPost,
		"/api/v1/devices/bad/config-snapshots", strings.NewReader(`{}`))
	setSnapshotRequest(badHash, "OPERATOR", "operator-1")
	badHash.SetPathValue("deviceIdHash", "bad")
	badHashResp := httptest.NewRecorder()
	create.ServeHTTP(badHashResp, badHash)
	if badHashResp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad hash status = %d", badHashResp.Code)
	}

	unknownField := httptest.NewRequest(http.MethodPost,
		"/api/v1/devices/"+testDevice+"/config-snapshots", strings.NewReader(`{"unknown":1}`))
	setSnapshotRequest(unknownField, "OPERATOR", "operator-1")
	unknownField.SetPathValue("deviceIdHash", testDevice)
	unknownResp := httptest.NewRecorder()
	create.ServeHTTP(unknownResp, unknownField)
	if unknownResp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown field status = %d", unknownResp.Code)
	}

	noActor := httptest.NewRequest(http.MethodPost,
		"/api/v1/devices/"+testDevice+"/config-snapshots", strings.NewReader(`{}`))
	setSnapshotRequest(noActor, "OPERATOR", "")
	noActor.SetPathValue("deviceIdHash", testDevice)
	noActorResp := httptest.NewRecorder()
	create.ServeHTTP(noActorResp, noActor)
	if noActorResp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing actor status = %d", noActorResp.Code)
	}

	createReq := httptest.NewRequest(http.MethodPost,
		"/api/v1/devices/"+testDevice+"/config-snapshots",
		strings.NewReader(`{"label":"基线","reason":"人工基线"}`))
	setSnapshotRequest(createReq, "OPERATOR", "operator-1")
	createReq.SetPathValue("deviceIdHash", testDevice)
	createResp := httptest.NewRecorder()
	create.ServeHTTP(createResp, createReq)
	if createResp.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", createResp.Code, createResp.Body.String())
	}
	body := createResp.Body.String()
	if !strings.Contains(body, `"source":"MANUAL"`) || !strings.Contains(body, `"entryCount":1`) {
		t.Fatalf("create body = %s", body)
	}
	var snapshotID string
	for _, token := range strings.FieldsFunc(body, func(r rune) bool {
		return r == '"' || r == ',' || r == ':' || r == '{' || r == '}'
	}) {
		if strings.HasPrefix(token, "snap-") {
			snapshotID = token
			break
		}
	}
	if snapshotID == "" {
		t.Fatalf("missing snapshot id in %s", body)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/devices/"+testDevice+"/config-snapshots", nil)
	setSnapshotRequest(listReq, "VIEWER", "viewer-1")
	listReq.SetPathValue("deviceIdHash", testDevice)
	listResp := httptest.NewRecorder()
	list.ServeHTTP(listResp, listReq)
	if listResp.Code != http.StatusOK || !strings.Contains(listResp.Body.String(), snapshotID) {
		t.Fatalf("list status=%d body=%s", listResp.Code, listResp.Body.String())
	}

	diffReq := httptest.NewRequest(http.MethodGet,
		"/api/v1/devices/"+testDevice+"/config-snapshots/"+snapshotID+"/diff", nil)
	setSnapshotRequest(diffReq, "VIEWER", "viewer-1")
	diffReq.SetPathValue("deviceIdHash", testDevice)
	diffReq.SetPathValue("snapshotId", snapshotID)
	diffResp := httptest.NewRecorder()
	diff.ServeHTTP(diffResp, diffReq)
	if diffResp.Code != http.StatusOK || !strings.Contains(diffResp.Body.String(), `"identical":true`) {
		t.Fatalf("diff status=%d body=%s", diffResp.Code, diffResp.Body.String())
	}
	badAgainst := httptest.NewRequest(http.MethodGet,
		"/api/v1/devices/"+testDevice+"/config-snapshots/"+snapshotID+"/diff?against=bad", nil)
	setSnapshotRequest(badAgainst, "VIEWER", "viewer-1")
	badAgainst.SetPathValue("deviceIdHash", testDevice)
	badAgainst.SetPathValue("snapshotId", snapshotID)
	badAgainstResp := httptest.NewRecorder()
	diff.ServeHTTP(badAgainstResp, badAgainst)
	if badAgainstResp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad against status = %d", badAgainstResp.Code)
	}
	missingDiff := httptest.NewRequest(http.MethodGet,
		"/api/v1/devices/"+testDevice+"/config-snapshots/snap-1111111111111111/diff", nil)
	setSnapshotRequest(missingDiff, "VIEWER", "viewer-1")
	missingDiff.SetPathValue("deviceIdHash", testDevice)
	missingDiff.SetPathValue("snapshotId", "snap-1111111111111111")
	missingDiffResp := httptest.NewRecorder()
	diff.ServeHTTP(missingDiffResp, missingDiff)
	if missingDiffResp.Code != http.StatusNotFound {
		t.Fatalf("missing diff status = %d", missingDiffResp.Code)
	}

	restoreReq := httptest.NewRequest(http.MethodPost,
		"/api/v1/devices/"+testDevice+"/config-snapshots/"+snapshotID+"/restore",
		strings.NewReader(`{"reason":"恢复基线"}`))
	setSnapshotRequest(restoreReq, "OPERATOR", "operator-2")
	restoreReq.SetPathValue("deviceIdHash", testDevice)
	restoreReq.SetPathValue("snapshotId", snapshotID)
	restoreResp := httptest.NewRecorder()
	restore.ServeHTTP(restoreResp, restoreReq)
	if restoreResp.Code != http.StatusOK || !strings.Contains(restoreResp.Body.String(), `"verified":true`) {
		t.Fatalf("restore status=%d body=%s", restoreResp.Code, restoreResp.Body.String())
	}

	viewerRestore := httptest.NewRequest(http.MethodPost,
		"/api/v1/devices/"+testDevice+"/config-snapshots/"+snapshotID+"/restore",
		strings.NewReader(`{}`))
	setSnapshotRequest(viewerRestore, "VIEWER", "viewer-1")
	viewerRestore.SetPathValue("deviceIdHash", testDevice)
	viewerRestore.SetPathValue("snapshotId", snapshotID)
	viewerRestoreResp := httptest.NewRecorder()
	restore.ServeHTTP(viewerRestoreResp, viewerRestore)
	if viewerRestoreResp.Code != http.StatusForbidden {
		t.Fatalf("viewer restore status = %d", viewerRestoreResp.Code)
	}

	conflictService := enforcement.NewConfigSnapshotService(
		&noopRollbackAdapter{Simulator: simulator},
		enforcement.NewMemorySnapshotStore(), &recordingSnapshotAudit{})
	conflictCreate := enforcement.NewConfigSnapshotCreateHandler(conflictService)
	conflictCapture := httptest.NewRequest(http.MethodPost,
		"/api/v1/devices/"+testDevice+"/config-snapshots", strings.NewReader(`{}`))
	setSnapshotRequest(conflictCapture, "OPERATOR", "operator-1")
	conflictCapture.SetPathValue("deviceIdHash", testDevice)
	conflictCaptureResp := httptest.NewRecorder()
	conflictCreate.ServeHTTP(conflictCaptureResp, conflictCapture)
	if conflictCaptureResp.Code != http.StatusCreated {
		t.Fatalf("conflict snapshot capture status = %d", conflictCaptureResp.Code)
	}
	emptySnapshotID := ""
	for _, token := range strings.FieldsFunc(conflictCaptureResp.Body.String(), func(r rune) bool {
		return r == '"' || r == ',' || r == ':' || r == '{' || r == '}'
	}) {
		if strings.HasPrefix(token, "snap-") {
			emptySnapshotID = token
			break
		}
	}
	// 先制造漂移，再触发回读不一致的恢复。
	extra := baseAction()
	extra.Target = "198.51.100.7"
	if _, err := simulator.Apply(ctx, extra); err != nil {
		t.Fatalf("apply drift: %v", err)
	}
	conflictRestore := enforcement.NewConfigSnapshotRestoreHandler(conflictService)
	conflictReq := httptest.NewRequest(http.MethodPost,
		"/api/v1/devices/"+testDevice+"/config-snapshots/"+emptySnapshotID+"/restore",
		strings.NewReader(`{}`))
	setSnapshotRequest(conflictReq, "OPERATOR", "operator-1")
	conflictReq.SetPathValue("deviceIdHash", testDevice)
	conflictReq.SetPathValue("snapshotId", emptySnapshotID)
	conflictResp := httptest.NewRecorder()
	conflictRestore.ServeHTTP(conflictResp, conflictReq)
	if conflictResp.Code != http.StatusConflict {
		t.Fatalf("restore conflict status = %d body=%s", conflictResp.Code, conflictResp.Body.String())
	}
}

func TestOrchestratorCapturesPreCommandSnapshot(t *testing.T) {
	simulator := newSimulator()
	if _, err := simulator.Apply(context.Background(), baseAction()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	recorder := &recordingSnapshotRecorder{}
	fixture := newOrchestratorFixture(t, simulator,
		enforcement.WithConfigSnapshotRecorder(recorder))
	action := baseAction()
	action.Target = "198.51.100.7"
	command, err := fixture.orchestrator.Submit(action)
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	processed, err := fixture.orchestrator.Process(context.Background(), command.Action.CommandID)
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if processed.State != enforcement.StateSucceeded {
		t.Fatalf("command state = %s", processed.State)
	}
	if recorder.calls != 1 || recorder.device != testDevice ||
		recorder.command != command.Action.CommandID {
		t.Fatalf("pre-command snapshot recorder = %+v", recorder)
	}
	if len(recorder.entries) != 1 || recorder.entries[0] != (enforcement.ACLEntry{Action: "DENY", Value: "192.0.2.0/24"}) {
		t.Fatalf("pre-command snapshot entries = %+v", recorder.entries)
	}
}

func setSnapshotRequest(req *http.Request, roles, actor string) {
	req.Header.Set("X-Tenant-Id", snapshotTenant)
	req.Header.Set("X-Region-Id", snapshotRegion)
	req.Header.Set("X-Roles", roles)
	if actor != "" {
		req.Header.Set("X-User-Id", actor)
	}
}
