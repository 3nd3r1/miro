package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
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

type testKeys struct {
	hubPub      ed25519.PublicKey
	hubKeyPath  string
	sitePub     ed25519.PublicKey
	sitePriv    ed25519.PrivateKey
	siteKeyPath string
	siteKeysDir string
	nixKeyPath  string
}

func generateTestKeys(t *testing.T, dir string) testKeys {
	t.Helper()
	keysDir := filepath.Join(dir, "keys")
	hubPub, hubPriv, err := bundle.GenerateKeyPair()
	if err != nil {
		t.Fatalf("generate hub key: %v", err)
	}
	sitePub, sitePriv, err := bundle.GenerateKeyPair()
	if err != nil {
		t.Fatalf("generate site key: %v", err)
	}

	hubKeyPath := filepath.Join(keysDir, "hub.key")
	siteKeyPath := filepath.Join(keysDir, "site-a.pub")
	nixKeyPath := filepath.Join(keysDir, "nix-cache.sec")

	if err := bundle.WritePrivateKey(hubKeyPath, hubPriv); err != nil {
		t.Fatal(err)
	}
	if err := bundle.WritePublicKey(siteKeyPath, sitePub); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nixKeyPath, []byte("miro-test-1:fake-secret-key\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	return testKeys{
		hubPub:      hubPub,
		hubKeyPath:  hubKeyPath,
		sitePub:     sitePub,
		sitePriv:    sitePriv,
		siteKeyPath: siteKeyPath,
		siteKeysDir: keysDir,
		nixKeyPath:  nixKeyPath,
	}
}

