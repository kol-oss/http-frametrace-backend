package domain

import "testing"

func validConfig() SimulationConfig {
	clients := make([]ClientSlot, 96)
	for i := 0; i < 96; i++ {
		t := ClientNotActive
		if i == 0 {
			t = ClientLightAPIPoller
		}
		clients[i] = ClientSlot{Slot: i + 1, Type: t}
	}
	return SimulationConfig{
		SchemaVersion:   "1.0",
		Name:            "Test",
		Protocol:        ProtocolHTTP2,
		DurationSeconds: 15,
		StartMode:       StartModeBurst,
		Clients:         clients,
		Network:         NetworkProfile{LatencyMS: 30, JitterMS: 10, LossPercent: 1, BandwidthMbps: Bandwidth{None: true}},
	}
}

func TestSimulationConfigValidate_Valid(t *testing.T) {
	cfg := validConfig()
	if errs := cfg.Validate(); len(errs) != 0 {
		t.Fatalf("expected no errors, got %+v", errs)
	}
}

func TestSimulationConfigValidate_RejectsZeroActive(t *testing.T) {
	cfg := validConfig()
	for i := range cfg.Clients {
		cfg.Clients[i].Type = ClientNotActive
	}
	errs := cfg.Validate()
	if len(errs) == 0 {
		t.Fatalf("expected error")
	}
	found := false
	for _, e := range errs {
		if e.Field == "clients" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected clients error, got %+v", errs)
	}
}

func TestSimulationConfigValidate_RejectsBadDuration(t *testing.T) {
	cfg := validConfig()
	cfg.DurationSeconds = 45
	errs := cfg.Validate()
	if len(errs) == 0 {
		t.Fatalf("expected error")
	}
}

func TestSimulationConfigValidate_RejectsBadSlotCount(t *testing.T) {
	cfg := validConfig()
	cfg.Clients = cfg.Clients[:95]
	errs := cfg.Validate()
	if len(errs) == 0 {
		t.Fatalf("expected error")
	}
}

func TestSimulationConfigValidate_RejectsBadNetwork(t *testing.T) {
	cfg := validConfig()
	cfg.Network.LatencyMS = 12
	errs := cfg.Validate()
	if len(errs) == 0 {
		t.Fatalf("expected error")
	}
}

func TestCanTransition(t *testing.T) {
	cases := []struct {
		from, to RunStatus
		ok       bool
	}{
		{RunQueued, RunRunning, true},
		{RunQueued, RunCancelled, true},
		{RunQueued, RunCompleted, false},
		{RunRunning, RunProcessing, true},
		{RunRunning, RunTimedOut, true},
		{RunRunning, RunCancelled, false},
		{RunProcessing, RunCompleted, true},
		{RunProcessing, RunFailed, true},
		{RunCompleted, RunFailed, false},
		{RunCancelled, RunRunning, false},
	}
	for _, c := range cases {
		if got := CanTransition(c.from, c.to); got != c.ok {
			t.Fatalf("transition %s->%s got %v want %v", c.from, c.to, got, c.ok)
		}
	}
}

func TestCanCancelOnlyQueued(t *testing.T) {
	if !CanCancel(RunQueued) {
		t.Fatal("queued should be cancellable")
	}
	for _, s := range []RunStatus{RunRunning, RunProcessing, RunCompleted, RunFailed, RunTimedOut, RunCancelled} {
		if CanCancel(s) {
			t.Fatalf("%s should not be cancellable", s)
		}
	}
}
