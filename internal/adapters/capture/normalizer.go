package capture

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/kol-oss/http-frametrace-backend/internal/domain"
	"github.com/kol-oss/http-frametrace-backend/internal/ports"
)

type Normalizer struct{}

func (n *Normalizer) Normalize(_ context.Context, run domain.Run, artifacts ports.CaptureArtifacts) (domain.SimulationResult, error) {
	events := parseEvents(run, artifacts.EventsRaw)
	if len(events) == 0 {
		events = synthesizeEvents(run, artifacts)
	}
	annotateAndState(run, events)
	metrics := computeMetrics(run, artifacts, events)
	return domain.SimulationResult{Run: run, Timeline: events, Metrics: metrics}, nil
}

type rawEvent struct {
	TsMS         int64          `json:"ts_ms"`
	Actor        string         `json:"actor"`
	ClientSlot   *int           `json:"client_slot"`
	ConnectionID *string        `json:"connection_id"`
	StreamID     *int64         `json:"stream_id"`
	EventType    string         `json:"event_type"`
	Summary      string         `json:"summary"`
	Details      map[string]any `json:"details"`
}

func parseEvents(run domain.Run, raw []byte) []domain.TimelineEvent {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	var out []domain.TimelineEvent
	scanner := bufio.NewScanner(bytes.NewReader(raw))

	// increase buffer for larger lines
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 2*1024*1024)
	seq := 0
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var re rawEvent
		if err := json.Unmarshal(line, &re); err != nil {
			continue
		}
		if re.EventType == "" || re.Summary == "" {
			continue
		}
		if re.Actor == "" {
			re.Actor = "system"
		}
		if re.Details == nil {
			re.Details = map[string]any{}
		}
		seq++
		out = append(out, domain.TimelineEvent{
			EventID:      fmt.Sprintf("evt_%04d", seq),
			TsMS:         re.TsMS,
			Protocol:     run.Protocol,
			Actor:        re.Actor,
			ClientSlot:   re.ClientSlot,
			ConnectionID: re.ConnectionID,
			StreamID:     re.StreamID,
			EventType:    re.EventType,
			Summary:      sanitizeText(re.Summary),
			Details:      sanitizeDetails(re.Details),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TsMS == out[j].TsMS {
			return out[i].EventID < out[j].EventID
		}
		return out[i].TsMS < out[j].TsMS
	})
	for i := range out {
		out[i].EventID = fmt.Sprintf("evt_%04d", i+1)
	}
	return out
}

func sanitizeText(s string) string {
	// Minimal sanitization: size limit. Real sanitization should also redact secrets; runner must not emit them.
	if len(s) > 500 {
		return s[:500]
	}
	return s
}
func sanitizeDetails(in map[string]any) map[string]any {
	out := map[string]any{}
	allowed := map[string]bool{"method": true, "path": true, "status": true, "frame_type": true, "stream_state": true, "bytes": true, "error_code": true, "reason": true, "window_size": true, "direction": true, "packet_loss": true, "retransmit": true}
	for k, v := range in {
		if !allowed[k] {
			continue
		}
		out[k] = v
	}
	return out
}

