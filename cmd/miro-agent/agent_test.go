package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/3nd3r1/miro/internal/bundle"
	"github.com/3nd3r1/miro/internal/eval"
	"github.com/3nd3r1/miro/internal/status"
)

type fakeRunner struct {
	calls [][]string
	fn    func(name string, args []string) (string, error)
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	call := append([]string{name}, args...)
	f.calls = append(f.calls, call)
	if f.fn != nil {
		return f.fn(name, args)
	}
	return "", nil
}

type fakeHealth struct {
	errs  []error
	calls int
}

func (f *fakeHealth) Check(_ context.Context, _ string) error {
	idx := f.calls
	f.calls++
	if idx < len(f.errs) {
		return f.errs[idx]
	}
	return nil
}

type agentTestKeys struct {
	hubPub      ed25519.PublicKey
	hubPriv     ed25519.PrivateKey
	hubPubPath  string
	sitePub     ed25519.PublicKey
	sitePriv    ed25519.PrivateKey
	siteKeyPath string
	roguePriv   ed25519.PrivateKey
}

func generateAgentTestKeys(t *testing.T, dir string) agentTestKeys {
	t.Helper()
	hubPub, hubPriv, err := bundle.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	sitePub, sitePriv, err := bundle.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	_, roguePriv, err := bundle.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	keysDir := filepath.Join(dir, "keys")
	hubPubPath := filepath.Join(keysDir, "hub.pub")
	siteKeyPath := filepath.Join(keysDir, "site-a.key")
	if err := bundle.WritePublicKey(hubPubPath, hubPub); err != nil {
		t.Fatal(err)
	}
	if err := bundle.WritePrivateKey(siteKeyPath, sitePriv); err != nil {
		t.Fatal(err)
	}

	return agentTestKeys{
		hubPub:      hubPub,
		hubPriv:     hubPriv,
		hubPubPath:  hubPubPath,
		sitePub:     sitePub,
		sitePriv:    sitePriv,
		siteKeyPath: siteKeyPath,
		roguePriv:   roguePriv,
	}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func writeTestBundle(
	t *testing.T,
	dir, siteID string,
	seq uint64,
	targetSystem string,
	modelData []byte,
	signKey ed25519.PrivateKey,
) string {
	t.Helper()
	modelSum := sha256Hex(modelData)

	modelPath := filepath.Join(dir, bundle.ModelsDir, modelSum)
	if err := os.MkdirAll(filepath.Dir(modelPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(modelPath, modelData, 0o644); err != nil {
		t.Fatal(err)
	}

	cacheDir := filepath.Join(dir, bundle.CacheDir)
	if err := os.MkdirAll(filepath.Join(cacheDir, "nar"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cacheDir, "nix-cache-info"), []byte("StoreDir: /nix/store\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cacheDir, "nar", "closure.nar"), []byte("closure-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	cacheFiles, err := bundle.ScanCacheDir(cacheDir)
	if err != nil {
		t.Fatal(err)
	}

	m := &bundle.Manifest{
		BundleID:     fmt.Sprintf("%s-seq-%d", siteID, seq),
		SiteID:       siteID,
		Sequence:     seq,
		TargetSystem: targetSystem,
		Models: []bundle.ModelArtifact{
			{Name: "tiny.gguf", SHA256: modelSum, Size: int64(len(modelData))},
		},
		CacheFiles: cacheFiles,
	}
	if signKey != nil {
		if err := bundle.WriteSignedManifest(dir, m, signKey); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := bundle.WriteManifest(filepath.Join(dir, bundle.ManifestFile), m); err != nil {
			t.Fatal(err)
		}
	}
	return modelSum
}

func setupProfileSymlink(t *testing.T, profileDir, targetSystem string, gen int) {
	t.Helper()
	if err := os.MkdirAll(targetSystem, 0o755); err != nil {
		t.Fatal(err)
	}
	genLink := filepath.Join(profileDir, fmt.Sprintf("system-%d-link", gen))
	_ = os.Remove(genLink)
	if err := os.Symlink(targetSystem, genLink); err != nil {
		t.Fatal(err)
	}
	profilePath := filepath.Join(profileDir, "system")
	_ = os.Remove(profilePath)
	if err := os.Symlink(filepath.Base(genLink), profilePath); err != nil {
		t.Fatal(err)
	}
}

func TestAgentPartialDeferralThenApplyAndIdempotentRerun(t *testing.T) {
	tmp := t.TempDir()
	keys := generateAgentTestKeys(t, tmp)
	inboundDir := filepath.Join(tmp, "inbound")
	statusOutDir := filepath.Join(tmp, "status-out")
	statePath := filepath.Join(tmp, "agent-state.json")
	modelsDir := filepath.Join(tmp, "models")
	profileDir := filepath.Join(tmp, "profiles")
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		t.Fatal(err)
	}

	targetSystem := filepath.Join(tmp, "nix-store-sys-v2")
	bundleDir := filepath.Join(inboundDir, "site-a-seq-1")
	modelBytes := []byte("gguf-weights-payload-v2")
	modelSum := writeTestBundle(t, bundleDir, "site-a", 1, targetSystem, modelBytes, keys.hubPriv)

	// Simulate an incomplete copy by truncating the model file in the inbound bundle.
	modelInBundle := filepath.Join(bundleDir, bundle.ModelsDir, modelSum)
	if err := os.WriteFile(modelInBundle, []byte("short"), 0o644); err != nil {
		t.Fatal(err)
	}

	profilePath := filepath.Join(profileDir, "system")
	runner := &fakeRunner{
		fn: func(name string, _ []string) (string, error) {
			if name == "nix-env" {
				setupProfileSymlink(t, profileDir, targetSystem, 2)
			}
			return "", nil
		},
	}
	health := &fakeHealth{errs: []error{errors.New("starting"), nil}}
	var logBuf bytes.Buffer

	agent := &Agent{
		Cfg: Config{
			SiteID:         "site-a",
			InboundDir:     inboundDir,
			StatusOutDir:   statusOutDir,
			StatePath:      statePath,
			ModelsDir:      modelsDir,
			SystemProfile:  profilePath,
			HealthURL:      "http://127.0.0.1:8080/health",
			HealthTimeout:  2 * time.Second,
			HealthInterval: 5 * time.Millisecond,
			InferenceUnit:  "llama-cpp.service",
			HubPubKeyPath:  keys.hubPubPath,
			SiteKeyPath:    keys.siteKeyPath,
		},
		Runner: runner,
		Health: health,
		LogOut: &logBuf,
	}

	// Run 1: partial bundle must be ignored with no commands executed and no state saved.
	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile partial: %v", err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("expected 0 commands on partial bundle, got %v", runner.calls)
	}
	if _, err := os.Stat(statePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no persisted state after partial deferral, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(statusOutDir, status.StatusFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no status file after partial deferral, stat err=%v", err)
	}

	// Complete the copy of the model weights.
	if err := os.WriteFile(modelInBundle, modelBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// Run 2: complete signed bundle should be installed, imported without --no-check-sigs, activated, and reported.
	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile complete: %v", err)
	}
	if len(runner.calls) != 4 {
		t.Fatalf("expected 4 commands (nix copy, nix-env, switch, systemctl), got %d: %v", len(runner.calls), runner.calls)
	}
	if runner.calls[0][0] != "nix" || runner.calls[1][0] != "nix-env" ||
		!strings.HasSuffix(runner.calls[2][0], "switch-to-configuration") ||
		runner.calls[3][0] != "systemctl" {
		t.Fatalf("unexpected command sequence: %v", runner.calls)
	}
	if slices.Contains(runner.calls[0], "--no-check-sigs") {
		t.Fatalf("nix copy must not disable signature checks: %v", runner.calls[0])
	}

	// Verify model was copied atomically into modelsDir/<sha256>.
	gotModelBytes, err := os.ReadFile(filepath.Join(modelsDir, modelSum))
	if err != nil {
		t.Fatalf("read installed model: %v", err)
	}
	if string(gotModelBytes) != string(modelBytes) {
		t.Fatalf("installed model mismatch")
	}

	// Verify signed status bundle was emitted cleanly and validates against sitePub.
	sb, err := status.ReadVerifiedDir(statusOutDir, keys.sitePub)
	if err != nil {
		t.Fatalf("status.ReadVerifiedDir: %v", err)
	}
	if sb.SiteID != "site-a" || sb.LastAppliedSequence != 1 || sb.CurrentGeneration != 2 ||
		sb.CurrentSystem != targetSystem || sb.CurrentModelSHA256 != modelSum || !sb.Health.Healthy {
		t.Fatalf("unexpected status bundle: %+v", sb)
	}
	if len(sb.RolloutEvents) != 1 || sb.RolloutEvents[0].Outcome != "applied" {
		t.Fatalf("unexpected rollout events: %+v", sb.RolloutEvents)
	}
	if len(sb.AgentLogTail) == 0 {
		t.Fatalf("expected non-empty agent log tail")
	}

	// Run 3: re-running with the same applied bundle still in inbound/ must be a no-op.
	callsBefore := len(runner.calls)
	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile rerun: %v", err)
	}
	if len(runner.calls) != callsBefore {
		t.Fatalf("expected idempotent rerun with no new commands, got %v", runner.calls[callsBefore:])
	}
	sbAfter, err := status.ReadVerifiedDir(statusOutDir, keys.sitePub)
	if err != nil {
		t.Fatalf("status.ReadVerifiedDir rerun: %v", err)
	}
	if len(sbAfter.RolloutEvents) != 1 {
		t.Fatalf("expected no replay rejection for already-applied bundle, got %+v", sbAfter.RolloutEvents)
	}
}

func TestAgentSignatureRejectionsReported(t *testing.T) {
	cases := []struct {
		name       string
		setup      func(t *testing.T, dir string, keys agentTestKeys)
		wantReason string
	}{
		{
			name: "unsigned bundle",
			setup: func(t *testing.T, dir string, _ agentTestKeys) {
				writeTestBundle(t, dir, "site-a", 1, "/nix/store/sys-unsigned", []byte("model-u"), nil)
			},
			wantReason: "unsigned payload",
		},
		{
			name: "tampered manifest bad signature",
			setup: func(t *testing.T, dir string, keys agentTestKeys) {
				writeTestBundle(t, dir, "site-a", 1, "/nix/store/sys-tampered", []byte("model-t"), keys.hubPriv)
				p := filepath.Join(dir, bundle.ManifestFile)
				data, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				tampered := bytes.Replace(data, []byte("sys-tampered"), []byte("sys-forged00"), 1)
				if err := os.WriteFile(p, tampered, 0o644); err != nil {
					t.Fatal(err)
				}
			},
			wantReason: "invalid signature",
		},
		{
			name: "unknown hub key",
			setup: func(t *testing.T, dir string, keys agentTestKeys) {
				writeTestBundle(t, dir, "site-a", 1, "/nix/store/sys-rogue", []byte("model-r"), keys.roguePriv)
			},
			wantReason: "unknown signing key",
		},
		{
			name: "wrong site id",
			setup: func(t *testing.T, dir string, keys agentTestKeys) {
				writeTestBundle(t, dir, "site-b", 1, "/nix/store/sys-b", []byte("model-b"), keys.hubPriv)
			},
			wantReason: "site mismatch",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			keys := generateAgentTestKeys(t, tmp)
			inboundDir := filepath.Join(tmp, "inbound")
			statusOutDir := filepath.Join(tmp, "status-out")
			statePath := filepath.Join(tmp, "agent-state.json")
			modelsDir := filepath.Join(tmp, "models")

			tc.setup(t, filepath.Join(inboundDir, "candidate-1"), keys)

			runner := &fakeRunner{}
			agent := &Agent{
				Cfg: Config{
					SiteID:         "site-a",
					InboundDir:     inboundDir,
					StatusOutDir:   statusOutDir,
					StatePath:      statePath,
					ModelsDir:      modelsDir,
					SystemProfile:  filepath.Join(tmp, "missing-profile"),
					HealthURL:      "http://127.0.0.1:8080/health",
					HealthTimeout:  100 * time.Millisecond,
					HealthInterval: 5 * time.Millisecond,
					HubPubKeyPath:  keys.hubPubPath,
					SiteKeyPath:    keys.siteKeyPath,
				},
				Runner: runner,
				Health: &fakeHealth{},
			}

			if err := agent.Reconcile(context.Background()); err != nil {
				t.Fatalf("Reconcile: %v", err)
			}
			if len(runner.calls) != 0 {
				t.Fatalf("expected 0 commands on rejected bundle, got %v", runner.calls)
			}
			if _, err := os.Stat(modelsDir); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("expected no models installed on rejected bundle, stat err=%v", err)
			}

			sb, err := status.ReadVerifiedDir(statusOutDir, keys.sitePub)
			if err != nil {
				t.Fatalf("status.ReadVerifiedDir: %v", err)
			}
			if sb.LastAppliedSequence != 0 {
				t.Fatalf("expected sequence 0, got %d", sb.LastAppliedSequence)
			}
			if len(sb.RolloutEvents) != 1 || sb.RolloutEvents[0].Outcome != "rejected" {
				t.Fatalf("expected 1 rejected event, got %+v", sb.RolloutEvents)
			}
			if !strings.Contains(sb.RolloutEvents[0].Reason, tc.wantReason) {
				t.Fatalf("expected reason containing %q, got %q", tc.wantReason, sb.RolloutEvents[0].Reason)
			}

			// Re-running should not duplicate the same rejection event.
			if err := agent.Reconcile(context.Background()); err != nil {
				t.Fatalf("Reconcile second pass: %v", err)
			}
			sb2, err := status.ReadVerifiedDir(statusOutDir, keys.sitePub)
			if err != nil {
				t.Fatalf("status.ReadVerifiedDir second pass: %v", err)
			}
			if len(sb2.RolloutEvents) != 1 {
				t.Fatalf("expected no duplicate rejection events, got %+v", sb2.RolloutEvents)
			}
		})
	}
}

func TestAgentReplayRejectionReported(t *testing.T) {
	tmp := t.TempDir()
	keys := generateAgentTestKeys(t, tmp)
	inboundDir := filepath.Join(tmp, "inbound")
	statusOutDir := filepath.Join(tmp, "status-out")
	statePath := filepath.Join(tmp, "agent-state.json")
	modelsDir := filepath.Join(tmp, "models")
	profileDir := filepath.Join(tmp, "profiles")
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		t.Fatal(err)
	}

	sysV2 := filepath.Join(tmp, "nix-store-v2")
	sysV1 := filepath.Join(tmp, "nix-store-v1")
	writeTestBundle(t, filepath.Join(inboundDir, "site-a-seq-2"), "site-a", 2, sysV2, []byte("model-v2"), keys.hubPriv)

	runner := &fakeRunner{
		fn: func(name string, _ []string) (string, error) {
			if name == "nix-env" {
				setupProfileSymlink(t, profileDir, sysV2, 2)
			}
			return "", nil
		},
	}
	agent := &Agent{
		Cfg: Config{
			SiteID:         "site-a",
			InboundDir:     inboundDir,
			StatusOutDir:   statusOutDir,
			StatePath:      statePath,
			ModelsDir:      modelsDir,
			SystemProfile:  filepath.Join(profileDir, "system"),
			HealthURL:      "http://127.0.0.1:8080/health",
			HealthTimeout:  100 * time.Millisecond,
			HealthInterval: 5 * time.Millisecond,
			HubPubKeyPath:  keys.hubPubPath,
			SiteKeyPath:    keys.siteKeyPath,
		},
		Runner: runner,
		Health: &fakeHealth{},
	}

	// Apply seq=2 first.
	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile seq=2: %v", err)
	}
	callsAfterApply := len(runner.calls)

	// Drop an older seq=1 bundle alongside seq=2 (replay attack).
	writeTestBundle(t, filepath.Join(inboundDir, "site-a-seq-1"), "site-a", 1, sysV1, []byte("model-v1"), keys.hubPriv)

	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile replay: %v", err)
	}
	if len(runner.calls) != callsAfterApply {
		t.Fatalf("expected 0 new commands on replayed bundle, got %v", runner.calls[callsAfterApply:])
	}

	sb, err := status.ReadVerifiedDir(statusOutDir, keys.sitePub)
	if err != nil {
		t.Fatalf("status.ReadVerifiedDir: %v", err)
	}
	if sb.LastAppliedSequence != 2 || sb.CurrentSystem != sysV2 {
		t.Fatalf("replayed bundle mutated state: %+v", sb)
	}
	if len(sb.RolloutEvents) != 2 {
		t.Fatalf("expected 2 events (applied + rejected), got %+v", sb.RolloutEvents)
	}
	ev := sb.RolloutEvents[1]
	if ev.Outcome != "rejected" || ev.Sequence != 1 || !strings.Contains(ev.Reason, "replayed or stale sequence") {
		t.Fatalf("unexpected replay rejection event: %+v", ev)
	}
}

