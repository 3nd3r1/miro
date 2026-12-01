package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"math"
	"net"
	"net/http"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/3nd3r1/miro/internal/eval"
	"github.com/3nd3r1/miro/internal/status"
)

const (
	defaultListenAddr       = "127.0.0.1:8090"
	serverReadHeaderTimeout = 5 * time.Second
	serverShutdownTimeout   = 5 * time.Second
)

//go:embed dashboard.html
var dashboardHTML string

var dashboardTmpl = template.Must(template.New("dashboard.html").Parse(dashboardHTML))

// ServeOptions configures the hub HTTP dashboard server.
type ServeOptions struct {
	StatePath  string
	ListenAddr string
	Now        func() time.Time
	Stdout     io.Writer
}

type dashboardData struct {
	StatePath  string
	RenderedAt string
	Summary    fleetSummary
	Sites      []siteView
}

type fleetSummary struct {
	TotalSites     int
	InSync         int
	Healthy        int
	RolledBack     int
	PendingBundles int
}

type siteView struct {
	SiteID               string
	SyncStatus           string
	SyncLabel            string
	SyncTone             string
	HealthLabel          string
	HealthMessage        string
	HealthTone           string
	LastContactSeq       string
	LastContactAt        string
	Desired              *DesiredState
	Actual               *ActualState
	EvalResult           *eval.Result
	EvalThresholdPercent int
	RolloutEvents        []rolloutEventView
	PendingBundles       []ExportedBundle
	AgentLogTail         []string
}

type rolloutEventView struct {
	Sequence     uint64
	BundleID     string
	TargetSystem string
	Outcome      string
	Reason       string
	Tone         string
}

// NewDashboardHandler builds the HTTP handler serving /, /api/status, and /healthz.
// Hub state is reloaded from statePath on every request so CLI updates appear on refresh.
func NewDashboardHandler(statePath string, now func() time.Time) http.Handler {
	if now == nil {
		now = time.Now
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", handleHealthz)
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		handleAPIStatus(w, r, statePath)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		handleDashboard(w, r, statePath, now)
	})
	return mux
}

func handleHealthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = io.WriteString(w, "ok\n")
	}
}

