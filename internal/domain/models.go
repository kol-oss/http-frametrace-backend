package domain

import "time"

type User struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Email     string  `json:"email"`
	AvatarURL *string `json:"avatar_url"`
	Provider  string  `json:"provider"`
}

type SavedScenario struct {
	ID          string           `json:"id"`
	OwnerUserID string           `json:"owner_user_id"`
	Name        string           `json:"name"`
	Config      SimulationConfig `json:"config"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
}

type SavedScenarioInput struct {
	Name   string           `json:"name"`
	Config SimulationConfig `json:"config"`
}

type CreateRunRequest struct {
	Config         SimulationConfig `json:"config"`
	IdempotencyKey string           `json:"idempotency_key,omitempty"`
}

type TimelineEvent struct {
	EventID      string         `json:"event_id"`
	TsMS         int64          `json:"ts_ms"`
	Protocol     Protocol       `json:"protocol"`
	Actor        string         `json:"actor"` // client|server|system
	ClientSlot   *int           `json:"client_slot"`
	ConnectionID *string        `json:"connection_id"`
	StreamID     *int64         `json:"stream_id"`
	EventType    string         `json:"event_type"`
	Summary      string         `json:"summary"`
	Details      map[string]any `json:"details"`
	State        TimelineState  `json:"state"`
	Annotation   Annotation     `json:"annotation"`
}

type TimelineState struct {
	PerClient map[string]any `json:"per_client"`
	Server    map[string]any `json:"server"`
	Overall   map[string]any `json:"overall"`
}

type Annotation struct {
	Title        string   `json:"title"`
	WhatHappened string   `json:"what_happened"`
	WhyItMatters string   `json:"why_it_matters"`
	RFCRefs      []RFCRef `json:"rfc_refs"`
}

type RFCRef struct {
	RFC     string `json:"rfc"`
	Section string `json:"section"`
	URL     string `json:"url"`
}

type MetricSummary struct {
	SchemaVersion            string   `json:"schema_version"`
	Protocol                 Protocol `json:"protocol"`
	DurationMS               int64    `json:"duration_ms"`
	ActiveClientCount        int      `json:"active_client_count"`
	TotalRequests            int      `json:"total_requests"`
	CompletedRequests        int      `json:"completed_requests"`
	FailedRequests           int      `json:"failed_requests"`
	TotalBytes               int64    `json:"total_bytes"`
	StreamsOpened            int      `json:"streams_opened"`
	StreamsClosed            int      `json:"streams_closed"`
	StreamErrors             int      `json:"stream_errors"`
	FlowControlEvents        int      `json:"flow_control_events"`
	HOLBlockingEvents        *int     `json:"hol_blocking_events,omitempty"`
	QUICLossRetransmitEvents *int     `json:"quic_loss_retransmit_events,omitempty"`
}

type SimulationResult struct {
	Run      Run             `json:"run"`
	Timeline []TimelineEvent `json:"timeline"`
	Metrics  MetricSummary   `json:"metrics"`
}

// ErrorResponse matches contracts error schema.
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

type ErrorBody struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	RequestID string            `json:"request_id,omitempty"`
	Details   []ValidationError `json:"details,omitempty"`
}