func synthesizeEvents(run domain.Run, artifacts ports.CaptureArtifacts) []domain.TimelineEvent {
	// Deterministic minimal timeline when runner artifacts are unavailable.
	// This keeps API/schema flow functional for local MVP; real protocol capture comes from instrumented runner.
	start := int64(0)
	end := int64(run.Config.DurationSeconds * 1000)
	events := []domain.TimelineEvent{
		{EventID: "evt_0001", TsMS: start, Protocol: run.Protocol, Actor: "system", EventType: "simulation_started", Summary: "Simulation started", Details: map[string]any{"protocol": run.Protocol}},
	}
	if run.Protocol == domain.ProtocolHTTP3 {
		events = append(events, domain.TimelineEvent{EventID: "evt_0002", TsMS: start + 5, Protocol: run.Protocol, Actor: "client", EventType: "quic_handshake_started", Summary: "QUIC handshake started", Details: map[string]any{}},
			domain.TimelineEvent{EventID: "evt_0003", TsMS: start + 25, Protocol: run.Protocol, Actor: "server", EventType: "quic_handshake_completed", Summary: "QUIC handshake completed", Details: map[string]any{}})
	} else {
		events = append(events, domain.TimelineEvent{EventID: "evt_0002", TsMS: start + 2, Protocol: run.Protocol, Actor: "client", EventType: "tcp_connection_opened", Summary: "TCP connection opened", Details: map[string]any{}},
			domain.TimelineEvent{EventID: "evt_0003", TsMS: start + 10, Protocol: run.Protocol, Actor: "server", EventType: "http2_settings_exchanged", Summary: "HTTP/2 SETTINGS exchanged", Details: map[string]any{"frame_type": "SETTINGS"}})
	}

	// per active client representative events
	seq := len(events) + 1
	streamID := int64(1)
	for _, c := range run.Config.Clients {
		if c.Type == domain.ClientNotActive {
			continue
		}
		slot := c.Slot
		sid := streamID
		events = append(events,
			domain.TimelineEvent{EventID: fmt.Sprintf("evt_%04d", seq), TsMS: start + int64(50+slot), Protocol: run.Protocol, Actor: "client", ClientSlot: &slot, StreamID: &sid, EventType: "stream_opened", Summary: fmt.Sprintf("Client slot %d opened stream", slot), Details: map[string]any{"stream_state": "open"}},
		)
		seq++
		events = append(events,
			domain.TimelineEvent{EventID: fmt.Sprintf("evt_%04d", seq), TsMS: start + int64(100+slot*10), Protocol: run.Protocol, Actor: "server", ClientSlot: &slot, StreamID: &sid, EventType: "headers_sent", Summary: fmt.Sprintf("Response headers sent for client slot %d", slot), Details: map[string]any{"frame_type": "HEADERS"}},
		)
		seq++
		events = append(events,
			domain.TimelineEvent{EventID: fmt.Sprintf("evt_%04d", seq), TsMS: start + int64(150+slot*10), Protocol: run.Protocol, Actor: "server", ClientSlot: &slot, StreamID: &sid, EventType: "data_sent", Summary: fmt.Sprintf("Response data sent for client slot %d", slot), Details: map[string]any{"frame_type": "DATA"}},
		)
		seq++
		events = append(events,
			domain.TimelineEvent{EventID: fmt.Sprintf("evt_%04d", seq), TsMS: start + int64(180+slot*10), Protocol: run.Protocol, Actor: "system", ClientSlot: &slot, StreamID: &sid, EventType: "stream_closed", Summary: fmt.Sprintf("Stream closed for client slot %d", slot), Details: map[string]any{"stream_state": "closed"}},
		)
		seq++
		streamID += 2
		if seq > 400 {
			break
		} // keep bounded
	}
	events = append(events, domain.TimelineEvent{EventID: fmt.Sprintf("evt_%04d", seq), TsMS: end, Protocol: run.Protocol, Actor: "system", EventType: "simulation_completed", Summary: "Simulation completed", Details: map[string]any{"duration_ms": end}})
	return events
}