func TestAgentCLIReconcileFlatInbound(t *testing.T) {
	tmp := t.TempDir()
	keys := generateAgentTestKeys(t, tmp)
	inboundDir := filepath.Join(tmp, "inbound")
	statusOutDir := filepath.Join(tmp, "status-out")
	statePath := filepath.Join(tmp, "state.json")
	modelsDir := filepath.Join(tmp, "models")
	profileDir := filepath.Join(tmp, "profiles")
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		t.Fatal(err)
	}

	targetSystem := filepath.Join(tmp, "nix-store-flat-v1")
	writeTestBundle(t, inboundDir, "site-a", 1, targetSystem, []byte("flat-model"), keys.hubPriv)

	runner := &fakeRunner{
		fn: func(name string, _ []string) (string, error) {
			if name == "nix-env" {
				setupProfileSymlink(t, profileDir, targetSystem, 1)
			}
			return "", nil
		},
	}

	var stdout, stderr bytes.Buffer
	code := runWithDeps(
		context.Background(),
		[]string{
			"reconcile",
			"--site", "site-a",
			"--inbound", inboundDir,
			"--status-out", statusOutDir,
			"--state", statePath,
			"--models-dir", modelsDir,
			"--system-profile", filepath.Join(profileDir, "system"),
			"--health-timeout", "50ms",
			"--health-interval", "5ms",
			"--inference-unit", "",
			"--hub-pub-key", keys.hubPubPath,
			"--site-key", keys.siteKeyPath,
		},
		runner,
		&fakeHealth{},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf("reconcile CLI failed (%d): %s", code, stderr.String())
	}

	sb, err := status.ReadVerifiedDir(statusOutDir, keys.sitePub)
	if err != nil {
		t.Fatalf("status.ReadVerifiedDir: %v", err)
	}
	if sb.LastAppliedSequence != 1 || sb.CurrentSystem != targetSystem || !sb.Health.Healthy {
		t.Fatalf("unexpected flat status: %+v", sb)
	}
}

