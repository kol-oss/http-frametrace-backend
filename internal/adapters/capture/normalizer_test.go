package capture

import (
	"context"
	"testing"
	"time"

	"github.com/kol-oss/http-frametrace-backend/internal/domain"
	"github.com/kol-oss/http-frametrace-backend/internal/ports"
)

func TestNormalizeSynthesizesCanonicalResult(t *testing.T) {
	n := &Normalizer{}
	clients := make([]domain.ClientSlot, 96)
	for i := 0; i < 96; i++ {
		typ := domain.ClientNotActive
		if i == 0 {
			typ = domain.ClientLightAPIPoller
		}
		if i == 1 {
			typ = domain.ClientParallelBurst
		}
		clients[i] = domain.ClientSlot{Slot: i + 1, Type: typ}
	}
	run := domain.Run{RunID: "run_test", OwnerUserID: "usr_test", Status: domain.RunCompleted, Protocol: domain.ProtocolHTTP2, CreatedAt: time.Now().UTC(), Config: domain.SimulationConfig{SchemaVersion: "1.0", Name: "Test", Protocol: domain.ProtocolHTTP2, DurationSeconds: 15, StartMode: domain.StartModeBurst, Clients: clients, Network: domain.NetworkProfile{LatencyMS: 0, JitterMS: 0, LossPercent: 0, BandwidthMbps: domain.Bandwidth{None: true}}}}
	res, err := n.Normalize(context.Background(), run, ports.CaptureArtifacts{RunID: run.RunID, Protocol: run.Protocol, StartedAt: time.Now().UTC(), EndedAt: time.Now().UTC().Add(15 * time.Second)})
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if len(res.Timeline) == 0 {
		t.Fatalf("expected timeline events")
	}
	if res.Metrics.SchemaVersion != "1.0" {
		t.Fatalf("bad metrics schema version")
	}
	if res.Metrics.ActiveClientCount != 2 {
		t.Fatalf("expected 2 active clients, got %d", res.Metrics.ActiveClientCount)
	}
	if res.Metrics.TotalRequests != 20 {
		t.Fatalf("expected 20 requests (8+12), got %d", res.Metrics.TotalRequests)
	}
	for i, e := range res.Timeline {
		if e.EventID == "" || e.EventType == "" || e.Summary == "" {
			t.Fatalf("event %d missing required fields", i)
		}
		if len(e.Annotation.RFCRefs) == 0 {
			t.Fatalf("event %d missing rfc refs", i)
		}
		if e.Annotation.Title == "" {
			t.Fatalf("event %d missing annotation title", i)
		}
	}
}
