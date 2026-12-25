package query

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeDeviceMerger struct {
	result      DeviceMergeResult
	items       []DeviceMergeResult
	err         error
	lastRequest DeviceMergeRequest
	lastScope   Scope
}

func (f *fakeDeviceMerger) MergeDevice(
	_ context.Context, scope Scope, req DeviceMergeRequest,
) (DeviceMergeResult, error) {
	f.lastScope = scope
	f.lastRequest = req
	return f.result, f.err
}

func (f *fakeDeviceMerger) SplitDevice(
	_ context.Context, scope Scope, req DeviceMergeRequest,
) (DeviceMergeResult, error) {
	f.lastScope = scope
	f.lastRequest = req
	return f.result, f.err
}

func (f *fakeDeviceMerger) ListDeviceMerges(
	_ context.Context, scope Scope, _ string,
) ([]DeviceMergeResult, error) {
	f.lastScope = scope
	return f.items, f.err
}

func TestDeviceMergeHandlerValidatesAndDelegates(t *testing.T) {
	tenant := "11111111-1111-4111-8111-111111111111"
	region := "22222222-2222-4222-8222-222222222222"
	target := strings.Repeat("a", 64)
	source := strings.Repeat("b", 64)
	merger := &fakeDeviceMerger{result: DeviceMergeResult{
		MergeID: "merge-1", TargetDeviceIDHash: target, SourceDeviceIDHash: source,
		Status: "MERGED", MovedHistoryCount: 1, MovedResultCount: 2, CreatedBy: "operator-1",
		CreatedAt: time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC),
	}}
	handler := NewDeviceMergeHandler(merger)

	request := httptest.NewRequest("POST", "/api/v1/devices/"+target+"/merge",
		strings.NewReader(`{"sourceDeviceIdHash":"`+source+`","reason":"重复资产合并"}`))
	request.Header.Set("X-Tenant-Id", tenant)
	request.Header.Set("X-Region-Id", region)
	request.Header.Set("X-User-Id", "operator-1")
	request.SetPathValue("deviceIdHash", target)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("merge status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if merger.lastScope.TenantID != tenant || merger.lastScope.RegionID != region ||
		merger.lastRequest.SourceDeviceIDHash != source ||
		merger.lastRequest.Actor != "operator-1" ||
		merger.lastRequest.Reason != "重复资产合并" {
		t.Fatalf("unexpected merge request: scope=%+v req=%+v", merger.lastScope, merger.lastRequest)
	}
	var body DeviceMergeResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode merge response: %v", err)
	}
	if body.MergeID != "merge-1" || body.MovedResultCount != 2 || body.Status != "MERGED" {
		t.Fatalf("unexpected response: %+v", body)
	}

	cases := []struct {
		name   string
		target string
		body   string
		status int
	}{
		{"bad target hash", "xyz", `{"sourceDeviceIdHash":"` + source + `"}`, http.StatusUnprocessableEntity},
		{"missing source", target, `{}`, http.StatusUnprocessableEntity},
		{"same device", target, `{"sourceDeviceIdHash":"` + target + `"}`, http.StatusUnprocessableEntity},
		{"unknown field", target, `{"sourceDeviceIdHash":"` + source + `","extra":1}`, http.StatusUnprocessableEntity},
		{"bad json", target, `{`, http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		req := httptest.NewRequest("POST", "/api/v1/devices/"+tc.target+"/merge", strings.NewReader(tc.body))
		req.Header.Set("X-Tenant-Id", tenant)
		req.Header.Set("X-Region-Id", region)
		req.SetPathValue("deviceIdHash", tc.target)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Fatalf("%s: status=%d want %d body=%s", tc.name, rec.Code, tc.status, rec.Body.String())
		}
	}

	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{ErrNotFound, http.StatusNotFound, "RES_404"},
		{ErrMergeConflict, http.StatusConflict, "CONFLICT_409"},
		{ErrMergeInvalid, http.StatusUnprocessableEntity, "VAL_422"},
		{context.DeadlineExceeded, http.StatusGatewayTimeout, "TIMEOUT_504"},
		{errors.New("boom"), http.StatusServiceUnavailable, "DEP_503"},
	} {
		merger.err = tc.err
		req := httptest.NewRequest("POST", "/api/v1/devices/"+target+"/merge",
			strings.NewReader(`{"sourceDeviceIdHash":"`+source+`"}`))
		req.Header.Set("X-Tenant-Id", tenant)
		req.Header.Set("X-Region-Id", region)
		req.SetPathValue("deviceIdHash", target)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.code) {
			t.Fatalf("error %v: status=%d code=%s", tc.err, rec.Code, rec.Body.String())
		}
	}
}

func TestDeviceSplitAndHistoryHandler(t *testing.T) {
	tenant := "11111111-1111-4111-8111-111111111111"
	region := "22222222-2222-4222-8222-222222222222"
	target := strings.Repeat("a", 64)
	source := strings.Repeat("b", 64)
	merger := &fakeDeviceMerger{result: DeviceMergeResult{
		MergeID: "merge-1", TargetDeviceIDHash: target, SourceDeviceIDHash: source, Status: "SPLIT",
	}, items: []DeviceMergeResult{{MergeID: "merge-1", Status: "MERGED"}}}
	splitHandler := NewDeviceSplitHandler(merger)

	req := httptest.NewRequest("POST", "/api/v1/devices/"+target+"/split",
		strings.NewReader(`{"sourceDeviceIdHash":"`+source+`","reason":"误合并"}`))
	req.Header.Set("X-Tenant-Id", tenant)
	req.Header.Set("X-Region-Id", region)
	req.Header.Set("X-User-Id", "admin-1")
	req.SetPathValue("deviceIdHash", target)
	rec := httptest.NewRecorder()
	splitHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"SPLIT"`) {
		t.Fatalf("split status=%d body=%s", rec.Code, rec.Body.String())
	}
	if merger.lastRequest.Actor != "admin-1" || merger.lastRequest.Reason != "误合并" {
		t.Fatalf("unexpected split request: %+v", merger.lastRequest)
	}

	// 拆分必须提供 sourceDeviceIdHash 或 mergeId。
	missing := httptest.NewRequest("POST", "/api/v1/devices/"+target+"/split", strings.NewReader(`{}`))
	missing.Header.Set("X-Tenant-Id", tenant)
	missing.Header.Set("X-Region-Id", region)
	missing.SetPathValue("deviceIdHash", target)
	rec = httptest.NewRecorder()
	splitHandler.ServeHTTP(rec, missing)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("split missing identity status=%d", rec.Code)
	}

	historyHandler := NewDeviceMergeHistoryHandler(merger)
	historyReq := httptest.NewRequest("GET", "/api/v1/devices/"+target+"/merges", nil)
	historyReq.Header.Set("X-Tenant-Id", tenant)
	historyReq.Header.Set("X-Region-Id", region)
	historyReq.SetPathValue("deviceIdHash", target)
	rec = httptest.NewRecorder()
	historyHandler.ServeHTTP(rec, historyReq)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"mergeId":"merge-1"`) {
		t.Fatalf("history status=%d body=%s", rec.Code, rec.Body.String())
	}
}