func TestAgentPersistsPendingRolloutBeforeActivationAndFallsBackToCurrentSystem(t *testing.T) {
	tmp := t.TempDir()
	keys := generateAgentTestKeys(t, tmp)
	inboundDir := filepath.Join(tmp, "inbound")
	statusOutDir := filepath.Join(tmp, "status-out")
	statePath := filepath.Join(tmp, "agent-state.json")
	modelsDir := filepath.Join(tmp, "models")
	profileDir := filepath.Join(tmp, "profiles")
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		t.Fatal(err)
	}

	sysV1 := filepath.Join(tmp, "nix-store-sys-v1")
	sysV2 := filepath.Join(tmp, "nix-store-sys-v2")
	if err := os.MkdirAll(sysV1, 0o755); err != nil {
		t.Fatal(err)
	}
	currentSystemLink := filepath.Join(tmp, "run-current-system")
	if err := os.Symlink(sysV1, currentSystemLink); err != nil {
		t.Fatal(err)
	}

	modelSum := writeTestBundle(
		t,
		filepath.Join(inboundDir, "site-a-seq-1"),
		"site-a",
		1,
		sysV2,
		[]byte("model-v2"),
		keys.hubPriv,
	)

	var persistedBeforeActivation *PendingRollout
	runner := &fakeRunner{
		fn: func(name string, _ []string) (string, error) {
			if name == "nix-env" {
				st, err := LoadAgentState(statePath, "site-a")
				if err != nil {
					return "", err
				}
				persistedBeforeActivation = st.PendingRollout
				setupProfileSymlink(t, profileDir, sysV2, 1)
			}
			return "", nil
		},
	}

	agent := &Agent{
		Cfg: Config{
			SiteID:            "site-a",
			InboundDir:        inboundDir,
			StatusOutDir:      statusOutDir,
			StatePath:         statePath,
			ModelsDir:         modelsDir,
			SystemProfile:     filepath.Join(profileDir, "system"),
			CurrentSystemLink: currentSystemLink,
			HealthURL:         "http://127.0.0.1:8080/health",
			HealthTimeout:     100 * time.Millisecond,
			HealthInterval:    5 * time.Millisecond,
			HubPubKeyPath:     keys.hubPubPath,
			SiteKeyPath:       keys.siteKeyPath,
		},
		Runner: runner,
		Health: &fakeHealth{},
	}

	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if persistedBeforeActivation == nil {
		t.Fatalf("expected PendingRollout to be persisted to disk before activation")
	}
	if persistedBeforeActivation.PreviousSystem != sysV1 ||
		persistedBeforeActivation.PreviousGeneration != 0 ||
		persistedBeforeActivation.TargetSystem != sysV2 ||
		persistedBeforeActivation.Sequence != 1 ||
		persistedBeforeActivation.BundleID != "site-a-seq-1" ||
		persistedBeforeActivation.TargetModelSHA256 != modelSum {
		t.Fatalf("unexpected persisted PendingRollout: %+v", persistedBeforeActivation)
	}

	afterSt, err := LoadAgentState(statePath, "site-a")
	if err != nil {
		t.Fatalf("LoadAgentState after: %v", err)
	}
	if afterSt.PendingRollout != nil {
		t.Fatalf("expected PendingRollout to be cleared after commit, got %+v", afterSt.PendingRollout)
	}
}

