package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/3nd3r1/miro/internal/bundle"
	"github.com/3nd3r1/miro/internal/eval"
	"github.com/3nd3r1/miro/internal/status"
)

// Runner executes system commands (nix, nix-env, switch-to-configuration, systemctl).
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

// ExecRunner executes commands via os/exec.
type ExecRunner struct{}

// Run executes name with args and captures stdout/stderr.
func (ExecRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, msg)
		}
		return "", fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return strings.TrimSpace(stdout.String()), nil
}

// HealthChecker probes the local inference server health endpoint.
type HealthChecker interface {
	Check(ctx context.Context, url string) error
}

// HTTPHealthChecker checks an HTTP endpoint and expects a 2xx response.
type HTTPHealthChecker struct {
	Client *http.Client
}

// Check performs an HTTP GET against url and succeeds on a 2xx status code.
func (c HTTPHealthChecker) Check(ctx context.Context, url string) error {
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("health endpoint returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// Config configures an offline site agent reconciliation run.
type Config struct {
	SiteID            string
	InboundDir        string
	StatusOutDir      string
	StatePath         string
	ModelsDir         string
	SystemProfile     string
	CurrentSystemLink string
	HealthURL         string
	HealthTimeout     time.Duration
	HealthInterval    time.Duration
	InferenceURL      string
	EvalTimeout       time.Duration
	InferenceUnit     string
	HubPubKeyPath     string
	SiteKeyPath       string
}

// Agent reconciles inbound air-gapped bundles on an offline site.
type Agent struct {
	Cfg    Config
	Runner Runner
	Health HealthChecker
	Eval   eval.Runner
	LogOut io.Writer
}

type verifiedCandidate struct {
	dir      string
	manifest *bundle.Manifest
}

// Reconcile recovers any unfinished rollout, scans InboundDir, ignores incomplete bundles,
// verifies hub signatures, rejects bad or replayed bundles, applies valid unapplied bundles
// in sequence order, checks health, and writes a signed status bundle.
func (a *Agent) Reconcile(ctx context.Context) error {
	hubPub, sitePriv, err := a.loadConfigKeys()
	if err != nil {
		return err
	}

	st, err := LoadAgentState(a.Cfg.StatePath, a.Cfg.SiteID)
	if err != nil {
		return err
	}

	recoveredHealth, recovered, err := a.recoverPendingRollout(ctx, st)
	if err != nil {
		return err
	}

	candidates, err := discoverCandidates(a.Cfg.InboundDir)
	if err != nil {
		return err
	}
	pruned := pruneRemovedCandidates(st, candidates)

	valid, classifiedChanged := a.classifyCandidates(st, candidates, hubPub)
	sortCandidates(valid)

	processedChanged, processedHealth, applyErr := a.processCandidates(ctx, st, valid)
	stateChanged := recovered || classifiedChanged || processedChanged

	if !stateChanged {
		if pruned {
			return SaveAgentState(a.Cfg.StatePath, st)
		}
		return nil
	}

	var health status.Health
	switch {
	case processedHealth != nil:
		health = *processedHealth
	case recovered:
		health = recoveredHealth
	default:
		health = a.waitForHealth(ctx)
	}
	if err := a.persistAndReport(st, health, sitePriv); err != nil {
		return err
	}
	return applyErr
}

func (a *Agent) loadConfigKeys() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	if strings.TrimSpace(a.Cfg.SiteID) == "" {
		return nil, nil, errors.New("site ID is required")
	}
	if strings.TrimSpace(a.Cfg.HubPubKeyPath) == "" {
		return nil, nil, errors.New("hub public key (--hub-pub-key) is required")
	}
	if strings.TrimSpace(a.Cfg.SiteKeyPath) == "" {
		return nil, nil, errors.New("site private key (--site-key) is required")
	}
	hubPub, err := bundle.ReadPublicKey(a.Cfg.HubPubKeyPath)
	if err != nil {
		return nil, nil, fmt.Errorf("load hub public key: %w", err)
	}
	sitePriv, err := bundle.ReadPrivateKey(a.Cfg.SiteKeyPath)
	if err != nil {
		return nil, nil, fmt.Errorf("load site private key: %w", err)
	}
	return hubPub, sitePriv, nil
}

func sortCandidates(valid []verifiedCandidate) {
	slices.SortFunc(valid, func(x, y verifiedCandidate) int {
		switch {
		case x.manifest.Sequence < y.manifest.Sequence:
			return -1
		case x.manifest.Sequence > y.manifest.Sequence:
			return 1
		default:
			return strings.Compare(x.manifest.BundleID, y.manifest.BundleID)
		}
	})
}

func pruneRemovedCandidates(st *AgentState, dirs []string) bool {
	present := make(map[string]struct{}, len(dirs))
	for _, d := range dirs {
		present[filepath.Base(d)] = struct{}{}
	}
	pruned := false
	for _, tracked := range []map[string]string{st.ActiveApplied, st.ReportedRejections, st.FailedBundles} {
		for key := range tracked {
			if _, ok := present[key]; !ok {
				delete(tracked, key)
				pruned = true
			}
		}
	}
	return pruned
}

func (a *Agent) processCandidates(ctx context.Context, st *AgentState, valid []verifiedCandidate) (bool, *status.Health, error) {
	changed := false
	var lastHealth *status.Health
	for _, cand := range valid {
		key := filepath.Base(cand.dir)
		if cand.manifest.Sequence <= st.LastAppliedSequence {
			if st.ActiveApplied[key] == cand.manifest.BundleID {
				continue
			}
			replayErr := fmt.Errorf("replayed or stale sequence %d <= last applied %d",
				cand.manifest.Sequence, st.LastAppliedSequence)
			if a.recordRejection(st, cand.dir, cand.manifest, replayErr) {
				changed = true
			}
			continue
		}
		if st.FailedBundles[key] == cand.manifest.BundleID {
			continue
		}

		changed = true
		h, err := a.applyBundle(ctx, st, cand)
		if h != nil {
			lastHealth = h
		}
		if err != nil {
			return true, lastHealth, err
		}
		if err := SaveAgentState(a.Cfg.StatePath, st); err != nil {
			return true, lastHealth, err
		}
	}
	return changed, lastHealth, nil
}

func (a *Agent) classifyCandidates(st *AgentState, dirs []string, hubPub ed25519.PublicKey) ([]verifiedCandidate, bool) {
	var valid []verifiedCandidate
	changed := false

	for _, dir := range dirs {
		m, err := bundle.VerifySigned(dir, a.Cfg.SiteID, hubPub)
		if err == nil {
			valid = append(valid, verifiedCandidate{dir: dir, manifest: m})
			continue
		}
		if errors.Is(err, bundle.ErrIncomplete) {
			a.logf("deferring incomplete bundle %s: %v", filepath.Base(dir), err)
			continue
		}
		if a.recordRejection(st, dir, nil, err) {
			changed = true
		}
	}
	return valid, changed
}

func (a *Agent) recordRejection(st *AgentState, dir string, verified *bundle.Manifest, verifyErr error) bool {
	key := filepath.Base(dir)
	var seq uint64
	bundleID := key
	if verified != nil {
		seq = verified.Sequence
		bundleID = verified.BundleID
	} else if m, err := bundle.ReadManifest(filepath.Join(dir, bundle.ManifestFile)); err == nil {
		seq = m.Sequence
		bundleID = m.BundleID
	}

	reason := verifyErr.Error()
	dedupVal := bundleID + "|" + reason
	if st.ReportedRejections[key] == dedupVal {
		return false
	}

	st.ReportedRejections[key] = dedupVal
	msg := fmt.Sprintf("rejected bundle %s: %s", bundleID, reason)
	a.logf("%s", msg)
	st.appendLog(msg)
	st.appendEvent(status.RolloutEvent{
		Sequence: seq,
		BundleID: bundleID,
		Outcome:  "rejected",
		Reason:   reason,
	})
	return true
}

func (a *Agent) recoverPendingRollout(ctx context.Context, st *AgentState) (status.Health, bool, error) {
	pr := st.PendingRollout
	if pr == nil {
		return status.Health{}, false, nil
	}

	a.recordLog(st, fmt.Sprintf("recovering unfinished rollout %s (seq=%d)", pr.BundleID, pr.Sequence))
	health := a.waitForHealth(ctx)
	if !health.Healthy {
		reason := fmt.Sprintf("crash recovery health check failed: %s", health.Message)
		recoveryHealth := a.rollbackPendingRollout(ctx, st, pr, reason)
		if err := SaveAgentState(a.Cfg.StatePath, st); err != nil {
			return recoveryHealth, true, err
		}
		return recoveryHealth, true, nil
	}

	if failReason := a.runEvalGate(ctx, st, pr.EvalPath); failReason != "" {
		recoveryHealth := a.rollbackPendingRollout(ctx, st, pr, "crash recovery "+failReason)
		if err := SaveAgentState(a.Cfg.StatePath, st); err != nil {
			return recoveryHealth, true, err
		}
		return recoveryHealth, true, nil
	}

	a.commitPendingRollout(st, pr, "recovered and ")
	if err := SaveAgentState(a.Cfg.StatePath, st); err != nil {
		return health, true, err
	}
	return health, true, nil
}

func (a *Agent) beginPendingRollout(st *AgentState, cand verifiedCandidate, modelSHA string) (*PendingRollout, error) {
	prevSys, prevGen, prevModel := a.capturePreviousKnownGood(st)
	if st.CurrentSystem == "" && prevSys != "" {
		st.CurrentSystem = prevSys
		st.CurrentGeneration = prevGen
	}
	var evalPath string
	if cand.manifest.EvalFile != nil {
		evalPath = filepath.Join(cand.dir, bundle.EvalDir, filepath.FromSlash(cand.manifest.EvalFile.Path))
	}
	pr := &PendingRollout{
		CandidateKey:        filepath.Base(cand.dir),
		BundleID:            cand.manifest.BundleID,
		Sequence:            cand.manifest.Sequence,
		TargetSystem:        cand.manifest.TargetSystem,
		TargetModelSHA256:   modelSHA,
		EvalPath:            evalPath,
		PreviousSystem:      prevSys,
		PreviousGeneration:  prevGen,
		PreviousModelSHA256: prevModel,
	}
	st.PendingRollout = pr
	if err := SaveAgentState(a.Cfg.StatePath, st); err != nil {
		return nil, err
	}
	return pr, nil
}

func (a *Agent) commitPendingRollout(st *AgentState, pr *PendingRollout, logPrefix string) {
	curSys, curGen := inspectSystemProfile(a.Cfg.SystemProfile, pr.TargetSystem)
	st.LastAppliedSequence = pr.Sequence
	st.CurrentSystem = curSys
	st.CurrentGeneration = curGen
	if pr.TargetModelSHA256 != "" {
		st.CurrentModelSHA256 = pr.TargetModelSHA256
	}
	if pr.CandidateKey != "" {
		st.ActiveApplied[pr.CandidateKey] = pr.BundleID
		delete(st.ReportedRejections, pr.CandidateKey)
		delete(st.FailedBundles, pr.CandidateKey)
	}
	st.PendingRollout = nil
	a.recordLog(st, fmt.Sprintf("%sapplied bundle %s (gen=%d)", logPrefix, pr.BundleID, curGen))
	st.appendEvent(status.RolloutEvent{
		Sequence:     pr.Sequence,
		BundleID:     pr.BundleID,
		TargetSystem: pr.TargetSystem,
		ModelSHA256:  pr.TargetModelSHA256,
		Outcome:      "applied",
	})
}

func (a *Agent) rollbackPendingRollout(
	ctx context.Context,
	st *AgentState,
	pr *PendingRollout,
	failureReason string,
) status.Health {
	a.recordLog(st, fmt.Sprintf("rolling back bundle %s (seq=%d): %s", pr.BundleID, pr.Sequence, failureReason))
	if pr.CandidateKey != "" {
		st.FailedBundles[pr.CandidateKey] = pr.BundleID
	}
	st.PendingRollout = nil

	if strings.TrimSpace(pr.PreviousSystem) == "" {
		reason := failureReason + "; no previous system recorded for rollback"
		a.recordRollbackEvent(st, pr, "rollback_failed", reason)
		return status.Health{Healthy: false, Message: "rollback failed: no previous system recorded"}
	}

	if err := a.activateSystem(ctx, pr.PreviousSystem); err != nil {
		reason := fmt.Sprintf("%s; rollback activation failed: %v", failureReason, err)
		a.recordRollbackEvent(st, pr, "rollback_failed", reason)
		return status.Health{Healthy: false, Message: fmt.Sprintf("rollback activation failed: %v", err)}
	}

	curSys, curGen := inspectSystemProfile(a.Cfg.SystemProfile, pr.PreviousSystem)
	if curGen == 0 {
		curGen = pr.PreviousGeneration
	}
	st.CurrentSystem = curSys
	st.CurrentGeneration = curGen
	st.CurrentModelSHA256 = pr.PreviousModelSHA256

	recoveryHealth := a.waitForHealth(ctx)
	if !recoveryHealth.Healthy {
		reason := fmt.Sprintf("%s; rollback health check failed: %s", failureReason, recoveryHealth.Message)
		a.recordRollbackEvent(st, pr, "rollback_failed", reason)
		return recoveryHealth
	}

	a.recordLog(st, fmt.Sprintf("rolled back bundle %s to %s (gen=%d)", pr.BundleID, curSys, curGen))
	a.recordRollbackEvent(st, pr, "rolled_back", failureReason)
	return recoveryHealth
}

func (a *Agent) recordRollbackEvent(st *AgentState, pr *PendingRollout, outcome, reason string) {
	if outcome == "rollback_failed" {
		a.recordLog(st, fmt.Sprintf("rollback failed for bundle %s: %s", pr.BundleID, reason))
	}
	st.appendEvent(status.RolloutEvent{
		Sequence:     pr.Sequence,
		BundleID:     pr.BundleID,
		TargetSystem: pr.TargetSystem,
		ModelSHA256:  pr.TargetModelSHA256,
		Outcome:      outcome,
		Reason:       reason,
	})
}

func (a *Agent) capturePreviousKnownGood(st *AgentState) (string, int, string) {
	if st.CurrentSystem != "" {
		return st.CurrentSystem, st.CurrentGeneration, st.CurrentModelSHA256
	}
	curSys, curGen := a.inspectActiveSystem()
	return curSys, curGen, st.CurrentModelSHA256
}

func (a *Agent) inspectActiveSystem() (string, int) {
	curSys, curGen := inspectSystemProfile(a.Cfg.SystemProfile, "")
	if curSys != "" {
		return curSys, curGen
	}
	return resolveSymlinkPath(a.currentSystemLink()), curGen
}

func (a *Agent) currentSystemLink() string {
	if strings.TrimSpace(a.Cfg.CurrentSystemLink) != "" {
		return a.Cfg.CurrentSystemLink
	}
	return "/run/current-system"
}

func resolveSymlinkPath(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil && resolved != "" {
		return resolved
	}
	if target, err := os.Readlink(path); err == nil && target != "" {
		return target
	}
	return ""
}

func (a *Agent) applyBundle(ctx context.Context, st *AgentState, cand verifiedCandidate) (*status.Health, error) {
	m := cand.manifest
	key := filepath.Base(cand.dir)
	a.recordLog(st, fmt.Sprintf("applying bundle %s (seq=%d system=%s)", m.BundleID, m.Sequence, m.TargetSystem))

	modelSHA, err := a.installModels(cand.dir, m.Models)
	if err != nil {
		st.FailedBundles[key] = m.BundleID
		a.recordFailure(st, m, modelSHA, fmt.Sprintf("install models: %v", err))
		return nil, err
	}

	if err := a.importClosure(ctx, cand.dir, m); err != nil {
		st.FailedBundles[key] = m.BundleID
		a.recordFailure(st, m, modelSHA, fmt.Sprintf("import closure: %v", err))
		return nil, err
	}

	pr, err := a.beginPendingRollout(st, cand, modelSHA)
	if err != nil {
		a.recordFailure(st, m, modelSHA, fmt.Sprintf("persist pending rollout: %v", err))
		return nil, err
	}

	if err := a.activateSystem(ctx, m.TargetSystem); err != nil {
		return a.rollbackAfterFailure(ctx, st, pr, fmt.Sprintf("activate system: %v", err))
	}

	health := a.waitForHealth(ctx)
	if !health.Healthy {
		return a.rollbackAfterFailure(ctx, st, pr, fmt.Sprintf("health check failed: %s", health.Message))
	}

	if failReason := a.runEvalGate(ctx, st, pr.EvalPath); failReason != "" {
		return a.rollbackAfterFailure(ctx, st, pr, failReason)
	}

	a.commitPendingRollout(st, pr, "")
	return &health, nil
}

func (a *Agent) runEvalGate(ctx context.Context, st *AgentState, evalPath string) string {
	if strings.TrimSpace(evalPath) == "" {
		return ""
	}
	suite, err := eval.ReadSuite(evalPath)
	if err != nil {
		return fmt.Sprintf("eval gate load failed: %v", err)
	}
	timeout := a.Cfg.EvalTimeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	evalCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	res, err := a.evalRunner().Run(evalCtx, a.inferenceURL(), suite)
	if err != nil {
		return fmt.Sprintf("eval gate error: %v", err)
	}
	st.LastEvalResult = res
	if !res.Passed {
		for _, c := range res.Cases {
			if !c.Passed {
				a.recordLog(st, fmt.Sprintf("eval case %s failed: %s (output=%q)", c.Name, c.Reason, c.Output))
			}
		}
		a.recordLog(st, fmt.Sprintf("eval gate failed: suite=%s passed=%d/%d threshold=%.0f%%",
			res.Suite, res.PassedCases, res.TotalCases, res.PassThreshold*100))
		return fmt.Sprintf("eval gate failed: suite %s passed %d/%d (%.0f%% < %.0f%%)",
			res.Suite, res.PassedCases, res.TotalCases, res.PassRate*100, res.PassThreshold*100)
	}
	a.recordLog(st, fmt.Sprintf("eval gate passed: suite=%s passed=%d/%d",
		res.Suite, res.PassedCases, res.TotalCases))
	return ""
}

func (a *Agent) inferenceURL() string {
	if strings.TrimSpace(a.Cfg.InferenceURL) != "" {
		return a.Cfg.InferenceURL
	}
	if base, ok := strings.CutSuffix(strings.TrimSpace(a.Cfg.HealthURL), "/health"); ok {
		return base
	}
	return strings.TrimSpace(a.Cfg.HealthURL)
}

func (a *Agent) evalRunner() eval.Runner {
	if a.Eval != nil {
		return a.Eval
	}
	return eval.HTTPRunner{}
}

func (a *Agent) rollbackAfterFailure(
	ctx context.Context,
	st *AgentState,
	pr *PendingRollout,
	reason string,
) (*status.Health, error) {
	recoveryHealth := a.rollbackPendingRollout(ctx, st, pr, reason)
	if !recoveryHealth.Healthy {
		return &recoveryHealth, fmt.Errorf("rollback failed after %s: %s", reason, recoveryHealth.Message)
	}
	return &recoveryHealth, nil
}

func (a *Agent) installModels(bundleDir string, models []bundle.ModelArtifact) (string, error) {
	if len(models) == 0 {
		return "", nil
	}
	if err := os.MkdirAll(a.Cfg.ModelsDir, 0o755); err != nil {
		return "", fmt.Errorf("mkdir models dir: %w", err)
	}
	var lastSHA string
	for _, model := range models {
		dest := filepath.Join(a.Cfg.ModelsDir, model.SHA256)
		if existingSum, existingSize, err := bundle.HashFile(dest); err == nil &&
			existingSum == model.SHA256 && existingSize == model.Size {
			lastSHA = model.SHA256
			continue
		}
		src := filepath.Join(bundleDir, bundle.ModelsDir, model.SHA256)
		if err := copyModelAtomic(src, dest); err != nil {
			return "", fmt.Errorf("copy model %s: %w", model.SHA256, err)
		}
		lastSHA = model.SHA256
	}
	return lastSHA, nil
}

func (a *Agent) importClosure(ctx context.Context, bundleDir string, m *bundle.Manifest) error {
	if len(m.CacheFiles) == 0 {
		return nil
	}
	absDir, err := filepath.Abs(bundleDir)
	if err != nil {
		return fmt.Errorf("abs bundle dir: %w", err)
	}
	cacheURI := "file://" + filepath.Join(absDir, bundle.CacheDir)
	_, err = a.runner().Run(
		ctx,
		"nix",
		"--extra-experimental-features", "nix-command",
		"copy",
		"--from", cacheURI,
		m.TargetSystem,
	)
	return err
}

func (a *Agent) activateSystem(ctx context.Context, targetSystem string) error {
	if _, err := a.runner().Run(ctx, "nix-env", "-p", a.Cfg.SystemProfile, "--set", targetSystem); err != nil {
		return fmt.Errorf("set system profile: %w", err)
	}
	switchBin := filepath.Join(targetSystem, "bin", "switch-to-configuration")
	if _, err := a.runner().Run(ctx, switchBin, "switch"); err != nil {
		return fmt.Errorf("switch-to-configuration: %w", err)
	}
	if a.Cfg.InferenceUnit != "" {
		if _, err := a.runner().Run(ctx, "systemctl", "start", a.Cfg.InferenceUnit); err != nil {
			return fmt.Errorf("start %s: %w", a.Cfg.InferenceUnit, err)
		}
	}
	return nil
}

func (a *Agent) waitForHealth(ctx context.Context) status.Health {
	if strings.TrimSpace(a.Cfg.HealthURL) == "" {
		return status.Health{Healthy: true, Message: "health check disabled"}
	}
	timeout := a.Cfg.HealthTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	interval := a.Cfg.HealthInterval
	if interval <= 0 {
		interval = time.Second
	}

	checkCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var lastErr error
	for {
		if err := a.healthChecker().Check(checkCtx, a.Cfg.HealthURL); err == nil {
			return status.Health{Healthy: true, Message: "ok"}
		} else {
			lastErr = err
		}

		timer := time.NewTimer(interval)
		select {
		case <-checkCtx.Done():
			timer.Stop()
			msg := checkCtx.Err().Error()
			if lastErr != nil {
				msg = lastErr.Error()
			}
			return status.Health{Healthy: false, Message: msg}
		case <-timer.C:
		}
	}
}

func (a *Agent) persistAndReport(st *AgentState, health status.Health, sitePriv ed25519.PrivateKey) error {
	if st.CurrentSystem == "" {
		curSys, curGen := a.inspectActiveSystem()
		st.CurrentSystem = curSys
		st.CurrentGeneration = curGen
	}
	if err := SaveAgentState(a.Cfg.StatePath, st); err != nil {
		return err
	}
	sb := &status.Bundle{
		SiteID:              st.SiteID,
		LastAppliedSequence: st.LastAppliedSequence,
		CurrentSystem:       st.CurrentSystem,
		CurrentGeneration:   st.CurrentGeneration,
		CurrentModelSHA256:  st.CurrentModelSHA256,
		Health:              health,
		EvalResult:          st.LastEvalResult,
		RolloutEvents:       st.RolloutEvents,
		AgentLogTail:        st.AgentLogTail,
	}
	return status.WriteSignedDir(a.Cfg.StatusOutDir, sb, sitePriv)
}

func (a *Agent) recordFailure(st *AgentState, m *bundle.Manifest, modelSHA, reason string) {
	a.recordLog(st, fmt.Sprintf("failed bundle %s: %s", m.BundleID, reason))
	st.appendEvent(status.RolloutEvent{
		Sequence:     m.Sequence,
		BundleID:     m.BundleID,
		TargetSystem: m.TargetSystem,
		ModelSHA256:  modelSHA,
		Outcome:      "failed",
		Reason:       reason,
	})
}

func (a *Agent) recordLog(st *AgentState, msg string) {
	a.logf("%s", msg)
	st.appendLog(msg)
}

func (a *Agent) logf(format string, args ...any) {
	if a.LogOut != nil {
		fmt.Fprintf(a.LogOut, "miro-agent: "+format+"\n", args...)
	}
}

func (a *Agent) runner() Runner {
	if a.Runner != nil {
		return a.Runner
	}
	return ExecRunner{}
}

func (a *Agent) healthChecker() HealthChecker {
	if a.Health != nil {
		return a.Health
	}
	return HTTPHealthChecker{}
}

func discoverCandidates(inboundDir string) ([]string, error) {
	entries, err := os.ReadDir(inboundDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read inbound dir: %w", err)
	}

	for _, e := range entries {
		name := e.Name()
		if name == bundle.ManifestFile || name == bundle.CacheDir || name == bundle.ModelsDir {
			return []string{inboundDir}, nil
		}
	}

	var dirs []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dirs = append(dirs, filepath.Join(inboundDir, e.Name()))
	}
	slices.Sort(dirs)
	return dirs, nil
}

func inspectSystemProfile(profilePath, fallbackSystem string) (string, int) {
	gen := parseGenerationFromProfile(profilePath)
	if resolved, err := filepath.EvalSymlinks(profilePath); err == nil && resolved != "" {
		return resolved, gen
	}
	return fallbackSystem, gen
}

func parseGenerationFromProfile(profilePath string) int {
	target, err := os.Readlink(profilePath)
	if err != nil {
		return 0
	}
	trimmed, ok := strings.CutPrefix(filepath.Base(target), "system-")
	if !ok {
		return 0
	}
	numStr, ok := strings.CutSuffix(trimmed, "-link")
	if !ok {
		return 0
	}
	n, err := strconv.Atoi(numStr)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func copyModelAtomic(srcPath, dstPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()

	tmp, err := os.CreateTemp(filepath.Dir(dstPath), ".model-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, dstPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}
