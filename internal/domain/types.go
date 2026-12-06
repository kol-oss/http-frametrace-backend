package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

type Protocol string

type StartMode string

type ClientType string

type RunStatus string

const (
	ProtocolHTTP2 Protocol = "http2"
	ProtocolHTTP3 Protocol = "http3"

	StartModeBurst  StartMode = "burst"
	StartModeRampUp StartMode = "ramp_up"

	ClientLightAPIPoller ClientType = "light_api_poller"
	ClientMediaStreamer  ClientType = "media_streamer"
	ClientParallelBurst  ClientType = "parallel_burst"
	ClientHeavyPayload   ClientType = "heavy_payload"
	ClientNotActive      ClientType = "not_active"

	RunQueued     RunStatus = "queued"
	RunRunning    RunStatus = "running"
	RunProcessing RunStatus = "processing"
	RunCompleted  RunStatus = "completed"
	RunFailed     RunStatus = "failed"
	RunCancelled  RunStatus = "cancelled"
	RunTimedOut   RunStatus = "timed_out"
)

var ErrValidation = errors.New("validation")
var ErrNotFound = errors.New("not_found")
var ErrUnauthorized = errors.New("unauthorized")
var ErrConflict = errors.New("conflict")
var ErrQueueFull = errors.New("queue_full")

type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type ValidationErrors []ValidationError

func (v ValidationErrors) Error() string {
	if len(v) == 0 {
		return "validation failed"
	}
	return fmt.Sprintf("validation failed: %s %s", v[0].Field, v[0].Message)
}

type SimulationConfig struct {
	SchemaVersion   string         `json:"schema_version"`
	Name            string         `json:"name"`
	Protocol        Protocol       `json:"protocol"`
	DurationSeconds int            `json:"duration_seconds"`
	StartMode       StartMode      `json:"start_mode"`
	Clients         []ClientSlot   `json:"clients"`
	Network         NetworkProfile `json:"network"`
}

type ClientSlot struct {
	Slot int        `json:"slot"`
	Type ClientType `json:"type"`
}

type NetworkProfile struct {
	LatencyMS     int       `json:"latency_ms"`
	JitterMS      int       `json:"jitter_ms"`
	LossPercent   float64   `json:"loss_percent"`
	BandwidthMbps Bandwidth `json:"bandwidth_mbps"`
}

// Bandwidth supports "none" or integer Mbps values (1,10,50).
type Bandwidth struct {
	None bool
	Mbps int
}

func (b Bandwidth) MarshalJSON() ([]byte, error) {
	if b.None {
		return []byte(`"none"`), nil
	}
	return []byte(fmt.Sprintf("%d", b.Mbps)), nil
}

func (b *Bandwidth) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == `"none"` {
		b.None = true
		b.Mbps = 0
		return nil
	}
	var n int
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil {
		return fmt.Errorf("bandwidth_mbps must be \"none\" or one of 1,10,50")
	}
	b.None = false
	b.Mbps = n
	return nil
}

func (c SimulationConfig) Validate() ValidationErrors {
	var errs ValidationErrors
	add := func(field, msg string) { errs = append(errs, ValidationError{Field: field, Message: msg}) }
	if c.SchemaVersion != "1.0" {
		add("schema_version", "must be \"1.0\"")
	}
	name := strings.TrimSpace(c.Name)
	if len([]rune(name)) < 1 || len([]rune(name)) > 100 {
		add("name", "must be between 1 and 100 characters")
	}
	if c.Protocol != ProtocolHTTP2 && c.Protocol != ProtocolHTTP3 {
		add("protocol", "must be one of: http2, http3")
	}
	if c.DurationSeconds < 15 || c.DurationSeconds > 30 {
		add("duration_seconds", "must be between 15 and 30")
	}
	if c.StartMode != StartModeBurst && c.StartMode != StartModeRampUp {
		add("start_mode", "must be one of: burst, ramp_up")
	}
	if len(c.Clients) != 96 {
		add("clients", "must contain exactly 96 client slots")
	}
	seen := make(map[int]bool, len(c.Clients))
	active := 0
	allowedTypes := map[ClientType]bool{
		ClientLightAPIPoller: true, ClientMediaStreamer: true, ClientParallelBurst: true, ClientHeavyPayload: true, ClientNotActive: true,
	}
	for i, slot := range c.Clients {
		field := fmt.Sprintf("clients[%d]", i)
		if slot.Slot < 1 || slot.Slot > 96 {
			add(field+".slot", "must be between 1 and 96")
		}
		if seen[slot.Slot] {
			add(field+".slot", "must be unique")
		}
		seen[slot.Slot] = true
		if !allowedTypes[slot.Type] {
			add(field+".type", "must be one of: light_api_poller, media_streamer, parallel_burst, heavy_payload, not_active")
		}
		if slot.Type != ClientNotActive {
			active++
		}
	}

	// Ensure slots 1..96 are present.
	for s := 1; s <= 96; s++ {
		if !seen[s] {
			add("clients", fmt.Sprintf("missing slot %d", s))
			break
		}
	}
	if active < 1 {
		add("clients", "must include at least 1 active client slot")
	}
	if !slices.Contains([]int{0, 30, 100}, c.Network.LatencyMS) {
		add("network.latency_ms", "must be one of: 0, 30, 100")
	}
	if !slices.Contains([]int{0, 10, 50}, c.Network.JitterMS) {
		add("network.jitter_ms", "must be one of: 0, 10, 50")
	}
	allowedLoss := []float64{0, 1, 5, 10}
	lossOK := false
	for _, v := range allowedLoss {
		if c.Network.LossPercent == v {
			lossOK = true
			break
		}
	}
	if !lossOK {
		add("network.loss_percent", "must be one of: 0, 1, 5, 10")
	}
	if c.Network.BandwidthMbps.None {
		// ok
	} else if !slices.Contains([]int{1, 10, 50}, c.Network.BandwidthMbps.Mbps) {
		add("network.bandwidth_mbps", "must be one of: \"none\", 1, 10, 50")
	}

	// SIM-VAL-02: no external targets/commands/images in config - structurally impossible by schema; reject unknown via strict JSON decoding at boundary.
	_ = name
	return errs
}

func (c SimulationConfig) ActiveClientCount() int {
	n := 0
	for _, s := range c.Clients {
		if s.Type != ClientNotActive {
			n++
		}
	}
	return n
}

type Run struct {
	RunID         string           `json:"run_id"`
	OwnerUserID   string           `json:"owner_user_id"`
	Status        RunStatus        `json:"status"`
	Protocol      Protocol         `json:"protocol"`
	CreatedAt     time.Time        `json:"created_at"`
	StartedAt     *time.Time       `json:"started_at,omitempty"`
	EndedAt       *time.Time       `json:"ended_at,omitempty"`
	QueuePosition *int             `json:"queue_position,omitempty"`
	Error         *RunError        `json:"error,omitempty"`
	Config        SimulationConfig `json:"config"`
}

type RunError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func IsActiveStatus(s RunStatus) bool {
	return s == RunQueued || s == RunRunning || s == RunProcessing
}

func CanCancel(status RunStatus) bool {
	return status == RunQueued
}

func CanTransition(from, to RunStatus) bool {
	switch from {
	case RunQueued:
		return to == RunRunning || to == RunCancelled || to == RunFailed
	case RunRunning:
		return to == RunProcessing || to == RunFailed || to == RunTimedOut
	case RunProcessing:
		return to == RunCompleted || to == RunFailed || to == RunTimedOut
	default:
		return false // terminal
	}
}