func TestAgentCrashRecoveryCommitsHealthyPendingRollout(t *testing.T) {
	tmp := t.TempDir()
	keys := generateAgentTestKeys(t, tmp)
	inboundDir := filepath.Join(tmp, "inbound")
	statusOutDir := filepath.Join(tmp, "status-out")
	statePath := filepath.Join(tmp, "agent-state.json")
	profileDir := filepath.Join(tmp, "profiles")
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		t.Fatal(err)
	}

	sysV1 := filepath.Join(tmp, "nix-store-sys-v1")
	sysV2 := filepath.Join(tmp, "nix-store-sys-v2")
	setupProfileSymlink(t, profileDir, sysV2, 2)

	preState := &AgentState{
		SiteID:              "site-a",
		LastAppliedSequence: 1,
		CurrentSystem:       sysV1,
		CurrentGeneration:   1,
		CurrentModelSHA256:  "model-v1-sha",
		PendingRollout: &PendingRollout{
			CandidateKey:        "site-a-seq-2",
			BundleID:            "site-a-seq-2",
			Sequence:            2,
			TargetSystem:        sysV2,
			TargetModelSHA256:   "model-v2-sha",
			PreviousSystem:      sysV1,
			PreviousGeneration:  1,
			PreviousModelSHA256: "model-v1-sha",
		},
	}
	if err := SaveAgentState(statePath, preState); err != nil {
		t.Fatal(err)
	}

	runner := &fakeRunner{}
	agent := &Agent{
		Cfg: Config{
			SiteID:         "site-a",
			InboundDir:     inboundDir,
			StatusOutDir:   statusOutDir,
			StatePath:      statePath,
			ModelsDir:      filepath.Join(tmp, "models"),
			SystemProfile:  filepath.Join(profileDir, "system"),
			HealthURL:      "http://127.0.0.1:8080/health",
			HealthTimeout:  100 * time.Millisecond,
			HealthInterval: 5 * time.Millisecond,
			HubPubKeyPath:  keys.hubPubPath,
			SiteKeyPath:    keys.siteKeyPath,
		},
		Runner: runner,
		Health: &fakeHealth{},
	}

	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile recovery commit: %v", err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("expected no activation commands on healthy crash recovery, got %v", runner.calls)
	}

	st, err := LoadAgentState(statePath, "site-a")
	if err != nil {
		t.Fatal(err)
	}
	if st.PendingRollout != nil || st.LastAppliedSequence != 2 || st.CurrentSystem != sysV2 ||
		st.CurrentGeneration != 2 || st.CurrentModelSHA256 != "model-v2-sha" {
		t.Fatalf("unexpected state after crash recovery commit: %+v", st)
	}

	sb, err := status.ReadVerifiedDir(statusOutDir, keys.sitePub)
	if err != nil {
		t.Fatalf("status.ReadVerifiedDir: %v", err)
	}
	if sb.LastAppliedSequence != 2 || !sb.Health.Healthy ||
		len(sb.RolloutEvents) != 1 || sb.RolloutEvents[0].Outcome != "applied" {
		t.Fatalf("unexpected status after crash recovery commit: %+v", sb)
	}
}