func populateFakeCache(t *testing.T, toArg string) {
	t.Helper()
	cachePath := strings.TrimPrefix(toArg, "file://")
	if idx := strings.IndexByte(cachePath, '?'); idx >= 0 {
		cachePath = cachePath[:idx]
	}
	if err := os.MkdirAll(filepath.Join(cachePath, "nar"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cachePath, "nix-cache-info"), []byte("StoreDir: /nix/store\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cachePath, "nar", "test.nar"), []byte("fake-nar-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestStateLoadSaveRoundTrip(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "nested", "state.json")

	st, err := LoadState(statePath)
	if err != nil {
		t.Fatalf("LoadState on missing file: %v", err)
	}
	if len(st.Sites) != 0 {
		t.Fatalf("expected empty sites, got %v", st.Sites)
	}

	site := st.getOrCreateSite("site-a")
	site.LastExportedSequence = 2
	site.Desired = &DesiredState{
		Sequence:   2,
		BundleID:   "site-a-seq-0002",
		SystemPath: "/nix/store/aaaa-nixos-system-site-a",
	}

	if err := SaveState(statePath, st); err != nil {
		t.Fatalf("SaveState: %v", err)
	}
	got, err := LoadState(statePath)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if got.Sites["site-a"].LastExportedSequence != 2 {
		t.Fatalf("unexpected sequence: %+v", got.Sites["site-a"])
	}
}

func TestHubBuildExportImportAndStatus(t *testing.T) {
	tmp := t.TempDir()
	keys := generateTestKeys(t, tmp)
	statePath := filepath.Join(tmp, "hub-state.json")
	modelSrc := filepath.Join(tmp, "tiny.gguf")
	if err := os.WriteFile(modelSrc, []byte("gguf-model-data-v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	wantModelSum, _, err := bundle.HashFile(modelSrc)
	if err != nil {
		t.Fatal(err)
	}

	const sysV1 = "/nix/store/1111-nixos-system-site-a"
	const sysV2 = "/nix/store/2222-nixos-system-site-a"

	var copyDests []string
	runner := &fakeRunner{
		fn: func(_ string, args []string) (string, error) {
			if slicesContains(args, "build") {
				return sysV1 + "\n", nil
			}
			for i, a := range args {
				if a == "--to" && i+1 < len(args) {
					copyDests = append(copyDests, args[i+1])
					populateFakeCache(t, args[i+1])
				}
			}
			return "", nil
		},
	}

	fixedTime := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	hub := &Hub{
		StatePath: statePath,
		Runner:    runner,
		Now:       func() time.Time { return fixedTime },
	}

	// 1. Test Build
	built, err := hub.Build(context.Background(), ".", "site-a")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if built != sysV1 {
		t.Fatalf("Build got %q, want %q", built, sysV1)
	}

	// 2. Test Export (sequence 1, using built system + model + signing keys)
	out1 := filepath.Join(tmp, "bundle-1")
	m1, err := hub.Export(context.Background(), ExportOptions{
		Site:        "site-a",
		OutDir:      out1,
		ModelPath:   modelSrc,
		Compression: "none",
		HubKeyPath:  keys.hubKeyPath,
		NixKeyPath:  keys.nixKeyPath,
	})
	if err != nil {
		t.Fatalf("Export 1: %v", err)
	}
	if m1.Sequence != 1 || m1.BundleID != "site-a-seq-0001" || m1.TargetSystem != sysV1 {
		t.Fatalf("unexpected manifest 1: %+v", m1)
	}
	if _, err := bundle.VerifySigned(out1, "site-a", keys.hubPub); err != nil {
		t.Fatalf("VerifySigned bundle 1: %v", err)
	}
	if len(copyDests) != 1 || !strings.Contains(copyDests[0], "secret-key="+keys.nixKeyPath) {
		t.Fatalf("expected nix copy --to to include secret-key, got %v", copyDests)
	}
	if _, err := os.Stat(filepath.Join(out1, bundle.ModelsDir, wantModelSum)); err != nil {
		t.Fatalf("expected model at models/%s: %v", wantModelSum, err)
	}

	// 3. Test Export (sequence 2, using pre-built --system)
	out2 := filepath.Join(tmp, "bundle-2")
	m2, err := hub.Export(context.Background(), ExportOptions{
		Site:        "site-a",
		OutDir:      out2,
		SystemPath:  sysV2,
		ModelPath:   modelSrc,
		Compression: "none",
		HubKeyPath:  keys.hubKeyPath,
		NixKeyPath:  keys.nixKeyPath,
	})
	if err != nil {
		t.Fatalf("Export 2: %v", err)
	}
	if m2.Sequence != 2 || m2.TargetSystem != sysV2 {
		t.Fatalf("unexpected manifest 2: %+v", m2)
	}
	if _, err := bundle.VerifySigned(out2, "site-a", keys.hubPub); err != nil {
		t.Fatalf("VerifySigned bundle 2: %v", err)
	}

	// Status before import should list both pending bundles and actual: none.
	var beforeBuf bytes.Buffer
	if err := hub.WriteStatus(&beforeBuf, false); err != nil {
		t.Fatalf("WriteStatus before: %v", err)
	}
	beforeStr := beforeBuf.String()
	for _, want := range []string{
		"site: site-a",
		"desired: seq=2 system=" + sysV2,
		"actual:  none",
		"site-a-seq-0001(seq=1), site-a-seq-0002(seq=2)",
	} {
		if !strings.Contains(beforeStr, want) {
			t.Fatalf("status output missing %q:\n%s", want, beforeStr)
		}
	}

	// 4. Import signed status for seq=2 using SiteKeysDir lookup.
	statusDir := filepath.Join(tmp, "status-in")
	sb := &status.Bundle{
		SiteID:              "site-a",
		LastAppliedSequence: 2,
		CurrentSystem:       sysV2,
		CurrentGeneration:   4,
		CurrentModelSHA256:  wantModelSum,
		Health:              status.Health{Healthy: true, Message: "ok"},
	}
	if err := status.WriteSignedDir(statusDir, sb, keys.sitePriv); err != nil {
		t.Fatalf("status.WriteSignedDir: %v", err)
	}
	if _, err := hub.ImportStatus(ImportStatusOptions{
		Path:        statusDir,
		SiteKeysDir: keys.siteKeysDir,
	}); err != nil {
		t.Fatalf("ImportStatus: %v", err)
	}

	// Status after import should show actual seq=2, healthy, pending: none.
	var afterBuf bytes.Buffer
	if err := hub.WriteStatus(&afterBuf, false); err != nil {
		t.Fatalf("WriteStatus after: %v", err)
	}
	afterStr := afterBuf.String()
	for _, want := range []string{
		"actual:  seq=2 gen=4 system=" + sysV2 + " model=" + wantModelSum + " health=healthy (ok)",
		"pending: none",
	} {
		if !strings.Contains(afterStr, want) {
			t.Fatalf("status output missing %q:\n%s", want, afterStr)
		}
	}

	// JSON status output should deserialize into HubState.
	var jsonBuf bytes.Buffer
	if err := hub.WriteStatus(&jsonBuf, true); err != nil {
		t.Fatalf("WriteStatus json: %v", err)
	}
	var decoded HubState
	if err := json.Unmarshal(jsonBuf.Bytes(), &decoded); err != nil {
		t.Fatalf("decode status json: %v", err)
	}
	if decoded.Sites["site-a"].Actual.CurrentGeneration != 4 {
		t.Fatalf("unexpected decoded generation: %+v", decoded.Sites["site-a"].Actual)
	}
}

func TestImportStatusRejectsBadSignaturesWithoutMutatingState(t *testing.T) {
	tmp := t.TempDir()
	keys := generateTestKeys(t, tmp)
	_, roguePriv, err := bundle.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	statePath := filepath.Join(tmp, "hub-state.json")
	hub := &Hub{StatePath: statePath}

	// Seed valid initial state at seq=1.
	validDir := filepath.Join(tmp, "status-valid")
	if err := status.WriteSignedDir(validDir, &status.Bundle{
		SiteID:              "site-a",
		LastAppliedSequence: 1,
		CurrentSystem:       "/nix/store/1111-v1",
		CurrentGeneration:   1,
		Health:              status.Health{Healthy: true, Message: "ok"},
	}, keys.sitePriv); err != nil {
		t.Fatal(err)
	}
	if _, err := hub.ImportStatus(ImportStatusOptions{
		Path:        validDir,
		SiteKeyPath: keys.siteKeyPath,
	}); err != nil {
		t.Fatalf("seed ImportStatus: %v", err)
	}

	assertStateUnchanged := func(t *testing.T) {
		t.Helper()
		st, err := LoadState(statePath)
		if err != nil {
			t.Fatalf("LoadState: %v", err)
		}
		actual := st.Sites["site-a"].Actual
		if actual == nil || actual.LastAppliedSequence != 1 || actual.CurrentSystem != "/nix/store/1111-v1" {
			t.Fatalf("hub state was mutated by rejected status: %+v", actual)
		}
	}

	t.Run("unsigned status rejected", func(t *testing.T) {
		dir := filepath.Join(tmp, "status-unsigned")
		if err := status.WriteDir(dir, &status.Bundle{
			SiteID:              "site-a",
			LastAppliedSequence: 2,
			CurrentSystem:       "/nix/store/2222-forged",
			CurrentGeneration:   2,
			Health:              status.Health{Healthy: true},
		}); err != nil {
			t.Fatal(err)
		}
		_, err := hub.ImportStatus(ImportStatusOptions{Path: dir, SiteKeyPath: keys.siteKeyPath})
		if !errors.Is(err, status.ErrUnsigned) {
			t.Fatalf("expected ErrUnsigned, got %v", err)
		}
		assertStateUnchanged(t)
	})

	t.Run("tampered status rejected", func(t *testing.T) {
		dir := filepath.Join(tmp, "status-tampered")
		if err := status.WriteSignedDir(dir, &status.Bundle{
			SiteID:              "site-a",
			LastAppliedSequence: 2,
			CurrentSystem:       "/nix/store/2222-v2",
			CurrentGeneration:   2,
			Health:              status.Health{Healthy: true, Message: "ok"},
		}, keys.sitePriv); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, status.StatusFile)
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		tampered := bytes.Replace(data, []byte("2222-v2"), []byte("9999-xx"), 1)
		if err := os.WriteFile(p, tampered, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err = hub.ImportStatus(ImportStatusOptions{Path: dir, SiteKeyPath: keys.siteKeyPath})
		if !errors.Is(err, status.ErrInvalidSignature) {
			t.Fatalf("expected ErrInvalidSignature, got %v", err)
		}
		assertStateUnchanged(t)
	})

	t.Run("wrong signing key rejected", func(t *testing.T) {
		dir := filepath.Join(tmp, "status-wrong-key")
		if err := status.WriteSignedDir(dir, &status.Bundle{
			SiteID:              "site-a",
			LastAppliedSequence: 2,
			CurrentSystem:       "/nix/store/2222-rogue",
			CurrentGeneration:   2,
			Health:              status.Health{Healthy: true},
		}, roguePriv); err != nil {
			t.Fatal(err)
		}
		_, err := hub.ImportStatus(ImportStatusOptions{Path: dir, SiteKeysDir: keys.siteKeysDir})
		if !errors.Is(err, status.ErrUnknownKey) {
			t.Fatalf("expected ErrUnknownKey, got %v", err)
		}
		assertStateUnchanged(t)
	})

	t.Run("unknown site in keys dir rejected", func(t *testing.T) {
		dir := filepath.Join(tmp, "status-unknown-site")
		if err := status.WriteSignedDir(dir, &status.Bundle{
			SiteID:              "site-unknown",
			LastAppliedSequence: 1,
			CurrentSystem:       "/nix/store/2222-rogue",
			CurrentGeneration:   1,
			Health:              status.Health{Healthy: true},
		}, roguePriv); err != nil {
			t.Fatal(err)
		}
		_, err := hub.ImportStatus(ImportStatusOptions{Path: dir, SiteKeysDir: keys.siteKeysDir})
		if !errors.Is(err, status.ErrUnknownKey) {
			t.Fatalf("expected ErrUnknownKey, got %v", err)
		}
		assertStateUnchanged(t)
	})
}

func TestCLISubcommands(t *testing.T) {
	tmp := t.TempDir()
	keys := generateTestKeys(t, tmp)
	statePath := filepath.Join(tmp, "state.json")
	outDir := filepath.Join(tmp, "out")

	runner := &fakeRunner{
		fn: func(_ string, args []string) (string, error) {
			if slicesContains(args, "build") {
				return "/nix/store/aaaa-nixos-system-site-a\n", nil
			}
			for i, a := range args {
				if a == "--to" && i+1 < len(args) {
					populateFakeCache(t, args[i+1])
				}
			}
			return "", nil
		},
	}

	var stdout, stderr bytes.Buffer
	if code := runWithRunner(context.Background(), []string{"build", "site-a"}, runner, &stdout, &stderr); code != 0 {
		t.Fatalf("build failed (%d): %s", code, stderr.String())
	}
	if strings.TrimSpace(stdout.String()) != "/nix/store/aaaa-nixos-system-site-a" {
		t.Fatalf("unexpected build output: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code := runWithRunner(
		context.Background(),
		[]string{
			"export",
			"--state", statePath,
			"--system", "/nix/store/aaaa-nixos-system-site-a",
			"--hub-key", keys.hubKeyPath,
			"--nix-key", keys.nixKeyPath,
			"site-a", outDir,
		},
		runner,
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf("export failed (%d): %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "site-a-seq-0001") {
		t.Fatalf("unexpected export output: %q", stdout.String())
	}

	statusDir := filepath.Join(tmp, "status")
	if err := status.WriteSignedDir(statusDir, &status.Bundle{
		SiteID:              "site-a",
		LastAppliedSequence: 1,
		CurrentSystem:       "/nix/store/aaaa-nixos-system-site-a",
		CurrentGeneration:   2,
		Health:              status.Health{Healthy: true},
	}, keys.sitePriv); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := runWithRunner(
		context.Background(),
		[]string{"import-status", "--state", statePath, "--site-key", keys.siteKeyPath, statusDir},
		runner,
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf("import-status failed (%d): %s", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := runWithRunner(context.Background(), []string{"status", "--state", statePath}, runner, &stdout, &stderr); code != 0 {
		t.Fatalf("status failed (%d): %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "health=healthy") {
		t.Fatalf("unexpected status output: %q", stdout.String())
	}
}

func TestHubRunnerErrors(t *testing.T) {
	hub := &Hub{
		StatePath: filepath.Join(t.TempDir(), "state.json"),
		Runner: &fakeRunner{
			fn: func(_ string, _ []string) (string, error) {
				return "", errors.New("nix boom")
			},
		},
	}
	if _, err := hub.Build(context.Background(), ".", "site-a"); err == nil {
		t.Fatalf("expected error from Build")
	}
	if _, err := hub.ImportStatus(ImportStatusOptions{Path: filepath.Join(t.TempDir(), "missing")}); err == nil {
		t.Fatalf("expected error from ImportStatus without key")
	}
}

func TestDevKeysLoadCleanly(t *testing.T) {
	devDir := filepath.Join("..", "..", "keys", "dev")
	if _, err := os.Stat(devDir); errors.Is(err, os.ErrNotExist) {
		t.Skip("keys/dev not present in isolated build sandbox")
	}
	for _, name := range []string{"hub", "site-a", "site-b", "site-c"} {
		priv, err := bundle.ReadPrivateKey(filepath.Join(devDir, name+".key"))
		if err != nil {
			t.Fatalf("ReadPrivateKey %s: %v", name, err)
		}
		pub, err := bundle.ReadPublicKey(filepath.Join(devDir, name+".pub"))
		if err != nil {
			t.Fatalf("ReadPublicKey %s: %v", name, err)
		}
		sig, err := bundle.SignBytes([]byte("miro-dev-check"), priv)
		if err != nil {
			t.Fatalf("SignBytes %s: %v", name, err)
		}
		if sig.KeyID != bundle.KeyFingerprint(pub) {
			t.Fatalf("%s keypair mismatch: private key does not match public key", name)
		}
	}
}

func slicesContains(items []string, target string) bool {
	for _, it := range items {
		if it == target {
			return true
		}
	}
	return false
}

func TestImportStatusClearsTerminalPendingBundlesAndDisplaysRollbackReason(t *testing.T) {
	tmp := t.TempDir()
	keys := generateTestKeys(t, tmp)
	statePath := filepath.Join(tmp, "hub-state.json")

	runner := &fakeRunner{
		fn: func(_ string, args []string) (string, error) {
			for i, a := range args {
				if a == "--to" && i+1 < len(args) {
					populateFakeCache(t, args[i+1])
				}
			}
			return "", nil
		},
	}
	hub := &Hub{
		StatePath: statePath,
		Runner:    runner,
		Now:       func() time.Time { return time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC) },
	}

	const (
		sysV1 = "/nix/store/1111-v1"
		sysV2 = "/nix/store/2222-v2-broken"
		sysV3 = "/nix/store/3333-v3-failed"
		sysV4 = "/nix/store/4444-v4-rejected"
		sysV5 = "/nix/store/5555-v5-inflight"
	)

	// Export seq 1 and seq 2.
	for i, sys := range []string{sysV1, sysV2} {
		if _, err := hub.Export(context.Background(), ExportOptions{
			Site:        "site-a",
			OutDir:      filepath.Join(tmp, "out", string(rune('a'+i))),
			SystemPath:  sys,
			Compression: "none",
			HubKeyPath:  keys.hubKeyPath,
			NixKeyPath:  keys.nixKeyPath,
		}); err != nil {
			t.Fatalf("Export %d: %v", i+1, err)
		}
	}

	// Import signed rollback report: seq=1 applied, seq=2 rolled_back.
	rbDir := filepath.Join(tmp, "status-rollback")
	rbStatus := &status.Bundle{
		SiteID:              "site-a",
		LastAppliedSequence: 1,
		CurrentSystem:       sysV1,
		CurrentGeneration:   2,
		Health:              status.Health{Healthy: true, Message: "ok"},
		RolloutEvents: []status.RolloutEvent{
			{Sequence: 1, BundleID: "site-a-seq-0001", TargetSystem: sysV1, Outcome: "applied"},
			{
				Sequence:     2,
				BundleID:     "site-a-seq-0002",
				TargetSystem: sysV2,
				Outcome:      "rolled_back",
				Reason:       "health check failed: context deadline exceeded",
			},
		},
	}
	if err := status.WriteSignedDir(rbDir, rbStatus, keys.sitePriv); err != nil {
		t.Fatal(err)
	}
	if _, err := hub.ImportStatus(ImportStatusOptions{
		Path:        rbDir,
		SiteKeysDir: keys.siteKeysDir,
	}); err != nil {
		t.Fatalf("ImportStatus rollback: %v", err)
	}

	var textBuf bytes.Buffer
	if err := hub.WriteStatus(&textBuf, false); err != nil {
		t.Fatalf("WriteStatus text: %v", err)
	}
	textOut := textBuf.String()
	for _, want := range []string{
		"desired: seq=2 system=" + sysV2,
		"actual:  seq=1 gen=2 system=" + sysV1 + " model=- health=healthy (ok)",
		"rollout: seq=2 rolled_back (health check failed: context deadline exceeded)",
		"pending: none",
	} {
		if !strings.Contains(textOut, want) {
			t.Fatalf("status text missing %q:\n%s", want, textOut)
		}
	}

	var jsonBuf bytes.Buffer
	if err := hub.WriteStatus(&jsonBuf, true); err != nil {
		t.Fatalf("WriteStatus json: %v", err)
	}
	var decoded HubState
	if err := json.Unmarshal(jsonBuf.Bytes(), &decoded); err != nil {
		t.Fatalf("unmarshal json status: %v", err)
	}
	site := decoded.Sites["site-a"]
	if len(site.PendingBundles) != 0 {
		t.Fatalf("expected 0 pending bundles after rollback, got %+v", site.PendingBundles)
	}
	if len(site.Actual.RolloutEvents) != 2 || site.Actual.RolloutEvents[1].Outcome != "rolled_back" {
		t.Fatalf("expected full rollout_events in json, got %+v", site.Actual.RolloutEvents)
	}

	// Export seq 3, 4, 5 and verify failed/rejected clear 3 & 4 while keeping 5 pending.
	for i, sys := range []string{sysV3, sysV4, sysV5} {
		if _, err := hub.Export(context.Background(), ExportOptions{
			Site:        "site-a",
			OutDir:      filepath.Join(tmp, "out2", string(rune('a'+i))),
			SystemPath:  sys,
			Compression: "none",
			HubKeyPath:  keys.hubKeyPath,
			NixKeyPath:  keys.nixKeyPath,
		}); err != nil {
			t.Fatalf("Export extra %d: %v", i+3, err)
		}
	}
	termDir := filepath.Join(tmp, "status-terminal")
	termStatus := &status.Bundle{
		SiteID:              "site-a",
		LastAppliedSequence: 1,
		CurrentSystem:       sysV1,
		CurrentGeneration:   2,
		Health:              status.Health{Healthy: true, Message: "ok"},
		RolloutEvents: []status.RolloutEvent{
			{Sequence: 3, BundleID: "site-a-seq-0003", Outcome: "failed", Reason: "import closure failed"},
			{Sequence: 4, BundleID: "site-a-seq-0004", Outcome: "rejected", Reason: "invalid signature"},
		},
	}
	if err := status.WriteSignedDir(termDir, termStatus, keys.sitePriv); err != nil {
		t.Fatal(err)
	}
	if _, err := hub.ImportStatus(ImportStatusOptions{
		Path:        termDir,
		SiteKeysDir: keys.siteKeysDir,
	}); err != nil {
		t.Fatalf("ImportStatus terminal: %v", err)
	}

	st, err := LoadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	pending := st.Sites["site-a"].PendingBundles
	if len(pending) != 1 || pending[0].Sequence != 5 {
		t.Fatalf("expected only seq=5 to remain pending, got %+v", pending)
	}
}

func TestHubExportWithEvalAndStatusDisplay(t *testing.T) {
	tmp := t.TempDir()
	keys := generateTestKeys(t, tmp)
	statePath := filepath.Join(tmp, "hub-state.json")
	evalSrc := filepath.Join(tmp, "basic.json")
	if err := os.WriteFile(evalSrc, []byte(`{"name":"basic-smoke","pass_threshold":1,"cases":[{"name":"c1","prompt":"hi","contains":"hi"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	runner := &fakeRunner{
		fn: func(_ string, args []string) (string, error) {
			for i, a := range args {
				if a == "--to" && i+1 < len(args) {
					populateFakeCache(t, args[i+1])
				}
			}
			return "", nil
		},
	}
	hub := &Hub{
		StatePath: statePath,
		Runner:    runner,
	}

	outDir := filepath.Join(tmp, "bundle-eval")
	m, err := hub.Export(context.Background(), ExportOptions{
		Site:        "site-a",
		OutDir:      outDir,
		SystemPath:  "/nix/store/1111-v1",
		EvalPath:    evalSrc,
		Compression: "none",
		HubKeyPath:  keys.hubKeyPath,
		NixKeyPath:  keys.nixKeyPath,
	})
	if err != nil {
		t.Fatalf("Export with eval: %v", err)
	}
	if m.EvalSuite != "basic-smoke" || m.EvalFile == nil || m.EvalFile.Path != "basic.json" {
		t.Fatalf("unexpected manifest eval metadata: %+v", m)
	}
	if _, err := bundle.VerifySigned(outDir, "site-a", keys.hubPub); err != nil {
		t.Fatalf("VerifySigned with eval: %v", err)
	}

	// Invalid eval suite must fail export.
	badEval := filepath.Join(tmp, "bad.json")
	if err := os.WriteFile(badEval, []byte(`{"name":"bad"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := hub.Export(context.Background(), ExportOptions{
		Site:        "site-a",
		OutDir:      filepath.Join(tmp, "bundle-bad-eval"),
		SystemPath:  "/nix/store/2222-v2",
		EvalPath:    badEval,
		Compression: "none",
		HubKeyPath:  keys.hubKeyPath,
		NixKeyPath:  keys.nixKeyPath,
	}); err == nil {
		t.Fatalf("expected error exporting invalid eval suite")
	}

	// Import status with EvalResult and verify text + JSON output.
	statusDir := filepath.Join(tmp, "status-eval")
	if err := status.WriteSignedDir(statusDir, &status.Bundle{
		SiteID:              "site-a",
		LastAppliedSequence: 1,
		CurrentSystem:       "/nix/store/1111-v1",
		CurrentGeneration:   2,
		Health:              status.Health{Healthy: true, Message: "ok"},
		EvalResult: &eval.Result{
			Suite:         "basic-smoke",
			Passed:        true,
			PassedCases:   2,
			TotalCases:    2,
			PassRate:      1.0,
			PassThreshold: 1.0,
		},
	}, keys.sitePriv); err != nil {
		t.Fatal(err)
	}
	if _, err := hub.ImportStatus(ImportStatusOptions{
		Path:        statusDir,
		SiteKeysDir: keys.siteKeysDir,
	}); err != nil {
		t.Fatalf("ImportStatus: %v", err)
	}

	var textBuf bytes.Buffer
	if err := hub.WriteStatus(&textBuf, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(textBuf.String(), "eval:    basic-smoke passed (2/2, threshold=100%)") {
		t.Fatalf("status text missing eval summary:\n%s", textBuf.String())
	}

	var jsonBuf bytes.Buffer
	if err := hub.WriteStatus(&jsonBuf, true); err != nil {
		t.Fatal(err)
	}
	var decoded HubState
	if err := json.Unmarshal(jsonBuf.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Sites["site-a"].Actual.EvalResult == nil || !decoded.Sites["site-a"].Actual.EvalResult.Passed {
		t.Fatalf("missing eval_result in json status: %+v", decoded.Sites["site-a"].Actual)
	}
}

func TestMultiSiteFleetExportImportAndStatus(t *testing.T) {
	tmp := t.TempDir()
	keys := generateTestKeys(t, tmp)

	// Add distinct ed25519 keys for site-b and site-c in the same siteKeysDir.
	siteBPub, siteBPriv, err := bundle.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	siteCPub, _, err := bundle.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	if err := bundle.WritePublicKey(filepath.Join(keys.siteKeysDir, "site-b.pub"), siteBPub); err != nil {
		t.Fatal(err)
	}
	if err := bundle.WritePublicKey(filepath.Join(keys.siteKeysDir, "site-c.pub"), siteCPub); err != nil {
		t.Fatal(err)
	}

	modelA := filepath.Join(tmp, "qwen.gguf")
	modelB := filepath.Join(tmp, "smollm2.gguf")
	if err := os.WriteFile(modelA, []byte("qwen-weights"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(modelB, []byte("smollm2-weights"), 0o644); err != nil {
		t.Fatal(err)
	}
	sumA, _, err := bundle.HashFile(modelA)
	if err != nil {
		t.Fatal(err)
	}
	sumB, _, err := bundle.HashFile(modelB)
	if err != nil {
		t.Fatal(err)
	}

	basicEval := filepath.Join(tmp, "basic.json")
	if err := os.WriteFile(basicEval, []byte(`{"name":"basic-smoke","pass_threshold":1,"cases":[{"name":"c1","prompt":"hi","contains":"hi"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	failEval := filepath.Join(tmp, "failing.json")
	if err := os.WriteFile(failEval, []byte(`{"name":"failing-gate","pass_threshold":1,"cases":[{"name":"c1","prompt":"hi","contains":"impossible"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	runner := &fakeRunner{
		fn: func(_ string, args []string) (string, error) {
			for i, a := range args {
				if a == "--to" && i+1 < len(args) {
					populateFakeCache(t, args[i+1])
				}
			}
			return "", nil
		},
	}

	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	statePath := filepath.Join(tmp, "fleet-state.json")
	hub := &Hub{
		StatePath: statePath,
		Runner:    runner,
		Now:       func() time.Time { return now },
	}

	const (
		sysA  = "/nix/store/aaaa-nixos-system-site-a"
		sysB1 = "/nix/store/bbbb1-nixos-system-site-b"
		sysB2 = "/nix/store/bbbb2-nixos-system-site-b"
		sysC  = "/nix/store/cccc-nixos-system-site-c"
	)

	// Export site-a (seq 1), site-b (seq 1, seq 2), site-c (seq 1).
	if _, err := hub.Export(context.Background(), ExportOptions{
		Site: "site-a", OutDir: filepath.Join(tmp, "out-a1"), SystemPath: sysA,
		ModelPath: modelA, ModelName: "qwen2.5-0.5b-instruct-q4_k_m.gguf", EvalPath: basicEval,
		Compression: "none", HubKeyPath: keys.hubKeyPath, NixKeyPath: keys.nixKeyPath,
	}); err != nil {
		t.Fatalf("export site-a: %v", err)
	}
	if _, err := hub.Export(context.Background(), ExportOptions{
		Site: "site-b", OutDir: filepath.Join(tmp, "out-b1"), SystemPath: sysB1,
		ModelPath: modelB, ModelName: "smollm2-360m-instruct-q8_0.gguf", EvalPath: basicEval,
		Compression: "none", HubKeyPath: keys.hubKeyPath, NixKeyPath: keys.nixKeyPath,
	}); err != nil {
		t.Fatalf("export site-b seq 1: %v", err)
	}
	if _, err := hub.Export(context.Background(), ExportOptions{
		Site: "site-b", OutDir: filepath.Join(tmp, "out-b2"), SystemPath: sysB2,
		ModelPath: modelA, ModelName: "qwen2.5-0.5b-instruct-q4_k_m.gguf", EvalPath: failEval,
		Compression: "none", HubKeyPath: keys.hubKeyPath, NixKeyPath: keys.nixKeyPath,
	}); err != nil {
		t.Fatalf("export site-b seq 2: %v", err)
	}
	if _, err := hub.Export(context.Background(), ExportOptions{
		Site: "site-c", OutDir: filepath.Join(tmp, "out-c1"), SystemPath: sysC,
		ModelPath: modelA, ModelName: "qwen2.5-0.5b-instruct-q4_k_m.gguf",
		Compression: "none", HubKeyPath: keys.hubKeyPath, NixKeyPath: keys.nixKeyPath,
	}); err != nil {
		t.Fatalf("export site-c: %v", err)
	}

	// Cross-site signature check: site-b status signed by site-a key must be rejected.
	forgedBDir := filepath.Join(tmp, "status-b-wrong-key")
	if err := status.WriteSignedDir(forgedBDir, &status.Bundle{
		SiteID: "site-b", LastAppliedSequence: 1, CurrentSystem: sysB1, CurrentGeneration: 1,
		Health: status.Health{Healthy: true, Message: "ok"},
	}, keys.sitePriv); err != nil {
		t.Fatal(err)
	}
	if _, err := hub.ImportStatus(ImportStatusOptions{Path: forgedBDir, SiteKeysDir: keys.siteKeysDir}); !errors.Is(err, status.ErrUnknownKey) {
		t.Fatalf("expected ErrUnknownKey for cross-site signature, got %v", err)
	}

	// Import valid status for site-a (healthy, eval passed) and site-b (rolled back from seq 2 to seq 1).
	now = now.Add(5 * time.Minute)
	statusADir := filepath.Join(tmp, "status-a")
	if err := status.WriteSignedDir(statusADir, &status.Bundle{
		SiteID: "site-a", LastAppliedSequence: 1, CurrentSystem: sysA, CurrentGeneration: 2,
		CurrentModelSHA256: sumA, Health: status.Health{Healthy: true, Message: "ok"},
		EvalResult: &eval.Result{Suite: "basic-smoke", Passed: true, PassedCases: 2, TotalCases: 2, PassRate: 1, PassThreshold: 1},
		RolloutEvents: []status.RolloutEvent{
			{Sequence: 1, BundleID: "site-a-seq-0001", TargetSystem: sysA, ModelSHA256: sumA, Outcome: "applied"},
		},
	}, keys.sitePriv); err != nil {
		t.Fatal(err)
	}
	if _, err := hub.ImportStatus(ImportStatusOptions{Path: statusADir, SiteKeysDir: keys.siteKeysDir}); err != nil {
		t.Fatalf("import status site-a: %v", err)
	}

	now = now.Add(2 * time.Minute)
	statusBDir := filepath.Join(tmp, "status-b")
	if err := status.WriteSignedDir(statusBDir, &status.Bundle{
		SiteID: "site-b", LastAppliedSequence: 1, CurrentSystem: sysB1, CurrentGeneration: 2,
		CurrentModelSHA256: sumB, Health: status.Health{Healthy: true, Message: "ok"},
		EvalResult: &eval.Result{Suite: "failing-gate", Passed: false, PassedCases: 0, TotalCases: 1, PassRate: 0, PassThreshold: 1},
		RolloutEvents: []status.RolloutEvent{
			{Sequence: 1, BundleID: "site-b-seq-0001", TargetSystem: sysB1, ModelSHA256: sumB, Outcome: "applied"},
			{Sequence: 2, BundleID: "site-b-seq-0002", TargetSystem: sysB2, ModelSHA256: sumA, Outcome: "rolled_back", Reason: "eval gate failed: 0/1 passed"},
		},
	}, siteBPriv); err != nil {
		t.Fatal(err)
	}
	if _, err := hub.ImportStatus(ImportStatusOptions{Path: statusBDir, SiteKeysDir: keys.siteKeysDir}); err != nil {
		t.Fatalf("import status site-b: %v", err)
	}

	// Verify persisted metadata and sync statuses.
	st, err := LoadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if got := SiteSyncStatus(st.Sites["site-a"]); got != "in_sync" {
		t.Fatalf("site-a sync status = %q, want in_sync", got)
	}
	if got := SiteSyncStatus(st.Sites["site-b"]); got != "rolled_back" {
		t.Fatalf("site-b sync status = %q, want rolled_back", got)
	}
	if got := SiteSyncStatus(st.Sites["site-c"]); got != "pending" {
		t.Fatalf("site-c sync status = %q, want pending", got)
	}
	if st.Sites["site-a"].Desired.ModelName != "qwen2.5-0.5b-instruct-q4_k_m.gguf" || st.Sites["site-a"].Desired.EvalSuite != "basic-smoke" {
		t.Fatalf("unexpected site-a desired metadata: %+v", st.Sites["site-a"].Desired)
	}
	if len(st.Sites["site-c"].PendingBundles) != 1 || st.Sites["site-c"].PendingBundles[0].ModelName != "qwen2.5-0.5b-instruct-q4_k_m.gguf" {
		t.Fatalf("unexpected site-c pending metadata: %+v", st.Sites["site-c"].PendingBundles)
	}

	var out bytes.Buffer
	if err := hub.WriteStatus(&out, false); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{
		"site: site-a",
		"desired: seq=1 system=" + sysA + " model=" + sumA + " (qwen2.5-0.5b-instruct-q4_k_m.gguf) eval=basic-smoke",
		"contact: 2026-12-01T10:05:00Z",
		"site: site-b",
		"desired: seq=2 system=" + sysB2 + " model=" + sumA + " (qwen2.5-0.5b-instruct-q4_k_m.gguf) eval=failing-gate",
		"contact: 2026-12-01T10:07:00Z",
		"eval:    failing-gate failed (0/1, threshold=100%)",
		"rollout: seq=2 rolled_back (eval gate failed: 0/1 passed)",
		"site: site-c",
		"actual:  none",
		"pending: site-c-seq-0001(seq=1)",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("multi-site status missing %q:\n%s", want, text)
		}
	}
	// Verify deterministic site ordering.
	idxA := strings.Index(text, "site: site-a")
	idxB := strings.Index(text, "site: site-b")
	idxC := strings.Index(text, "site: site-c")
	if idxA < 0 || idxA >= idxB || idxB >= idxC {
		t.Fatalf("sites not sorted alphabetically: %d, %d, %d", idxA, idxB, idxC)
	}
}

func TestLoadLegacyStateWithoutModelNameOrEvalSuite(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "legacy-state.json")
	legacy := `{
  "sites": {
    "site-a": {
      "site_id": "site-a",
      "last_exported_sequence": 1,
      "desired": {
        "sequence": 1,
        "bundle_id": "site-a-seq-0001",
        "system_path": "/nix/store/1111-v1",
        "model_sha256": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
      },
      "pending_bundles": [
        {
          "bundle_id": "site-a-seq-0001",
          "sequence": 1,
          "system_path": "/nix/store/1111-v1"
        }
      ]
    }
  }
}`
	if err := os.WriteFile(statePath, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := LoadState(statePath)
	if err != nil {
		t.Fatalf("LoadState legacy: %v", err)
	}
	site := st.Sites["site-a"]
	if site == nil || site.Desired == nil || site.Desired.ModelName != "" || site.Desired.EvalSuite != "" {
		t.Fatalf("unexpected legacy desired state: %+v", site)
	}
	if len(site.PendingBundles) != 1 || site.PendingBundles[0].ModelName != "" {
		t.Fatalf("unexpected legacy pending bundles: %+v", site.PendingBundles)
	}
}

func TestSiteSyncStatus(t *testing.T) {
	tests := []struct {
		name string
		site *SiteState
		want string
	}{
		{name: "nil", site: nil, want: "unknown"},
		{name: "empty", site: &SiteState{SiteID: "s"}, want: "unknown"},
		{name: "desired only", site: &SiteState{SiteID: "s", Desired: &DesiredState{Sequence: 1}}, want: "pending"},
		{
			name: "reported healthy without desired",
			site: &SiteState{SiteID: "s", Actual: &ActualState{Health: status.Health{Healthy: true}}},
			want: "reported",
		},
		{
			name: "reported unhealthy without desired",
			site: &SiteState{SiteID: "s", Actual: &ActualState{Health: status.Health{Healthy: false}}},
			want: "unhealthy",
		},
		{
			name: "in sync healthy",
			site: &SiteState{
				SiteID:  "s",
				Desired: &DesiredState{Sequence: 2, SystemPath: "/nix/store/v2"},
				Actual:  &ActualState{LastAppliedSequence: 2, CurrentSystem: "/nix/store/v2", Health: status.Health{Healthy: true}},
			},
			want: "in_sync",
		},
		{
			name: "in sync unhealthy",
			site: &SiteState{
				SiteID:  "s",
				Desired: &DesiredState{Sequence: 2, SystemPath: "/nix/store/v2"},
				Actual:  &ActualState{LastAppliedSequence: 2, CurrentSystem: "/nix/store/v2", Health: status.Health{Healthy: false}},
			},
			want: "unhealthy",
		},
		{
			name: "rolled back desired sequence",
			site: &SiteState{
				SiteID:  "s",
				Desired: &DesiredState{Sequence: 2, SystemPath: "/nix/store/v2"},
				Actual: &ActualState{
					LastAppliedSequence: 1,
					CurrentSystem:       "/nix/store/v1",
					Health:              status.Health{Healthy: true},
					RolloutEvents:       []status.RolloutEvent{{Sequence: 2, Outcome: "rolled_back"}},
				},
			},
			want: "rolled_back",
		},
		{
			name: "failed desired sequence",
			site: &SiteState{
				SiteID:  "s",
				Desired: &DesiredState{Sequence: 2, SystemPath: "/nix/store/v2"},
				Actual: &ActualState{
					LastAppliedSequence: 1,
					CurrentSystem:       "/nix/store/v1",
					Health:              status.Health{Healthy: true},
					RolloutEvents:       []status.RolloutEvent{{Sequence: 2, Outcome: "rejected"}},
				},
			},
			want: "failed",
		},
		{
			name: "pending in-flight bundle",
			site: &SiteState{
				SiteID:         "s",
				Desired:        &DesiredState{Sequence: 2, SystemPath: "/nix/store/v2"},
				Actual:         &ActualState{LastAppliedSequence: 1, CurrentSystem: "/nix/store/v1", Health: status.Health{Healthy: true}},
				PendingBundles: []ExportedBundle{{Sequence: 2, BundleID: "s-seq-0002"}},
			},
			want: "pending",
		},
		{
			name: "drifted without pending or terminal event",
			site: &SiteState{
				SiteID:  "s",
				Desired: &DesiredState{Sequence: 2, SystemPath: "/nix/store/v2"},
				Actual:  &ActualState{LastAppliedSequence: 1, CurrentSystem: "/nix/store/v1", Health: status.Health{Healthy: true}},
			},
			want: "drifted",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := SiteSyncStatus(tc.site); got != tc.want {
				t.Fatalf("SiteSyncStatus() = %q, want %q", got, tc.want)
			}
		})
	}
}
