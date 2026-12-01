package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/3nd3r1/miro/internal/eval"
	"github.com/3nd3r1/miro/internal/status"
)

func TestDashboardEmptyState(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "missing-state.json")
	fixed := time.Date(2026, 12, 1, 11, 0, 0, 0, time.UTC)
	h := NewDashboardHandler(statePath, func() time.Time { return fixed })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("Content-Type = %q, want text/html", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Miro Fleet Dashboard",
		"No sites tracked yet",
		"2026-12-01T11:00:00Z",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("empty dashboard missing %q", want)
		}
	}
	for _, forbidden := range []string{"http://", "https://", "<script"} {
		if strings.Contains(strings.ToLower(body), forbidden) {
			t.Fatalf("dashboard HTML must be self-contained, found %q", forbidden)
		}
	}
}

func TestDashboardMultiSiteFleetAndAPIStatus(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "fleet.json")
	st := &HubState{
		Sites: map[string]*SiteState{
			"site-c": {
				SiteID:               "site-c",
				LastExportedSequence: 1,
				Desired: &DesiredState{
					Sequence:    1,
					BundleID:    "site-c-seq-0001",
					SystemPath:  "/nix/store/cccc-site-c-v1",
					ModelName:   "qwen2.5-0.5b-instruct-q4_k_m.gguf",
					ModelSHA256: "74a4da8c9fdbcd15bd1f6d01d621410d31c6fc00986f5eb687824e7b93d7a9db",
					ExportedAt:  "2026-12-01T09:00:00Z",
				},
				PendingBundles: []ExportedBundle{
					{
						BundleID:    "site-c-seq-0001",
						Sequence:    1,
						SystemPath:  "/nix/store/cccc-site-c-v1",
						ModelName:   "qwen2.5-0.5b-instruct-q4_k_m.gguf",
						ModelSHA256: "74a4da8c9fdbcd15bd1f6d01d621410d31c6fc00986f5eb687824e7b93d7a9db",
						ExportedAt:  "2026-12-01T09:00:00Z",
					},
				},
			},
			"site-b": {
				SiteID:               "site-b",
				LastExportedSequence: 2,
				Desired: &DesiredState{
					Sequence:    2,
					BundleID:    "site-b-seq-0002",
					SystemPath:  "/nix/store/bbbb-site-b-v2",
					ModelName:   "qwen2.5-0.5b-instruct-q4_k_m.gguf",
					ModelSHA256: "74a4da8c9fdbcd15bd1f6d01d621410d31c6fc00986f5eb687824e7b93d7a9db",
					EvalSuite:   "failing-gate",
					ExportedAt:  "2026-12-01T09:30:00Z",
				},
				Actual: &ActualState{
					LastAppliedSequence: 1,
					CurrentSystem:       "/nix/store/bbbb-site-b-v1",
					CurrentGeneration:   2,
					CurrentModelSHA256:  "48ab3034d0dd401fbc721eb1df3217902fee7dab9078992d66431f09b7750201",
					Health:              status.Health{Healthy: true, Message: "ok"},
					EvalResult: &eval.Result{
						Suite:         "failing-gate",
						Passed:        false,
						PassedCases:   0,
						TotalCases:    1,
						PassRate:      0,
						PassThreshold: 1,
						Cases: []eval.CaseResult{
							{Name: "impossible-case", Passed: false, Output: "4", Reason: "output did not contain \"impossible\""},
						},
					},
					RolloutEvents: []status.RolloutEvent{
						{Sequence: 1, BundleID: "site-b-seq-0001", TargetSystem: "/nix/store/bbbb-site-b-v1", Outcome: "applied"},
						{Sequence: 2, BundleID: "site-b-seq-0002", TargetSystem: "/nix/store/bbbb-site-b-v2", Outcome: "rolled_back", Reason: "eval gate failed: 0/1 passed"},
					},
					AgentLogTail: []string{"eval gate failed", "rolled back to generation 2"},
					ImportedAt:   "2026-12-01T10:15:00Z",
				},
			},
			"site-a": {
				SiteID:               "site-a",
				LastExportedSequence: 2,
				Desired: &DesiredState{
					Sequence:    2,
					BundleID:    "site-a-seq-0002",
					SystemPath:  "/nix/store/aaaa-site-a-v2",
					ModelName:   "qwen2.5-0.5b-instruct-q4_k_m.gguf",
					ModelSHA256: "74a4da8c9fdbcd15bd1f6d01d621410d31c6fc00986f5eb687824e7b93d7a9db",
					EvalSuite:   "basic-smoke",
					ExportedAt:  "2026-12-01T09:10:00Z",
				},
				Actual: &ActualState{
					LastAppliedSequence: 2,
					CurrentSystem:       "/nix/store/aaaa-site-a-v2",
					CurrentGeneration:   3,
					CurrentModelSHA256:  "74a4da8c9fdbcd15bd1f6d01d621410d31c6fc00986f5eb687824e7b93d7a9db",
					Health:              status.Health{Healthy: true, Message: "ok"},
					EvalResult: &eval.Result{
						Suite:         "basic-smoke",
						Passed:        true,
						PassedCases:   2,
						TotalCases:    2,
						PassRate:      1,
						PassThreshold: 1,
					},
					RolloutEvents: []status.RolloutEvent{
						{Sequence: 1, BundleID: "site-a-seq-0001", TargetSystem: "/nix/store/aaaa-site-a-v1", Outcome: "applied"},
						{Sequence: 2, BundleID: "site-a-seq-0002", TargetSystem: "/nix/store/aaaa-site-a-v2", Outcome: "applied"},
						{Sequence: 1, BundleID: "site-a-seq-0001", Outcome: "rejected", Reason: "replayed or stale sequence"},
					},
					ImportedAt: "2026-12-01T10:05:00Z",
				},
			},
		},
	}
	if err := SaveState(statePath, st); err != nil {
		t.Fatal(err)
	}

	h := NewDashboardHandler(statePath, func() time.Time {
		return time.Date(2026, 12, 1, 11, 30, 0, 0, time.UTC)
	})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()

	for _, want := range []string{
		`data-site="site-a"`,
		`data-site="site-b"`,
		`data-site="site-c"`,
		"In Sync",
		"Rolled Back",
		"Pending",
		"Healthy",
		"No contact",
		"/nix/store/aaaa-site-a-v2",
		"/nix/store/bbbb-site-b-v1",
		"/nix/store/bbbb-site-b-v2",
		"/nix/store/cccc-site-c-v1",
		"2026-12-01T10:05:00Z",
		"2026-12-01T10:15:00Z",
		"basic-smoke",
		"failing-gate",
		"impossible-case",
		"eval gate failed: 0/1 passed",
		"replayed or stale sequence",
		"site-c-seq-0001",
		"rolled back to generation 2",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("dashboard HTML missing %q", want)
		}
	}

	// Verify sites are sorted alphabetically.
	idxA := strings.Index(body, `data-site="site-a"`)
	idxB := strings.Index(body, `data-site="site-b"`)
	idxC := strings.Index(body, `data-site="site-c"`)
	if idxA < 0 || idxA >= idxB || idxB >= idxC {
		t.Fatalf("sites not rendered in sorted order: %d, %d, %d", idxA, idxB, idxC)
	}

	// Verify rollout history renders newest event first on site-b (seq 2 rolled_back before seq 1 applied).
	siteBSection := body[idxB:idxC]
	idxRB := strings.Index(siteBSection, "site-b-seq-0002")
	idxApp := strings.Index(siteBSection, "site-b-seq-0001")
	if idxRB < 0 || idxApp < 0 || idxRB >= idxApp {
		t.Fatalf("expected site-b rollout history newest-first: rb=%d applied=%d", idxRB, idxApp)
	}

	// Verify /api/status returns valid HubState JSON.
	apiRec := httptest.NewRecorder()
	h.ServeHTTP(apiRec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if apiRec.Code != http.StatusOK {
		t.Fatalf("GET /api/status status = %d, want 200", apiRec.Code)
	}
	if ct := apiRec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("/api/status Content-Type = %q", ct)
	}
	var decoded HubState
	if err := json.Unmarshal(apiRec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode /api/status JSON: %v", err)
	}
	if len(decoded.Sites) != 3 || decoded.Sites["site-b"].Actual.CurrentGeneration != 2 {
		t.Fatalf("unexpected decoded /api/status: %+v", decoded)
	}
}