func TestAgentCrashRecoveryRollsBackUnhealthyPendingRollout(t *testing.T) {
	tmp := t.TempDir()
	keys := generateAgentTestKeys(t, tmp)
	inboundDir := filepath.Join(tmp, "inbound")
	statusOutDir := filepath.Join(tmp, "status-out")
	statePath := filepath.Join(tmp, "agent-state.json")
	profileDir := filepath.Join(tmp, "profiles")
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		t.Fatal(err)
	}

	sysV1 := filepath.Join(tmp, "nix-store-sys-v1")
	sysV2 := filepath.Join(tmp, "nix-store-sys-v2")
	setupProfileSymlink(t, profileDir, sysV2, 2)
	writeTestBundle(t, filepath.Join(inboundDir, "site-a-seq-2"), "site-a", 2, sysV2, []byte("model-v2"), keys.hubPriv)

	preState := &AgentState{
		SiteID:              "site-a",
		LastAppliedSequence: 1,
		CurrentSystem:       sysV1,
		CurrentGeneration:   1,
		CurrentModelSHA256:  "model-v1-sha",
		PendingRollout: &PendingRollout{
			CandidateKey:        "site-a-seq-2",
			BundleID:            "site-a-seq-2",
			Sequence:            2,
			TargetSystem:        sysV2,
			TargetModelSHA256:   "model-v2-sha",
			PreviousSystem:      sysV1,
			PreviousGeneration:  1,
			PreviousModelSHA256: "model-v1-sha",
		},
	}
	if err := SaveAgentState(statePath, preState); err != nil {
		t.Fatal(err)
	}

	rolledBack := false
	runner := &fakeRunner{
		fn: func(name string, args []string) (string, error) {
			if name == "nix-env" && slices.Contains(args, sysV1) {
				setupProfileSymlink(t, profileDir, sysV1, 3)
				rolledBack = true
			}
			return "", nil
		},
	}
	health := &funcHealth{
		fn: func() error {
			if !rolledBack {
				return errors.New("broken v2 inference")
			}
			return nil
		},
	}

	agent := &Agent{
		Cfg: Config{
			SiteID:         "site-a",
			InboundDir:     inboundDir,
			StatusOutDir:   statusOutDir,
			StatePath:      statePath,
			ModelsDir:      filepath.Join(tmp, "models"),
			SystemProfile:  filepath.Join(profileDir, "system"),
			HealthURL:      "http://127.0.0.1:8080/health",
			HealthTimeout:  30 * time.Millisecond,
			HealthInterval: 5 * time.Millisecond,
			InferenceUnit:  "llama-cpp.service",
			HubPubKeyPath:  keys.hubPubPath,
			SiteKeyPath:    keys.siteKeyPath,
		},
		Runner: runner,
		Health: health,
	}

	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile recovery rollback: %v", err)
	}
	if !rolledBack {
		t.Fatalf("expected rollback to activate previous system %s, calls=%v", sysV1, runner.calls)
	}
	if len(runner.calls) != 3 {
		t.Fatalf("expected 3 rollback commands (nix-env, switch, systemctl) and no re-apply, got %v", runner.calls)
	}

	st, err := LoadAgentState(statePath, "site-a")
	if err != nil {
		t.Fatal(err)
	}
	if st.PendingRollout != nil || st.LastAppliedSequence != 1 || st.CurrentSystem != sysV1 ||
		st.CurrentModelSHA256 != "model-v1-sha" {
		t.Fatalf("unexpected state after crash recovery rollback: %+v", st)
	}

	sb, err := status.ReadVerifiedDir(statusOutDir, keys.sitePub)
	if err != nil {
		t.Fatalf("status.ReadVerifiedDir: %v", err)
	}
	if sb.LastAppliedSequence != 1 || sb.CurrentSystem != sysV1 || !sb.Health.Healthy {
		t.Fatalf("unexpected status after crash recovery rollback: %+v", sb)
	}
	if len(sb.RolloutEvents) != 1 || sb.RolloutEvents[0].Outcome != "rolled_back" ||
		!strings.Contains(sb.RolloutEvents[0].Reason, "crash recovery health check failed") {
		t.Fatalf("unexpected rollout events: %+v", sb.RolloutEvents)
	}
}

type funcHealth struct {
	fn func() error
}

func (f *funcHealth) Check(_ context.Context, _ string) error {
	return f.fn()
}