func annotateAndState(run domain.Run, events []domain.TimelineEvent) {
	active := run.Config.ActiveClientCount()
	completed := 0
	opened := 0
	closed := 0
	errorsCount := 0
	for i := range events {
		e := &events[i]
		if e.Details == nil {
			e.Details = map[string]any{}
		}
		switch e.EventType {
		case "stream_opened":
			opened++
		case "stream_closed":
			completed++
			closed++
		case "stream_error", "connection_error":
			errorsCount++
		}
		e.Annotation = annotationFor(run.Protocol, e.EventType)
		perClient := map[string]any{}
		if e.ClientSlot != nil {
			perClient["slot"] = *e.ClientSlot
			perClient["last_event_type"] = e.EventType
		}
		server := map[string]any{"active_streams": opened - closed}
		overall := map[string]any{"active_clients": active, "opened_streams": opened, "closed_streams": closed, "errors": errorsCount, "completed_requests": completed}
		if run.Protocol == domain.ProtocolHTTP2 {
			overall["hol_blocking_indicator"] = false
		} else {
			overall["quic_loss_retransmit_indicator"] = false
		}
		e.State = domain.TimelineState{PerClient: perClient, Server: server, Overall: overall}
	}
}

func computeMetrics(run domain.Run, artifacts ports.CaptureArtifacts, events []domain.TimelineEvent) domain.MetricSummary {
	active := run.Config.ActiveClientCount()
	total := 0
	for _, c := range run.Config.Clients {
		switch c.Type {
		case domain.ClientLightAPIPoller:
			total += 8
		case domain.ClientMediaStreamer:
			total += 6
		case domain.ClientParallelBurst:
			total += 12
		case domain.ClientHeavyPayload:
			total += 4
		}
	}
	completed := 0
	failed := 0
	opened := 0
	closed := 0
	streamErrors := 0
	flowControl := 0
	hol := 0
	quicLoss := 0
	for _, e := range events {
		switch e.EventType {
		case "stream_opened":
			opened++
		case "stream_closed":
			closed++
			completed++
		case "stream_error", "connection_error", "request_failed":
			streamErrors++
			failed++
		case "window_update", "flow_control_update":
			flowControl++
		case "hol_blocking_detected":
			hol++
		case "packet_lost", "packet_retransmitted", "quic_loss_detected":
			quicLoss++
		}
	}
	if artifacts.TotalRequests > 0 {
		total = artifacts.TotalRequests
	}
	if artifacts.CompletedRequests > 0 {
		completed = artifacts.CompletedRequests
	}
	if artifacts.FailedRequests > 0 {
		failed = artifacts.FailedRequests
	}

	// ensure consistency
	if completed > total {
		total = completed
	}
	if failed > total-completed { /* keep as-is */
	}
	duration := int64(run.Config.DurationSeconds * 1000)
	if !artifacts.EndedAt.IsZero() && !artifacts.StartedAt.IsZero() {
		duration = artifacts.EndedAt.Sub(artifacts.StartedAt).Milliseconds()
	}
	var holPtr *int
	var quicPtr *int
	if run.Protocol == domain.ProtocolHTTP2 {
		holPtr = &hol
	} else {
		quicPtr = &quicLoss
	}
	return domain.MetricSummary{
		SchemaVersion:            "1.0",
		Protocol:                 run.Protocol,
		DurationMS:               duration,
		ActiveClientCount:        active,
		TotalRequests:            total,
		CompletedRequests:        completed,
		FailedRequests:           failed,
		TotalBytes:               artifacts.TotalBytes,
		StreamsOpened:            opened,
		StreamsClosed:            closed,
		StreamErrors:             streamErrors,
		FlowControlEvents:        flowControl,
		HOLBlockingEvents:        holPtr,
		QUICLossRetransmitEvents: quicPtr,
	}
}