func handleAPIStatus(w http.ResponseWriter, r *http.Request, statePath string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	st, err := LoadState(statePath)
	if err != nil {
		http.Error(w, fmt.Sprintf("load hub state: %v", err), http.StatusInternalServerError)
		return
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		http.Error(w, fmt.Sprintf("marshal hub state: %v", err), http.StatusInternalServerError)
		return
	}
	data = append(data, '\n')
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func handleDashboard(w http.ResponseWriter, r *http.Request, statePath string, now func() time.Time) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	st, err := LoadState(statePath)
	if err != nil {
		http.Error(w, fmt.Sprintf("load hub state: %v", err), http.StatusInternalServerError)
		return
	}
	view := buildDashboardData(statePath, st, now())
	var buf bytes.Buffer
	if err := dashboardTmpl.Execute(&buf, view); err != nil {
		http.Error(w, fmt.Sprintf("render dashboard: %v", err), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func buildDashboardData(statePath string, st *HubState, now time.Time) dashboardData {
	siteIDs := make([]string, 0, len(st.Sites))
	for id := range st.Sites {
		siteIDs = append(siteIDs, id)
	}
	slices.Sort(siteIDs)

	data := dashboardData{
		StatePath:  statePath,
		RenderedAt: now.UTC().Format(time.RFC3339),
		Sites:      make([]siteView, 0, len(siteIDs)),
	}
	for _, id := range siteIDs {
		sv := buildSiteView(st.Sites[id])
		data.Sites = append(data.Sites, sv)
		accumulateSummary(&data.Summary, sv)
	}
	return data
}

func accumulateSummary(sum *fleetSummary, sv siteView) {
	sum.TotalSites++
	sum.PendingBundles += len(sv.PendingBundles)
	if sv.SyncStatus == "in_sync" {
		sum.InSync++
	}
	if sv.SyncStatus == "rolled_back" {
		sum.RolledBack++
	}
	if sv.Actual != nil && sv.Actual.Health.Healthy {
		sum.Healthy++
	}
}

func buildSiteView(site *SiteState) siteView {
	syncStatus := SiteSyncStatus(site)
	syncLabel, syncTone := syncBadge(syncStatus)
	sv := siteView{
		SiteID:         site.SiteID,
		SyncStatus:     syncStatus,
		SyncLabel:      syncLabel,
		SyncTone:       syncTone,
		HealthLabel:    "No contact",
		HealthTone:     "muted",
		LastContactSeq: "never",
		LastContactAt:  "—",
		Desired:        site.Desired,
		Actual:         site.Actual,
		PendingBundles: site.PendingBundles,
	}
	if site.Actual == nil {
		return sv
	}
	applyActualToView(&sv, site.Actual)
	return sv
}

func applyActualToView(sv *siteView, actual *ActualState) {
	sv.LastContactSeq = fmt.Sprintf("seq %d", actual.LastAppliedSequence)
	if actual.ImportedAt != "" {
		sv.LastContactAt = actual.ImportedAt
	}
	if actual.Health.Healthy {
		sv.HealthLabel = "Healthy"
		sv.HealthTone = "ok"
	} else {
		sv.HealthLabel = "Unhealthy"
		sv.HealthTone = "bad"
	}
	sv.HealthMessage = actual.Health.Message
	sv.EvalResult = actual.EvalResult
	if actual.EvalResult != nil {
		sv.EvalThresholdPercent = int(math.Round(actual.EvalResult.PassThreshold * 100))
	}
	sv.RolloutEvents = reverseRolloutEvents(actual.RolloutEvents)
	sv.AgentLogTail = actual.AgentLogTail
}

func reverseRolloutEvents(events []status.RolloutEvent) []rolloutEventView {
	if len(events) == 0 {
		return nil
	}
	out := make([]rolloutEventView, 0, len(events))
	for i := len(events) - 1; i >= 0; i-- {
		ev := events[i]
		out = append(out, rolloutEventView{
			Sequence:     ev.Sequence,
			BundleID:     ev.BundleID,
			TargetSystem: ev.TargetSystem,
			Outcome:      ev.Outcome,
			Reason:       ev.Reason,
			Tone:         outcomeTone(ev.Outcome),
		})
	}
	return out
}

func syncBadge(syncStatus string) (string, string) {
	switch syncStatus {
	case "in_sync":
		return "In Sync", "ok"
	case "rolled_back":
		return "Rolled Back", "bad"
	case "failed":
		return "Failed", "bad"
	case "unhealthy":
		return "Unhealthy", "bad"
	case "pending":
		return "Pending", "warn"
	case "drifted":
		return "Drifted", "warn"
	case "reported":
		return "Reported", "muted"
	default:
		return "Unknown", "muted"
	}
}

func outcomeTone(outcome string) string {
	switch outcome {
	case "applied":
		return "ok"
	case "rolled_back", "rollback_failed", "failed", "rejected":
		return "bad"
	default:
		return "warn"
	}
}

// Serve runs the hub dashboard HTTP server until ctx is cancelled or a termination signal arrives.
func Serve(ctx context.Context, opts ServeOptions) error {
	addr := opts.ListenAddr
	if addr == "" {
		addr = defaultListenAddr
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	return serveListener(ctx, ln, opts)
}

func serveListener(ctx context.Context, ln net.Listener, opts ServeOptions) error {
	sigCtx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := &http.Server{
		Handler:           NewDashboardHandler(opts.StatePath, opts.Now),
		ReadHeaderTimeout: serverReadHeaderTimeout,
	}
	if opts.Stdout != nil {
		fmt.Fprintf(opts.Stdout, "miro serve: listening on http://%s\n", ln.Addr().String())
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ln)
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-sigCtx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), serverShutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown server: %w", err)
		}
		if err := <-errCh; err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