func TestAgentHealthFailureRollsBackNoFlapAndAppliesNewerBundle(t *testing.T) {
	tmp := t.TempDir()
	keys := generateAgentTestKeys(t, tmp)
	inboundDir := filepath.Join(tmp, "inbound")
	statusOutDir := filepath.Join(tmp, "status-out")
	statePath := filepath.Join(tmp, "agent-state.json")
	modelsDir := filepath.Join(tmp, "models")
	profileDir := filepath.Join(tmp, "profiles")
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		t.Fatal(err)
	}

	sysV1 := filepath.Join(tmp, "nix-store-sys-v1")
	sysV2 := filepath.Join(tmp, "nix-store-sys-v2-broken")
	sysV3 := filepath.Join(tmp, "nix-store-sys-v3-good")
	modelV1 := writeTestBundle(t, filepath.Join(inboundDir, "site-a-seq-1"), "site-a", 1, sysV1, []byte("model-v1"), keys.hubPriv)

	activeSys := ""
	gen := 0
	runner := &fakeRunner{
		fn: func(name string, args []string) (string, error) {
			if name == "nix-env" && len(args) > 0 {
				activeSys = args[len(args)-1]
				gen++
				setupProfileSymlink(t, profileDir, activeSys, gen)
			}
			return "", nil
		},
	}
	health := &funcHealth{
		fn: func() error {
			if activeSys == sysV2 {
				return errors.New("llama-cpp 503 broken")
			}
			return nil
		},
	}

	agent := &Agent{
		Cfg: Config{
			SiteID:         "site-a",
			InboundDir:     inboundDir,
			StatusOutDir:   statusOutDir,
			StatePath:      statePath,
			ModelsDir:      modelsDir,
			SystemProfile:  filepath.Join(profileDir, "system"),
			HealthURL:      "http://127.0.0.1:8080/health",
			HealthTimeout:  30 * time.Millisecond,
			HealthInterval: 5 * time.Millisecond,
			InferenceUnit:  "llama-cpp.service",
			HubPubKeyPath:  keys.hubPubPath,
			SiteKeyPath:    keys.siteKeyPath,
		},
		Runner: runner,
		Health: health,
	}

	// Step 1: Apply healthy seq=1.
	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile seq=1: %v", err)
	}
	if activeSys != sysV1 {
		t.Fatalf("expected active system %s, got %s", sysV1, activeSys)
	}

	// Step 2: Deliver broken seq=2; health fails and agent must roll back to sysV1.
	writeTestBundle(t, filepath.Join(inboundDir, "site-a-seq-2"), "site-a", 2, sysV2, []byte("model-v2"), keys.hubPriv)
	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile seq=2 rollback: %v", err)
	}
	if activeSys != sysV1 {
		t.Fatalf("expected rollback to %s, got %s", sysV1, activeSys)
	}

	sb, err := status.ReadVerifiedDir(statusOutDir, keys.sitePub)
	if err != nil {
		t.Fatalf("status.ReadVerifiedDir after rollback: %v", err)
	}
	if sb.LastAppliedSequence != 1 || sb.CurrentSystem != sysV1 || sb.CurrentModelSHA256 != modelV1 || !sb.Health.Healthy {
		t.Fatalf("unexpected status after rollback: %+v", sb)
	}
	if len(sb.RolloutEvents) != 2 {
		t.Fatalf("expected 2 rollout events (applied + rolled_back), got %+v", sb.RolloutEvents)
	}
	rbEv := sb.RolloutEvents[1]
	if rbEv.Sequence != 2 || rbEv.Outcome != "rolled_back" || !strings.Contains(rbEv.Reason, "health check failed") {
		t.Fatalf("unexpected rollback event: %+v", rbEv)
	}

	// Step 3: Re-run with failed seq=2 still in inbound/; must not flap.
	callsBeforeRerun := len(runner.calls)
	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile no-flap rerun: %v", err)
	}
	if len(runner.calls) != callsBeforeRerun {
		t.Fatalf("expected 0 commands on no-flap rerun, got %v", runner.calls[callsBeforeRerun:])
	}

	// Step 4: Deliver newer healthy seq=3; must apply normally.
	modelV3 := writeTestBundle(t, filepath.Join(inboundDir, "site-a-seq-3"), "site-a", 3, sysV3, []byte("model-v3"), keys.hubPriv)
	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile seq=3: %v", err)
	}
	if activeSys != sysV3 {
		t.Fatalf("expected active system %s, got %s", sysV3, activeSys)
	}
	sb3, err := status.ReadVerifiedDir(statusOutDir, keys.sitePub)
	if err != nil {
		t.Fatalf("status.ReadVerifiedDir seq=3: %v", err)
	}
	if sb3.LastAppliedSequence != 3 || sb3.CurrentSystem != sysV3 || sb3.CurrentModelSHA256 != modelV3 || !sb3.Health.Healthy {
		t.Fatalf("unexpected status after seq=3: %+v", sb3)
	}
	if len(sb3.RolloutEvents) != 3 || sb3.RolloutEvents[2].Outcome != "applied" {
		t.Fatalf("unexpected rollout events after seq=3: %+v", sb3.RolloutEvents)
	}
}

func TestAgentActivationFailureRollsBackToPreviousSystem(t *testing.T) {
	tmp := t.TempDir()
	keys := generateAgentTestKeys(t, tmp)
	inboundDir := filepath.Join(tmp, "inbound")
	statusOutDir := filepath.Join(tmp, "status-out")
	statePath := filepath.Join(tmp, "agent-state.json")
	modelsDir := filepath.Join(tmp, "models")
	profileDir := filepath.Join(tmp, "profiles")
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		t.Fatal(err)
	}

	sysV1 := filepath.Join(tmp, "nix-store-sys-v1")
	sysV2 := filepath.Join(tmp, "nix-store-sys-v2-bad-switch")
	modelV1 := writeTestBundle(t, filepath.Join(inboundDir, "site-a-seq-1"), "site-a", 1, sysV1, []byte("model-v1"), keys.hubPriv)

	activeSys := ""
	gen := 0
	runner := &fakeRunner{
		fn: func(name string, args []string) (string, error) {
			if name == "nix-env" && len(args) > 0 {
				activeSys = args[len(args)-1]
				gen++
				setupProfileSymlink(t, profileDir, activeSys, gen)
			}
			if strings.HasPrefix(name, sysV2) && strings.HasSuffix(name, "switch-to-configuration") {
				return "", errors.New("unit activation boom")
			}
			return "", nil
		},
	}

	agent := &Agent{
		Cfg: Config{
			SiteID:         "site-a",
			InboundDir:     inboundDir,
			StatusOutDir:   statusOutDir,
			StatePath:      statePath,
			ModelsDir:      modelsDir,
			SystemProfile:  filepath.Join(profileDir, "system"),
			HealthURL:      "http://127.0.0.1:8080/health",
			HealthTimeout:  50 * time.Millisecond,
			HealthInterval: 5 * time.Millisecond,
			InferenceUnit:  "llama-cpp.service",
			HubPubKeyPath:  keys.hubPubPath,
			SiteKeyPath:    keys.siteKeyPath,
		},
		Runner: runner,
		Health: &fakeHealth{},
	}

	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile seq=1: %v", err)
	}

	writeTestBundle(t, filepath.Join(inboundDir, "site-a-seq-2"), "site-a", 2, sysV2, []byte("model-v2"), keys.hubPriv)
	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile seq=2 activation rollback: %v", err)
	}
	if activeSys != sysV1 {
		t.Fatalf("expected rollback to %s, got %s", sysV1, activeSys)
	}

	sb, err := status.ReadVerifiedDir(statusOutDir, keys.sitePub)
	if err != nil {
		t.Fatalf("status.ReadVerifiedDir: %v", err)
	}
	if sb.LastAppliedSequence != 1 || sb.CurrentSystem != sysV1 || sb.CurrentModelSHA256 != modelV1 || !sb.Health.Healthy {
		t.Fatalf("unexpected status after activation rollback: %+v", sb)
	}
	if len(sb.RolloutEvents) != 2 || sb.RolloutEvents[1].Outcome != "rolled_back" ||
		!strings.Contains(sb.RolloutEvents[1].Reason, "activate system") {
		t.Fatalf("unexpected rollout events: %+v", sb.RolloutEvents)
	}
}

