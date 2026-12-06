package dockerunner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/kol-oss/http-frametrace-backend/internal/domain"
	"github.com/kol-oss/http-frametrace-backend/internal/ports"
)

type Runner struct {
	NetworkPrefix string
	ServerImage   string
	ClientImage   string
}

func (r *Runner) netName(runID string) string    { return r.NetworkPrefix + "-" + runID }
func (r *Runner) serverName(runID string) string { return r.NetworkPrefix + "-srv-" + runID }
func (r *Runner) clientName(runID string) string { return r.NetworkPrefix + "-cli-" + runID }

func (r *Runner) RunSimulation(ctx context.Context, run domain.Run) (ports.CaptureArtifacts, error) {
	artifacts := ports.CaptureArtifacts{RunID: run.RunID, Protocol: run.Protocol, StartedAt: time.Now().UTC()}
	net := r.netName(run.RunID)
	server := r.serverName(run.RunID)
	client := r.clientName(run.RunID)

	// Create isolated network
	if out, err := r.docker(ctx, "network", "create", "--label", "httpframetrace.run_id="+run.RunID, net); err != nil {
		return artifacts, fmt.Errorf("create network: %w (%s)", err, out)
	}

	// Start server
	serverArgs := []string{"run", "-d", "--name", server, "--network", net, "--cap-add", "NET_ADMIN",
		"--label", "httpframetrace.run_id=" + run.RunID,
		"--cpus", "1", "--memory", "512m", "--pids-limit", "256",
		"-e", "HFT_PROTOCOL=" + string(run.Protocol),
		"-e", "HFT_RUN_ID=" + run.RunID,
		r.ServerImage}
	if out, err := r.docker(ctx, serverArgs...); err != nil {
		return artifacts, fmt.Errorf("start server: %w (%s)", err, out)
	}

	// Apply netem on server container (best effort; requires tc in image/cap)
	if err := r.applyNetem(ctx, server, run.Config.Network); err != nil {
		return artifacts, fmt.Errorf("apply netem: %w", err)
	}

	// Run client workload (blocks until done)
	cfgJSON, _ := json.Marshal(run.Config)
	clientArgs := []string{"run", "--name", client, "--network", net, "--cap-add", "NET_ADMIN",
		"--label", "httpframetrace.run_id=" + run.RunID,
		"--cpus", "1", "--memory", "512m", "--pids-limit", "256",
		"-e", "HFT_PROTOCOL=" + string(run.Protocol),
		"-e", "HFT_RUN_ID=" + run.RunID,
		"-e", "HFT_CONFIG_JSON=" + string(cfgJSON),
		"-e", "HFT_SERVER_HOST=" + server,
		r.ClientImage}
	out, err := r.docker(ctx, clientArgs...)
	if err != nil {
		return artifacts, fmt.Errorf("run client: %w (%s)", err, out)
	}
	artifacts.EndedAt = time.Now().UTC()

	// Collect structured JSONL/JSON events from client stdout.
	artifacts.EventsRaw = []byte(strings.TrimSpace(out))

	// Try parse summary line if present
	var summary struct {
		TotalRequests     int   `json:"total_requests"`
		CompletedRequests int   `json:"completed_requests"`
		FailedRequests    int   `json:"failed_requests"`
		TotalBytes        int64 `json:"total_bytes"`
	}

	// look for last JSON object
	lines := bytes.Split([]byte(artifacts.EventsRaw), []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		line := bytes.TrimSpace(lines[i])
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		if json.Unmarshal(line, &summary) == nil && (summary.TotalRequests > 0 || summary.CompletedRequests > 0 || summary.FailedRequests > 0) {
			artifacts.TotalRequests = summary.TotalRequests
			artifacts.CompletedRequests = summary.CompletedRequests
			artifacts.FailedRequests = summary.FailedRequests
			artifacts.TotalBytes = summary.TotalBytes
			break
		}
	}
	return artifacts, nil
}

func (r *Runner) applyNetem(ctx context.Context, container string, n domain.NetworkProfile) error {
	// Build tc netem args. Bandwidth handled via tbf if set.
	parts := []string{"tc", "qdisc", "replace", "dev", "eth0", "root", "netem"}
	if n.LatencyMS > 0 {
		parts = append(parts, "delay", fmt.Sprintf("%dms", n.LatencyMS))
	}
	if n.JitterMS > 0 {
		parts = append(parts, fmt.Sprintf("%dms", n.JitterMS), "distribution", "normal")
	}
	if n.LossPercent > 0 {
		parts = append(parts, "loss", fmt.Sprintf("%v%%", n.LossPercent))
	}

	// If nothing to apply, skip.
	if n.LatencyMS == 0 && n.JitterMS == 0 && n.LossPercent == 0 && n.BandwidthMbps.None {
		return nil
	}
	if n.LatencyMS > 0 || n.JitterMS > 0 || n.LossPercent > 0 {
		args := append([]string{"exec", container}, parts...)
		if out, err := r.docker(ctx, args...); err != nil {
			return fmt.Errorf("tc netem: %w (%s)", err, out)
		}
	}
	if !n.BandwidthMbps.None {
		// apply tbf for bandwidth limit
		rate := fmt.Sprintf("%dmbit", n.BandwidthMbps.Mbps)
		args := []string{"exec", container, "tc", "qdisc", "add", "dev", "eth0", "root", "tbf", "rate", rate, "burst", "32kbit", "latency", "400ms"}
		if out, err := r.docker(ctx, args...); err != nil {
			return fmt.Errorf("tc tbf: %w (%s)", err, out)
		}
	}
	return nil
}

func (r *Runner) CleanupRun(ctx context.Context, runID string) error {
	// best effort cleanup; do not fail hard on missing resources
	_, _ = r.docker(ctx, "rm", "-f", r.clientName(runID))
	_, _ = r.docker(ctx, "rm", "-f", r.serverName(runID))
	_, _ = r.docker(ctx, "network", "rm", r.netName(runID))

	// also cleanup by label in case names differ
	out, err := r.docker(ctx, "ps", "-aq", "--filter", "label=httpframetrace.run_id="+runID)
	if err == nil {
		for _, id := range strings.Fields(out) {
			_, _ = r.docker(ctx, "rm", "-f", id)
		}
	}
	out2, err2 := r.docker(ctx, "network", "ls", "-q", "--filter", "label=httpframetrace.run_id="+runID)
	if err2 == nil {
		for _, id := range strings.Fields(out2) {
			_, _ = r.docker(ctx, "network", "rm", id)
		}
	}
	return nil
}

func (r *Runner) ReconcileOrphans(ctx context.Context, knownActiveRunIDs []string) error {
	// Minimal: cleanup labeled resources not in known active set.
	out, err := r.docker(ctx, "ps", "-a", "--format", "{{.ID}} {{.Label \"httpframetrace.run_id\"}}", "--filter", "label=httpframetrace.run_id")
	if err != nil {
		return nil
	}
	known := map[string]bool{}
	for _, id := range knownActiveRunIDs {
		known[id] = true
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		runID := fields[1]
		if runID != "" && !known[runID] {
			_ = r.CleanupRun(ctx, runID)
		}
	}
	return nil
}

func (r *Runner) docker(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	msg := strings.TrimSpace(stdout.String())
	if err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg != "" {
			msg = errMsg
		}
		return msg, err
	}
	return msg, nil
}

var _ ports.DockerRunner = (*Runner)(nil)