func TestDashboardEscapesHTMLAndReloadsLive(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "live.json")
	h := NewDashboardHandler(statePath, nil)

	// First request before state file exists.
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec1.Code != http.StatusOK || !strings.Contains(rec1.Body.String(), "No sites tracked yet") {
		t.Fatalf("unexpected initial response: %d", rec1.Code)
	}

	// Write state containing HTML/XSS payloads.
	xss := `<script>alert("xss")</script>`
	st := &HubState{
		Sites: map[string]*SiteState{
			"site-x": {
				SiteID: "site-x",
				Actual: &ActualState{
					LastAppliedSequence: 1,
					CurrentSystem:       "/nix/store/xxxx-v1",
					CurrentGeneration:   1,
					Health:              status.Health{Healthy: false, Message: xss},
					RolloutEvents: []status.RolloutEvent{
						{Sequence: 1, Outcome: "failed", Reason: xss},
					},
					AgentLogTail: []string{xss},
				},
			},
		},
	}
	if err := SaveState(statePath, st); err != nil {
		t.Fatal(err)
	}

	// Second request on the same handler must observe updated state and escape HTML.
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("GET / after state update = %d, want 200", rec2.Code)
	}
	body := rec2.Body.String()
	if strings.Contains(body, xss) {
		t.Fatalf("raw unescaped script tag appeared in HTML response")
	}
	if !strings.Contains(body, "&lt;script&gt;alert(&#34;xss&#34;)&lt;/script&gt;") {
		t.Fatalf("expected HTML-escaped payload in response")
	}
	if !strings.Contains(body, "site-x") || !strings.Contains(body, "Unhealthy") {
		t.Fatalf("expected reloaded site-x in response")
	}
}