func TestAgentRollbackHealthFailureRecordsRollbackFailed(t *testing.T) {
	tmp := t.TempDir()
	keys := generateAgentTestKeys(t, tmp)
	inboundDir := filepath.Join(tmp, "inbound")
	statusOutDir := filepath.Join(tmp, "status-out")
	statePath := filepath.Join(tmp, "agent-state.json")
	modelsDir := filepath.Join(tmp, "models")
	profileDir := filepath.Join(tmp, "profiles")
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		t.Fatal(err)
	}

	sysV1 := filepath.Join(tmp, "nix-store-sys-v1")
	sysV2 := filepath.Join(tmp, "nix-store-sys-v2")
	writeTestBundle(t, filepath.Join(inboundDir, "site-a-seq-1"), "site-a", 1, sysV1, []byte("model-v1"), keys.hubPriv)

	gen := 0
	runner := &fakeRunner{
		fn: func(name string, args []string) (string, error) {
			if name == "nix-env" && len(args) > 0 {
				gen++
				setupProfileSymlink(t, profileDir, args[len(args)-1], gen)
			}
			return "", nil
		},
	}

	failAll := false
	health := &funcHealth{
		fn: func() error {
			if failAll {
				return errors.New("endpoint unreachable")
			}
			return nil
		},
	}

	agent := &Agent{
		Cfg: Config{
			SiteID:         "site-a",
			InboundDir:     inboundDir,
			StatusOutDir:   statusOutDir,
			StatePath:      statePath,
			ModelsDir:      modelsDir,
			SystemProfile:  filepath.Join(profileDir, "system"),
			HealthURL:      "http://127.0.0.1:8080/health",
			HealthTimeout:  25 * time.Millisecond,
			HealthInterval: 5 * time.Millisecond,
			InferenceUnit:  "llama-cpp.service",
			HubPubKeyPath:  keys.hubPubPath,
			SiteKeyPath:    keys.siteKeyPath,
		},
		Runner: runner,
		Health: health,
	}

	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile seq=1: %v", err)
	}

	failAll = true
	writeTestBundle(t, filepath.Join(inboundDir, "site-a-seq-2"), "site-a", 2, sysV2, []byte("model-v2"), keys.hubPriv)
	if err := agent.Reconcile(context.Background()); err == nil {
		t.Fatalf("expected error when rollback recovery health check fails")
	}

	sb, err := status.ReadVerifiedDir(statusOutDir, keys.sitePub)
	if err != nil {
		t.Fatalf("status.ReadVerifiedDir: %v", err)
	}
	if sb.LastAppliedSequence != 1 || sb.CurrentSystem != sysV1 || sb.Health.Healthy {
		t.Fatalf("unexpected status after rollback_failed: %+v", sb)
	}
	if len(sb.RolloutEvents) != 2 || sb.RolloutEvents[1].Outcome != "rollback_failed" ||
		!strings.Contains(sb.RolloutEvents[1].Reason, "rollback health check failed") {
		t.Fatalf("unexpected rollout events: %+v", sb.RolloutEvents)
	}
}

type fakeEvalRunner struct {
	fn    func(suite *eval.Suite) (*eval.Result, error)
	calls int
}

func (f *fakeEvalRunner) Run(_ context.Context, _ string, suite *eval.Suite) (*eval.Result, error) {
	f.calls++
	return f.fn(suite)
}

