package auditarchive

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/tcgp/data-plane/internal/controlplaneclient"
	"github.com/tcgp/data-plane/internal/observability"
)

// HTTPAnchorReporter 将区域每日根哈希锚点上报控制面 /api/v1/audit:region-anchors。
type HTTPAnchorReporter struct {
	BaseURL  string
	TenantID string
	RegionID string
	APIKey   string
	Client   *http.Client
	Now      func() time.Time
}

func NewHTTPAnchorReporter(baseURL, tenantID, regionID string) *HTTPAnchorReporter {
	return &HTTPAnchorReporter{
		BaseURL:  strings.TrimRight(baseURL, "/"),
		TenantID: tenantID,
		RegionID: regionID,
		Client:   &http.Client{Timeout: 3 * time.Second},
		Now:      time.Now,
	}
}

type anchorReportPayload struct {
	TenantID           string    `json:"tenantId"`
	RegionID           string    `json:"regionId"`
	ChainScope         string    `json:"chainScope"`
	AnchorDate         string    `json:"anchorDate"`
	ChainLength        int64     `json:"chainLength"`
	RootHash           string    `json:"rootHash"`
	ObjectKey          string    `json:"objectKey"`
	ObjectChecksum     string    `json:"objectChecksum"`
	PreviousAnchorDate string    `json:"previousAnchorDate,omitempty"`
	PreviousRootHash   string    `json:"previousRootHash,omitempty"`
	AnchoredAt         time.Time `json:"anchoredAt"`
}

func (r *HTTPAnchorReporter) ReportAnchor(ctx context.Context, anchor Anchor) error {
	if strings.TrimSpace(r.BaseURL) == "" || strings.TrimSpace(r.TenantID) == "" ||
		strings.TrimSpace(r.RegionID) == "" {
		return errors.New("auditarchive: control plane url, tenant and region are required")
	}
	payload, err := json.Marshal(anchorReportPayload{
		TenantID:           anchor.TenantID,
		RegionID:           anchor.RegionID,
		ChainScope:         anchor.ChainScope,
		AnchorDate:         anchor.AnchorDate,
		ChainLength:        anchor.ChainLength,
		RootHash:           anchor.RootHash,
		ObjectKey:          anchor.ObjectKey,
		ObjectChecksum:     anchor.ObjectChecksum,
		PreviousAnchorDate: anchor.PreviousAnchorDate,
		PreviousRootHash:   anchor.PreviousRootHash,
		AnchoredAt:         anchor.AnchoredAt,
	})
	if err != nil {
		return fmt.Errorf("auditarchive: encode anchor report: %w", err)
	}
	endpoint := r.BaseURL + "/api/v1/audit:region-anchors"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("auditarchive: build anchor report request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Tenant-Id", r.TenantID)
	request.Header.Set("X-Region-Id", r.RegionID)
	request.Header.Set("X-User-Id", "data-plane-audit-archive")
	request.Header.Set("X-Roles", "ADMIN")
	request.Header.Set("X-Request-Id", "audit-anchor-report")
	controlplaneclient.ApplyAPIKey(request, r.APIKey)
	observability.InjectHTTP(request.Header, observability.TraceID(ctx))
	request.Header.Set("Idempotency-Key", fmt.Sprintf(
		"audit-anchor-%s-%s-%d", r.RegionID, anchor.AnchorDate, anchor.ChainLength))
	client := r.Client
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Second}
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("auditarchive: report anchor to control plane: %w", err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("auditarchive: control plane anchor report HTTP %d: %s",
			response.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}
