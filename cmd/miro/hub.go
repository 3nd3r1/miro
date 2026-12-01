package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/3nd3r1/miro/internal/bundle"
	"github.com/3nd3r1/miro/internal/eval"
	"github.com/3nd3r1/miro/internal/status"
)

// Runner executes external commands such as nix build and nix copy.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

// ExecRunner runs commands via os/exec.
type ExecRunner struct{}

// Run executes name with args and returns trimmed stdout or a descriptive error including stderr.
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

// Hub implements the hub CLI operations against a local JSON state file.
type Hub struct {
	StatePath string
	Runner    Runner
	Now       func() time.Time
}

func (h *Hub) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

func (h *Hub) runner() Runner {
	if h.Runner != nil {
		return h.Runner
	}
	return ExecRunner{}
}

// Build builds a site's NixOS toplevel closure and returns its /nix/store path.
func (h *Hub) Build(ctx context.Context, flakeRef, site string) (string, error) {
	if strings.TrimSpace(site) == "" {
		return "", errors.New("site name is required")
	}
	if strings.TrimSpace(flakeRef) == "" {
		flakeRef = "."
	}
	installable := fmt.Sprintf("%s#nixosConfigurations.%s.config.system.build.toplevel", flakeRef, site)
	out, err := h.runner().Run(
		ctx,
		"nix",
		"--extra-experimental-features", "nix-command flakes",
		"build",
		"--no-link",
		"--print-out-paths",
		installable,
	)
	if err != nil {
		return "", fmt.Errorf("build site %q: %w", site, err)
	}
	lines := strings.Fields(out)
	if len(lines) == 0 {
		return "", fmt.Errorf("build site %q: nix build returned empty output", site)
	}
	return lines[len(lines)-1], nil
}

// ExportOptions configures an outbound bundle export.
type ExportOptions struct {
	Site        string
	OutDir      string
	FlakeRef    string
	SystemPath  string
	BaseSystem  string
	ModelPath   string
	ModelName   string
	EvalPath    string
	BundleID    string
	Compression string
	HubKeyPath  string
	NixKeyPath  string
}

// Export builds or takes a pre-built system closure, signs and copies its Nix cache and optional
// model weights into opts.OutDir, writes manifest.json + manifest.sig, and records the export.
func (h *Hub) Export(ctx context.Context, opts ExportOptions) (*bundle.Manifest, error) {
	if err := validateExportOptions(opts); err != nil {
		return nil, err
	}
	hubPriv, err := bundle.ReadPrivateKey(opts.HubKeyPath)
	if err != nil {
		return nil, fmt.Errorf("load hub signing key: %w", err)
	}
	absNixKey, err := resolveReadableFile(opts.NixKeyPath, "nix signing key")
	if err != nil {
		return nil, err
	}

	systemPath, err := h.resolveSystemPath(ctx, opts)
	if err != nil {
		return nil, err
	}
	st, err := LoadState(h.StatePath)
	if err != nil {
		return nil, err
	}
	site := st.getOrCreateSite(opts.Site)

	absOutDir, err := filepath.Abs(opts.OutDir)
	if err != nil {
		return nil, fmt.Errorf("resolve output directory: %w", err)
	}
	cacheFiles, err := h.exportNixCache(ctx, absOutDir, systemPath, opts.Compression, absNixKey)
	if err != nil {
		return nil, err
	}
	models, modelSHA, err := exportModel(absOutDir, opts.ModelPath, opts.ModelName)
	if err != nil {
		return nil, err
	}
	evalSuite, evalFile, err := exportEval(absOutDir, opts.EvalPath)
	if err != nil {
		return nil, err
	}

	m := h.buildManifest(site, opts, systemPath, models, cacheFiles, evalSuite, evalFile)
	if err := bundle.WriteSignedManifest(absOutDir, m, hubPriv); err != nil {
		return nil, fmt.Errorf("write signed manifest: %w", err)
	}

	recordExport(site, m, modelSHA, absOutDir)
	if err := SaveState(h.StatePath, st); err != nil {
		return nil, err
	}
	return m, nil
}

func validateExportOptions(opts ExportOptions) error {
	if strings.TrimSpace(opts.Site) == "" {
		return errors.New("site name is required")
	}
	if strings.TrimSpace(opts.OutDir) == "" {
		return errors.New("output directory is required")
	}
	if strings.TrimSpace(opts.HubKeyPath) == "" {
		return errors.New("hub signing key (--hub-key) is required")
	}
	if strings.TrimSpace(opts.NixKeyPath) == "" {
		return errors.New("nix signing key (--nix-key) is required")
	}
	return nil
}

func resolveReadableFile(path, label string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", label, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("stat %s %q: %w", label, abs, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s %q is not a regular file", label, abs)
	}
	return abs, nil
}