func writeTestBundleWithEval(
	t *testing.T,
	dir, siteID string,
	seq uint64,
	targetSystem string,
	modelData []byte,
	evalName, evalJSON string,
	signKey ed25519.PrivateKey,
) string {
	t.Helper()
	modelSum := writeTestBundle(t, dir, siteID, seq, targetSystem, modelData, nil)
	evalBytes := []byte(evalJSON)
	evalPath := filepath.Join(dir, bundle.EvalDir, evalName)
	if err := os.MkdirAll(filepath.Dir(evalPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(evalPath, evalBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := bundle.ReadManifest(filepath.Join(dir, bundle.ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	s, err := eval.ReadSuite(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	m.EvalSuite = s.Name
	m.EvalFile = &bundle.FileChecksum{
		Path:   evalName,
		SHA256: sha256Hex(evalBytes),
		Size:   int64(len(evalBytes)),
	}
	if err := bundle.WriteSignedManifest(dir, m, signKey); err != nil {
		t.Fatal(err)
	}
	return modelSum
}

func TestAgentEvalGatePassCommitsAndFailRollsBackNoFlap(t *testing.T) {
	tmp := t.TempDir()
	keys := generateAgentTestKeys(t, tmp)
	inboundDir := filepath.Join(tmp, "inbound")
	statusOutDir := filepath.Join(tmp, "status-out")
	statePath := filepath.Join(tmp, "agent-state.json")
	modelsDir := filepath.Join(tmp, "models")
	profileDir := filepath.Join(tmp, "profiles")
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		t.Fatal(err)
	}

	sysV1 := filepath.Join(tmp, "nix-store-sys-v1")
	sysV2 := filepath.Join(tmp, "nix-store-sys-v2-bad-eval")
	passSuiteJSON := `{"name":"basic-smoke","pass_threshold":1,"cases":[{"name":"c1","prompt":"hi","contains":"hi"}]}`
	failSuiteJSON := `{"name":"failing-gate","pass_threshold":1,"cases":[{"name":"c1","prompt":"hi","contains":"NOPE"}]}`
	modelV1 := writeTestBundleWithEval(
		t, filepath.Join(inboundDir, "site-a-seq-1"), "site-a", 1, sysV1, []byte("model-v1"),
		"basic.json", passSuiteJSON, keys.hubPriv,
	)

	activeSys := ""
	gen := 0
	runner := &fakeRunner{
		fn: func(name string, args []string) (string, error) {
			if name == "nix-env" && len(args) > 0 {
				activeSys = args[len(args)-1]
				gen++
				setupProfileSymlink(t, profileDir, activeSys, gen)
			}
			return "", nil
		},
	}
	evalRunner := &fakeEvalRunner{
		fn: func(suite *eval.Suite) (*eval.Result, error) {
			if suite.Name == "basic-smoke" {
				return &eval.Result{
					Suite:         suite.Name,
					Passed:        true,
					PassedCases:   1,
					TotalCases:    1,
					PassRate:      1.0,
					PassThreshold: 1.0,
				}, nil
			}
			return &eval.Result{
				Suite:         suite.Name,
				Passed:        false,
				PassedCases:   0,
				TotalCases:    1,
				PassRate:      0.0,
				PassThreshold: 1.0,
			}, nil
		},
	}

	agent := &Agent{
		Cfg: Config{
			SiteID:         "site-a",
			InboundDir:     inboundDir,
			StatusOutDir:   statusOutDir,
			StatePath:      statePath,
			ModelsDir:      modelsDir,
			SystemProfile:  filepath.Join(profileDir, "system"),
			HealthURL:      "http://127.0.0.1:8080/health",
			InferenceURL:   "http://127.0.0.1:8080",
			HealthTimeout:  50 * time.Millisecond,
			HealthInterval: 5 * time.Millisecond,
			EvalTimeout:    5 * time.Second,
			InferenceUnit:  "llama-cpp.service",
			HubPubKeyPath:  keys.hubPubPath,
			SiteKeyPath:    keys.siteKeyPath,
		},
		Runner: runner,
		Health: &fakeHealth{},
		Eval:   evalRunner,
	}

	// Step 1: Passing eval commits seq=1.
	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile seq=1: %v", err)
	}
	sb1, err := status.ReadVerifiedDir(statusOutDir, keys.sitePub)
	if err != nil {
		t.Fatal(err)
	}
	if sb1.LastAppliedSequence != 1 || sb1.EvalResult == nil || !sb1.EvalResult.Passed || sb1.EvalResult.Suite != "basic-smoke" {
		t.Fatalf("unexpected status after passing eval: %+v", sb1)
	}

	// Step 2: Failing eval rolls back seq=2 to sysV1 even though health is green.
	writeTestBundleWithEval(
		t, filepath.Join(inboundDir, "site-a-seq-2"), "site-a", 2, sysV2, []byte("model-v2"),
		"failing.json", failSuiteJSON, keys.hubPriv,
	)
	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile seq=2 eval rollback: %v", err)
	}
	if activeSys != sysV1 {
		t.Fatalf("expected rollback to %s, got %s", sysV1, activeSys)
	}
	sb2, err := status.ReadVerifiedDir(statusOutDir, keys.sitePub)
	if err != nil {
		t.Fatal(err)
	}
	if sb2.LastAppliedSequence != 1 || sb2.CurrentSystem != sysV1 || sb2.CurrentModelSHA256 != modelV1 || !sb2.Health.Healthy {
		t.Fatalf("unexpected status after eval rollback: %+v", sb2)
	}
	if sb2.EvalResult == nil || sb2.EvalResult.Passed || sb2.EvalResult.Suite != "failing-gate" {
		t.Fatalf("expected failing eval result in status, got %+v", sb2.EvalResult)
	}
	if len(sb2.RolloutEvents) != 2 || sb2.RolloutEvents[1].Outcome != "rolled_back" ||
		!strings.Contains(sb2.RolloutEvents[1].Reason, "eval gate failed") {
		t.Fatalf("unexpected rollout events after eval rollback: %+v", sb2.RolloutEvents)
	}

	// Step 3: Rerun with eval-failed seq=2 still in inbound/ must not flap.
	callsBefore := len(runner.calls)
	evalCallsBefore := evalRunner.calls
	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile no-flap: %v", err)
	}
	if len(runner.calls) != callsBefore || evalRunner.calls != evalCallsBefore {
		t.Fatalf("expected no-flap rerun, got runner=%v evalCalls=%d", runner.calls[callsBefore:], evalRunner.calls)
	}
}

func TestAgentEvalGateRunnerErrorRollsBack(t *testing.T) {
	tmp := t.TempDir()
	keys := generateAgentTestKeys(t, tmp)
	inboundDir := filepath.Join(tmp, "inbound")
	statusOutDir := filepath.Join(tmp, "status-out")
	statePath := filepath.Join(tmp, "agent-state.json")
	modelsDir := filepath.Join(tmp, "models")
	profileDir := filepath.Join(tmp, "profiles")
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		t.Fatal(err)
	}

	sysV1 := filepath.Join(tmp, "nix-store-sys-v1")
	sysV2 := filepath.Join(tmp, "nix-store-sys-v2-eval-err")
	writeTestBundle(t, filepath.Join(inboundDir, "site-a-seq-1"), "site-a", 1, sysV1, []byte("model-v1"), keys.hubPriv)

	activeSys := ""
	gen := 0
	runner := &fakeRunner{
		fn: func(name string, args []string) (string, error) {
			if name == "nix-env" && len(args) > 0 {
				activeSys = args[len(args)-1]
				gen++
				setupProfileSymlink(t, profileDir, activeSys, gen)
			}
			return "", nil
		},
	}

	agent := &Agent{
		Cfg: Config{
			SiteID:         "site-a",
			InboundDir:     inboundDir,
			StatusOutDir:   statusOutDir,
			StatePath:      statePath,
			ModelsDir:      modelsDir,
			SystemProfile:  filepath.Join(profileDir, "system"),
			HealthURL:      "http://127.0.0.1:8080/health",
			HealthTimeout:  50 * time.Millisecond,
			HealthInterval: 5 * time.Millisecond,
			InferenceUnit:  "llama-cpp.service",
			HubPubKeyPath:  keys.hubPubPath,
			SiteKeyPath:    keys.siteKeyPath,
		},
		Runner: runner,
		Health: &fakeHealth{},
		Eval: &fakeEvalRunner{
			fn: func(_ *eval.Suite) (*eval.Result, error) {
				return nil, errors.New("inference timeout")
			},
		},
	}

	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile seq=1: %v", err)
	}

	suiteJSON := `{"name":"basic-smoke","pass_threshold":1,"cases":[{"name":"c1","prompt":"hi","contains":"hi"}]}`
	writeTestBundleWithEval(
		t, filepath.Join(inboundDir, "site-a-seq-2"), "site-a", 2, sysV2, []byte("model-v2"),
		"basic.json", suiteJSON, keys.hubPriv,
	)
	if err := agent.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile seq=2 eval error rollback: %v", err)
	}
	if activeSys != sysV1 {
		t.Fatalf("expected rollback to %s, got %s", sysV1, activeSys)
	}
	sb, err := status.ReadVerifiedDir(statusOutDir, keys.sitePub)
	if err != nil {
		t.Fatal(err)
	}
	if len(sb.RolloutEvents) != 2 || sb.RolloutEvents[1].Outcome != "rolled_back" ||
		!strings.Contains(sb.RolloutEvents[1].Reason, "eval gate error") {
		t.Fatalf("unexpected rollout events: %+v", sb.RolloutEvents)
	}
}