func TestDashboardErrorsMethodsAndHealthz(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "corrupt.json")
	if err := os.WriteFile(statePath, []byte("{not-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := NewDashboardHandler(statePath, nil)

	// /healthz works even when state is corrupt.
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/healthz", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s /healthz status = %d, want 200", method, rec.Code)
		}
	}
	recPostHealth := httptest.NewRecorder()
	h.ServeHTTP(recPostHealth, httptest.NewRequest(http.MethodPost, "/healthz", nil))
	if recPostHealth.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /healthz status = %d, want 405", recPostHealth.Code)
	}

	// Corrupt state returns 500 on / and /api/status.
	for _, path := range []string{"/", "/api/status"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("GET %s on corrupt state = %d, want 500", path, rec.Code)
		}
	}

	// Unknown route returns 404; non-GET returns 405.
	rec404 := httptest.NewRecorder()
	h.ServeHTTP(rec404, httptest.NewRequest(http.MethodGet, "/unknown", nil))
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("GET /unknown status = %d, want 404", rec404.Code)
	}
	for _, path := range []string{"/", "/api/status"} {
		rec405 := httptest.NewRecorder()
		h.ServeHTTP(rec405, httptest.NewRequest(http.MethodPost, path, nil))
		if rec405.Code != http.StatusMethodNotAllowed {
			t.Fatalf("POST %s status = %d, want 405", path, rec405.Code)
		}
	}
}

func TestServeLifecycleAndCLIValidation(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()

	ctx, cancel := context.WithCancel(context.Background())
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- serveListener(ctx, ln, ServeOptions{
			StatePath: statePath,
			Stdout:    &out,
		})
	}()

	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + addr + "/healthz")
	if err != nil {
		cancel()
		t.Fatalf("GET /healthz: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != "ok" {
		cancel()
		t.Fatalf("unexpected /healthz response: %d %q", resp.StatusCode, string(body))
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("serveListener returned error on shutdown: %v", err)
	}
	if !strings.Contains(out.String(), "listening on http://"+addr) {
		t.Fatalf("expected listening banner, got %q", out.String())
	}

	// Extra positional args to `miro serve` should return non-zero.
	var cliOut, cliErr bytes.Buffer
	if code := runWithRunner(context.Background(), []string{"serve", "extra"}, nil, &cliOut, &cliErr); code == 0 {
		t.Fatalf("expected non-zero exit code for invalid serve args")
	}
}