func (h *Hub) resolveSystemPath(ctx context.Context, opts ExportOptions) (string, error) {
	if strings.TrimSpace(opts.SystemPath) != "" {
		return strings.TrimSpace(opts.SystemPath), nil
	}
	return h.Build(ctx, opts.FlakeRef, opts.Site)
}

func (h *Hub) exportNixCache(ctx context.Context, absOutDir, systemPath, compression, nixKeyPath string) ([]bundle.FileChecksum, error) {
	cacheDir := filepath.Join(absOutDir, bundle.CacheDir)
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, fmt.Errorf("create cache dir: %w", err)
	}
	dest := buildCacheURI(cacheDir, compression, nixKeyPath)
	_, err := h.runner().Run(
		ctx,
		"nix",
		"--extra-experimental-features", "nix-command",
		"copy",
		"--no-check-sigs",
		"--to", dest,
		systemPath,
	)
	if err != nil {
		return nil, fmt.Errorf("copy closure to bundle cache: %w", err)
	}
	files, err := bundle.ScanCacheDir(cacheDir)
	if err != nil {
		return nil, fmt.Errorf("checksum cache dir: %w", err)
	}
	return files, nil
}

func buildCacheURI(cacheDir, compression, nixKeyPath string) string {
	var params []string
	if compression != "" {
		params = append(params, "compression="+compression)
	}
	if nixKeyPath != "" {
		params = append(params, "secret-key="+nixKeyPath)
	}
	if len(params) == 0 {
		return "file://" + cacheDir
	}
	return "file://" + cacheDir + "?" + strings.Join(params, "&")
}

func exportModel(absOutDir, modelPath, modelName string) ([]bundle.ModelArtifact, string, error) {
	if strings.TrimSpace(modelPath) == "" {
		return nil, "", nil
	}
	sum, size, err := bundle.HashFile(modelPath)
	if err != nil {
		return nil, "", fmt.Errorf("hash model %q: %w", modelPath, err)
	}
	destPath := filepath.Join(absOutDir, bundle.ModelsDir, sum)
	if err := copyFileAtomic(modelPath, destPath, 0o644); err != nil {
		return nil, "", fmt.Errorf("copy model to bundle: %w", err)
	}
	name := strings.TrimSpace(modelName)
	if name == "" {
		name = filepath.Base(modelPath)
	}
	return []bundle.ModelArtifact{{Name: name, SHA256: sum, Size: size}}, sum, nil
}

func exportEval(absOutDir, evalPath string) (string, *bundle.FileChecksum, error) {
	if strings.TrimSpace(evalPath) == "" {
		return "", nil, nil
	}
	suite, err := eval.ReadSuite(evalPath)
	if err != nil {
		return "", nil, fmt.Errorf("validate eval suite %q: %w", evalPath, err)
	}
	sum, size, err := bundle.HashFile(evalPath)
	if err != nil {
		return "", nil, fmt.Errorf("hash eval suite %q: %w", evalPath, err)
	}
	fileName := filepath.Base(evalPath)
	destPath := filepath.Join(absOutDir, bundle.EvalDir, fileName)
	if err := copyFileAtomic(evalPath, destPath, 0o644); err != nil {
		return "", nil, fmt.Errorf("copy eval suite to bundle: %w", err)
	}
	return suite.Name, &bundle.FileChecksum{
		Path:   fileName,
		SHA256: sum,
		Size:   size,
	}, nil
}

func (h *Hub) buildManifest(
	site *SiteState,
	opts ExportOptions,
	systemPath string,
	models []bundle.ModelArtifact,
	cacheFiles []bundle.FileChecksum,
	evalSuite string,
	evalFile *bundle.FileChecksum,
) *bundle.Manifest {
	seq := site.LastExportedSequence + 1
	bundleID := strings.TrimSpace(opts.BundleID)
	if bundleID == "" {
		bundleID = fmt.Sprintf("%s-seq-%04d", opts.Site, seq)
	}
	baseSystem := strings.TrimSpace(opts.BaseSystem)
	if baseSystem == "" && site.Actual != nil {
		baseSystem = site.Actual.CurrentSystem
	}
	return &bundle.Manifest{
		BundleID:     bundleID,
		SiteID:       opts.Site,
		Sequence:     seq,
		TargetSystem: systemPath,
		BaseSystem:   baseSystem,
		Models:       models,
		CacheFiles:   cacheFiles,
		EvalSuite:    evalSuite,
		EvalFile:     evalFile,
		CreatedAt:    h.now().UTC().Format(time.RFC3339),
	}
}

