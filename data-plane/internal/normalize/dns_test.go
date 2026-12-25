package normalize

import (
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func TestNormalizeDNS_STD_ING_01(t *testing.T) {
	received := time.Date(2026, 12, 25, 3, 0, 0, 0, time.UTC)
	normalizer := New()
	query := ingest.RawEvent{
		EventID:    "evt-dns-1",
		SourceID:   "dns-1",
		SourceType: ingest.SourceTypeDNS,
		Protocol:   "dns-udp",
		ReceivedAt: received,
		Payload: []byte(`{"time":"2026-12-25T03:00:00Z","source":"192.0.2.10","dns.client_ip":"192.0.2.10",` +
			`"dns.qname":"example.com","dns.qtype":"A","dns.qclass":"IN","dns.response":false,` +
			`"dns.rcode":"NOERROR","dns.answer_count":0}`),
	}
	event, err := normalizer.Normalize(query)
	if err != nil {
		t.Fatalf("normalize DNS query: %v", err)
	}
	if !event.Time.Equal(received) || event.Source != "192.0.2.10" {
		t.Fatalf("unexpected DNS time/source: time=%s source=%q", event.Time, event.Source)
	}
	if event.Quality.Completeness != 0.6 || event.Quality.SourceTrust != 0.8 {
		t.Fatalf("unexpected DNS quality: %+v", event.Quality)
	}
	if event.Fields["dns.qname"] != "example.com" || event.Fields["dns.qtype"] != "A" ||
		event.Fields["dns.client_ip"] != "192.0.2.10" {
		t.Fatalf("unexpected DNS fields: %+v", event.Fields)
	}

	ptr := ingest.RawEvent{
		EventID:    "evt-dns-ptr",
		SourceID:   "dns-1",
		SourceType: ingest.SourceTypeDNS,
		Protocol:   "dns-udp",
		ReceivedAt: received,
		Payload: []byte(`{"time":"2026-12-25T03:00:00Z","source":"192.0.2.1","dns.qname":"60.2.0.192.in-addr.arpa",` +
			`"dns.qtype":"PTR","dns.response":true,"dns.rcode":"NOERROR","ip":"192.0.2.60",` +
			`"hostname":"host-60.example.com","dns.answer_count":1}`),
	}
	event, err = normalizer.Normalize(ptr)
	if err != nil {
		t.Fatalf("normalize DNS PTR: %v", err)
	}
	keys := map[string]string{}
	for _, key := range event.DeviceKeys {
		keys[key.Type] = key.Value
	}
	if keys["ip_hostname"] != "192.0.2.60|host-60.example.com" {
		t.Fatalf("unexpected DNS PTR device keys: %+v", event.DeviceKeys)
	}
	if event.Fields["dns.qname"] != "60.2.0.192.in-addr.arpa" || event.Fields["dns.response"] != true {
		t.Fatalf("unexpected DNS PTR fields: %+v", event.Fields)
	}
}