func annotationFor(protocol domain.Protocol, eventType string) domain.Annotation {
	// Static curated annotations (ANN-EVT-01..05). Minimal but RFC-referenced.
	base := map[string]domain.Annotation{
		"simulation_started":       {Title: "Simulation started", WhatHappened: "The simulation run started in a controlled environment.", WhyItMatters: "A fixed start point makes event ordering and timing easier to interpret.", RFCRefs: []domain.RFCRef{{RFC: "RFC 9110", Section: "3", URL: "https://www.rfc-editor.org/rfc/rfc9110#section-3"}}},
		"tcp_connection_opened":    {Title: "TCP connection opened", WhatHappened: "A TCP connection was established before HTTP/2 exchange.", WhyItMatters: "HTTP/2 runs over TCP, so connection setup affects initial request timing.", RFCRefs: []domain.RFCRef{{RFC: "RFC 9113", Section: "3", URL: "https://www.rfc-editor.org/rfc/rfc9113#section-3"}}},
		"http2_settings_exchanged": {Title: "HTTP/2 SETTINGS exchanged", WhatHappened: "HTTP/2 endpoints exchanged SETTINGS frames to establish connection parameters.", WhyItMatters: "SETTINGS communicate protocol limits and capabilities that affect streams and flow control.", RFCRefs: []domain.RFCRef{{RFC: "RFC 9113", Section: "6.5", URL: "https://www.rfc-editor.org/rfc/rfc9113#section-6.5"}}},
		"quic_handshake_started":   {Title: "QUIC handshake started", WhatHappened: "The QUIC handshake began to establish a secure transport connection.", WhyItMatters: "QUIC combines transport and cryptographic setup, affecting HTTP/3 startup.", RFCRefs: []domain.RFCRef{{RFC: "RFC 9000", Section: "7", URL: "https://www.rfc-editor.org/rfc/rfc9000#section-7"}}},
		"quic_handshake_completed": {Title: "QUIC handshake completed", WhatHappened: "The QUIC handshake completed and the connection became ready for streams.", WhyItMatters: "HTTP/3 requests can proceed once QUIC establishes a secure connection.", RFCRefs: []domain.RFCRef{{RFC: "RFC 9001", Section: "4", URL: "https://www.rfc-editor.org/rfc/rfc9001#section-4"}}},
		"stream_opened":            {Title: "Stream opened", WhatHappened: "A new HTTP stream was opened for a request/response exchange.", WhyItMatters: "Streams are the unit of multiplexed request handling in HTTP/2 and HTTP/3.", RFCRefs: []domain.RFCRef{{RFC: "RFC 9113", Section: "5.1", URL: "https://www.rfc-editor.org/rfc/rfc9113#section-5.1"}}},
		"headers_sent":             {Title: "Headers sent", WhatHappened: "HTTP header fields were sent for a stream.", WhyItMatters: "Headers start request/response processing and may be compressed by protocol-specific mechanisms.", RFCRefs: []domain.RFCRef{{RFC: "RFC 9113", Section: "6.2", URL: "https://www.rfc-editor.org/rfc/rfc9113#section-6.2"}}},
		"data_sent":                {Title: "Data sent", WhatHappened: "HTTP message body data was transmitted on a stream.", WhyItMatters: "Data frames show payload transfer progress and can be affected by flow control.", RFCRefs: []domain.RFCRef{{RFC: "RFC 9113", Section: "6.1", URL: "https://www.rfc-editor.org/rfc/rfc9113#section-6.1"}}},
		"window_update":            {Title: "Flow control window updated", WhatHappened: "A flow-control window update increased the amount of data allowed to be sent.", WhyItMatters: "Flow control prevents senders from overwhelming receivers and can limit throughput.", RFCRefs: []domain.RFCRef{{RFC: "RFC 9113", Section: "6.9", URL: "https://www.rfc-editor.org/rfc/rfc9113#section-6.9"}}},
		"flow_control_update":      {Title: "Flow control update", WhatHappened: "Flow-control credit was updated for a connection or stream.", WhyItMatters: "Flow control governs how much data can be in flight.", RFCRefs: []domain.RFCRef{{RFC: "RFC 9000", Section: "4", URL: "https://www.rfc-editor.org/rfc/rfc9000#section-4"}}},
		"stream_closed":            {Title: "Stream closed", WhatHappened: "The stream completed and was closed.", WhyItMatters: "Stream closure indicates request/response exchange finished for that stream.", RFCRefs: []domain.RFCRef{{RFC: "RFC 9113", Section: "5.1", URL: "https://www.rfc-editor.org/rfc/rfc9113#section-5.1"}}},
		"stream_error":             {Title: "Stream error", WhatHappened: "A stream-level error occurred.", WhyItMatters: "Stream errors can fail one exchange without necessarily terminating the whole connection.", RFCRefs: []domain.RFCRef{{RFC: "RFC 9113", Section: "5.4.2", URL: "https://www.rfc-editor.org/rfc/rfc9113#section-5.4.2"}}},
		"connection_error":         {Title: "Connection error", WhatHappened: "A connection-level error occurred.", WhyItMatters: "Connection errors affect all active streams on that connection.", RFCRefs: []domain.RFCRef{{RFC: "RFC 9113", Section: "5.4.1", URL: "https://www.rfc-editor.org/rfc/rfc9113#section-5.4.1"}}},
		"packet_lost":              {Title: "Packet loss detected", WhatHappened: "Packet loss was detected during QUIC transport.", WhyItMatters: "Loss can trigger retransmission and affect latency, but QUIC streams can progress independently.", RFCRefs: []domain.RFCRef{{RFC: "RFC 9002", Section: "6", URL: "https://www.rfc-editor.org/rfc/rfc9002#section-6"}}},
		"packet_retransmitted":     {Title: "Packet retransmitted", WhatHappened: "Lost data was retransmitted.", WhyItMatters: "Retransmission recovers lost data; in QUIC it avoids TCP-style head-of-line blocking across streams.", RFCRefs: []domain.RFCRef{{RFC: "RFC 9002", Section: "7", URL: "https://www.rfc-editor.org/rfc/rfc9002#section-7"}}},
		"hol_blocking_detected":    {Title: "Head-of-line blocking indicator", WhatHappened: "A delay pattern consistent with TCP head-of-line blocking was observed.", WhyItMatters: "HTTP/2 multiplexes streams but still depends on TCP ordering, so one loss can delay others.", RFCRefs: []domain.RFCRef{{RFC: "RFC 9113", Section: "1", URL: "https://www.rfc-editor.org/rfc/rfc9113#section-1"}}},
		"simulation_completed":     {Title: "Simulation completed", WhatHappened: "The simulation finished and results were finalized.", WhyItMatters: "Completion marks the point where normalized timeline and metrics are ready for inspection.", RFCRefs: []domain.RFCRef{{RFC: "RFC 9110", Section: "3", URL: "https://www.rfc-editor.org/rfc/rfc9110#section-3"}}},
	}
	if a, ok := base[eventType]; ok {
		// adjust H2/H3 specific refs where useful
		if protocol == domain.ProtocolHTTP3 {
			if eventType == "stream_opened" || eventType == "headers_sent" || eventType == "data_sent" || eventType == "stream_closed" {
				a.RFCRefs = []domain.RFCRef{{RFC: "RFC 9114", Section: "6", URL: "https://www.rfc-editor.org/rfc/rfc9114#section-6"}}
			}
		}
		return a
	}

	// Fallback for unknown but supported-by-runner event types: still provide curated generic annotation (no AI).
	rfc := domain.RFCRef{RFC: "RFC 9110", Section: "3", URL: "https://www.rfc-editor.org/rfc/rfc9110#section-3"}
	if protocol == domain.ProtocolHTTP2 {
		rfc = domain.RFCRef{RFC: "RFC 9113", Section: "1", URL: "https://www.rfc-editor.org/rfc/rfc9113#section-1"}
	}
	if protocol == domain.ProtocolHTTP3 {
		rfc = domain.RFCRef{RFC: "RFC 9114", Section: "1", URL: "https://www.rfc-editor.org/rfc/rfc9114#section-1"}
	}
	return domain.Annotation{Title: "Protocol event", WhatHappened: "A protocol event was recorded during the simulation.", WhyItMatters: "This event contributes to the timeline and helps explain protocol behavior.", RFCRefs: []domain.RFCRef{rfc}}
}