func recordExport(site *SiteState, m *bundle.Manifest, modelSHA, absOutDir string) {
	var modelName string
	if len(m.Models) > 0 {
		modelName = m.Models[0].Name
	}
	site.LastExportedSequence = m.Sequence
	site.Desired = &DesiredState{
		Sequence:    m.Sequence,
		BundleID:    m.BundleID,
		SystemPath:  m.TargetSystem,
		ModelName:   modelName,
		ModelSHA256: modelSHA,
		EvalSuite:   m.EvalSuite,
		ExportedAt:  m.CreatedAt,
	}
	site.PendingBundles = append(site.PendingBundles, ExportedBundle{
		BundleID:    m.BundleID,
		Sequence:    m.Sequence,
		SystemPath:  m.TargetSystem,
		ModelName:   modelName,
		ModelSHA256: modelSHA,
		EvalSuite:   m.EvalSuite,
		OutputDir:   absOutDir,
		ExportedAt:  m.CreatedAt,
	})
}

// ImportStatusOptions configures verified ingestion of a site status bundle.
type ImportStatusOptions struct {
	Path        string
	SiteKeyPath string
	SiteKeysDir string
}

// ImportStatus verifies status.sig against the configured site public key and updates hub state.
func (h *Hub) ImportStatus(opts ImportStatusOptions) (*status.Bundle, error) {
	if strings.TrimSpace(opts.Path) == "" {
		return nil, errors.New("status path is required")
	}
	siteKeyPath, err := resolveSiteKeyPath(opts)
	if err != nil {
		return nil, err
	}
	sitePub, err := bundle.ReadPublicKey(siteKeyPath)
	if err != nil {
		return nil, fmt.Errorf("load site public key: %w", err)
	}
	sb, err := readVerifiedStatusBundle(opts.Path, sitePub)
	if err != nil {
		return nil, err
	}

	st, err := LoadState(h.StatePath)
	if err != nil {
		return nil, err
	}
	site := st.getOrCreateSite(sb.SiteID)
	site.Actual = &ActualState{
		LastAppliedSequence: sb.LastAppliedSequence,
		CurrentSystem:       sb.CurrentSystem,
		CurrentGeneration:   sb.CurrentGeneration,
		CurrentModelSHA256:  sb.CurrentModelSHA256,
		Health:              sb.Health,
		EvalResult:          sb.EvalResult,
		RolloutEvents:       sb.RolloutEvents,
		AgentLogTail:        sb.AgentLogTail,
		ImportedAt:          h.now().UTC().Format(time.RFC3339),
	}
	site.PendingBundles = filterPendingBundles(site.PendingBundles, sb.LastAppliedSequence, sb.RolloutEvents)

	if err := SaveState(h.StatePath, st); err != nil {
		return nil, err
	}
	return sb, nil
}

func resolveSiteKeyPath(opts ImportStatusOptions) (string, error) {
	if strings.TrimSpace(opts.SiteKeyPath) != "" {
		return strings.TrimSpace(opts.SiteKeyPath), nil
	}
	if strings.TrimSpace(opts.SiteKeysDir) == "" {
		return "", errors.New("site public key (--site-key or --site-keys-dir) is required")
	}
	siteID, err := peekStatusSiteID(opts.Path)
	if err != nil {
		return "", err
	}
	if strings.ContainsAny(siteID, `/\`) || siteID == "." || siteID == ".." {
		return "", fmt.Errorf("%w: invalid site_id %q", status.ErrInvalidStatus, siteID)
	}
	keyPath := filepath.Join(opts.SiteKeysDir, siteID+".pub")
	if _, err := os.Stat(keyPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%w: no trusted public key for site %q", status.ErrUnknownKey, siteID)
		}
		return "", fmt.Errorf("stat site public key: %w", err)
	}
	return keyPath, nil
}

func peekStatusSiteID(dirOrFile string) (string, error) {
	info, err := os.Stat(dirOrFile)
	if err != nil {
		return "", fmt.Errorf("stat status path: %w", err)
	}
	filePath := dirOrFile
	if info.IsDir() {
		filePath = filepath.Join(dirOrFile, status.StatusFile)
	}
	sb, err := status.ReadFile(filePath)
	if err != nil {
		return "", err
	}
	return sb.SiteID, nil
}

func readVerifiedStatusBundle(dirOrFile string, pub []byte) (*status.Bundle, error) {
	info, err := os.Stat(dirOrFile)
	if err != nil {
		return nil, fmt.Errorf("stat status path: %w", err)
	}
	if info.IsDir() {
		return status.ReadVerifiedDir(dirOrFile, pub)
	}
	return status.ReadVerifiedFile(dirOrFile, pub)
}

func filterPendingBundles(
	pending []ExportedBundle,
	appliedSeq uint64,
	events []status.RolloutEvent,
) []ExportedBundle {
	terminalSeqs := make(map[uint64]struct{}, len(events))
	for _, ev := range events {
		if ev.Sequence > 0 && isTerminalOutcome(ev.Outcome) {
			terminalSeqs[ev.Sequence] = struct{}{}
		}
	}

	var remaining []ExportedBundle
	for _, b := range pending {
		if b.Sequence <= appliedSeq {
			continue
		}
		if _, terminal := terminalSeqs[b.Sequence]; terminal {
			continue
		}
		remaining = append(remaining, b)
	}
	return remaining
}

func isTerminalOutcome(outcome string) bool {
	switch outcome {
	case "rolled_back", "rollback_failed", "failed", "rejected":
		return true
	default:
		return false
	}
}

// WriteStatus formats desired vs actual state for all sites to w.
func (h *Hub) WriteStatus(w io.Writer, asJSON bool) error {
	st, err := LoadState(h.StatePath)
	if err != nil {
		return err
	}
	if asJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(st)
	}
	if len(st.Sites) == 0 {
		fmt.Fprintln(w, "no sites tracked")
		return nil
	}

	siteIDs := make([]string, 0, len(st.Sites))
	for id := range st.Sites {
		siteIDs = append(siteIDs, id)
	}
	slices.Sort(siteIDs)

	for i, id := range siteIDs {
		if i > 0 {
			fmt.Fprintln(w)
		}
		writeSiteStatus(w, st.Sites[id])
	}
	return nil
}

func writeSiteStatus(w io.Writer, site *SiteState) {
	fmt.Fprintf(w, "site: %s\n", site.SiteID)
	writeDesiredLine(w, site.Desired)
	writeActualSection(w, site.Actual)
	writePendingLine(w, site.PendingBundles)
}

func writeDesiredLine(w io.Writer, d *DesiredState) {
	if d == nil {
		fmt.Fprintln(w, "  desired: none")
		return
	}
	line := fmt.Sprintf("  desired: seq=%d system=%s model=%s",
		d.Sequence,
		d.SystemPath,
		emptyDash(d.ModelSHA256),
	)
	if d.ModelName != "" {
		line += " (" + d.ModelName + ")"
	}
	if d.EvalSuite != "" {
		line += " eval=" + d.EvalSuite
	}
	fmt.Fprintln(w, line)
}

func writeActualSection(w io.Writer, a *ActualState) {
	if a == nil {
		fmt.Fprintln(w, "  actual:  none")
		return
	}
	healthStr := "unhealthy"
	if a.Health.Healthy {
		healthStr = "healthy"
	}
	if a.Health.Message != "" {
		healthStr += " (" + a.Health.Message + ")"
	}
	fmt.Fprintf(w, "  actual:  seq=%d gen=%d system=%s model=%s health=%s\n",
		a.LastAppliedSequence,
		a.CurrentGeneration,
		emptyDash(a.CurrentSystem),
		emptyDash(a.CurrentModelSHA256),
		healthStr,
	)
	if a.ImportedAt != "" {
		fmt.Fprintf(w, "  contact: %s\n", a.ImportedAt)
	}
	writeEvalSummary(w, a.EvalResult)
	writeLatestRolloutFailure(w, a.RolloutEvents)
}

func writePendingLine(w io.Writer, pending []ExportedBundle) {
	if len(pending) == 0 {
		fmt.Fprintln(w, "  pending: none")
		return
	}
	pendingParts := make([]string, 0, len(pending))
	for _, b := range pending {
		pendingParts = append(pendingParts, fmt.Sprintf("%s(seq=%d)", b.BundleID, b.Sequence))
	}
	fmt.Fprintf(w, "  pending: %s\n", strings.Join(pendingParts, ", "))
}

func writeEvalSummary(w io.Writer, res *eval.Result) {
	if res == nil {
		return
	}
	state := "failed"
	if res.Passed {
		state = "passed"
	}
	fmt.Fprintf(w, "  eval:    %s %s (%d/%d, threshold=%.0f%%)\n",
		res.Suite, state, res.PassedCases, res.TotalCases, res.PassThreshold*100)
}

func writeLatestRolloutFailure(w io.Writer, events []status.RolloutEvent) {
	if len(events) == 0 {
		return
	}
	latest := events[len(events)-1]
	if latest.Outcome == "applied" {
		return
	}
	line := latest.Outcome
	if latest.Sequence > 0 {
		line = fmt.Sprintf("seq=%d %s", latest.Sequence, line)
	}
	if latest.Reason != "" {
		line += " (" + latest.Reason + ")"
	}
	fmt.Fprintf(w, "  rollout: %s\n", line)
}

func emptyDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func copyFileAtomic(srcPath, dstPath string, perm os.FileMode) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("open source %s: %w", srcPath, err)
	}
	defer func() { _ = src.Close() }()

	dir := filepath.Dir(dstPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".copy-tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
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
		return fmt.Errorf("copy bytes: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, dstPath); err != nil {
		return fmt.Errorf("rename temp file: %w", err)
	}
	cleanup = false
	return nil
}
