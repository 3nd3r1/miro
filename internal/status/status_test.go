package status

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/3nd3r1/miro/internal/bundle"
	"github.com/3nd3r1/miro/internal/eval"
)

func TestStatusDirRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "status-out")
	want := &Bundle{
		SiteID:              "site-a",
		LastAppliedSequence: 2,
		CurrentSystem:       "/nix/store/bbbb-nixos-system-site-a",
		CurrentGeneration:   3,
		CurrentModelSHA256:  "74a4da8c9fdbcd15bd1f6d01d621410d31c6fc00986f5eb687824e7b93d7a9db",
		Health: Health{
			Healthy: true,
			Message: "ok",
		},
		RolloutEvents: []RolloutEvent{
			{
				Sequence:     2,
				BundleID:     "site-a-0002",
				TargetSystem: "/nix/store/bbbb-nixos-system-site-a",
				ModelSHA256:  "74a4da8c9fdbcd15bd1f6d01d621410d31c6fc00986f5eb687824e7b93d7a9db",
				Outcome:      "applied",
			},
		},
		AgentLogTail: []string{
			"verified bundle site-a-0002",
			"activated generation 3",
		},
	}

	if err := WriteDir(dir, want); err != nil {
		t.Fatalf("WriteDir: %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != StatusFile {
		t.Fatalf("expected only %s in status dir, got %v", StatusFile, entries)
	}

	got, err := ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("status mismatch:\ngot:  %+v\nwant: %+v", got, want)
	}
}

func TestStatusValidationErrors(t *testing.T) {
	dir := t.TempDir()

	if err := WriteDir(dir, &Bundle{}); !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("expected ErrInvalidStatus for empty site_id, got %v", err)
	}

	bad := &Bundle{
		SiteID:            "site-a",
		CurrentGeneration: -1,
	}
	if err := WriteDir(dir, bad); !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("expected ErrInvalidStatus for negative generation, got %v", err)
	}

	badEvent := &Bundle{
		SiteID: "site-a",
		RolloutEvents: []RolloutEvent{
			{Sequence: 1},
		},
	}
	if err := WriteDir(dir, badEvent); !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("expected ErrInvalidStatus for event without outcome, got %v", err)
	}

	badJSONPath := filepath.Join(dir, StatusFile)
	if err := os.WriteFile(badJSONPath, []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadDir(dir); !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("expected ErrInvalidStatus for corrupt json, got %v", err)
	}
}

func TestSignedStatusRoundTripAndErrors(t *testing.T) {
	sitePub, sitePriv, err := bundle.GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair site: %v", err)
	}
	_, otherPriv, err := bundle.GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair other: %v", err)
	}

	want := &Bundle{
		SiteID:              "site-a",
		LastAppliedSequence: 1,
		CurrentSystem:       "/nix/store/aaaa-nixos-system-site-a",
		CurrentGeneration:   2,
		Health:              Health{Healthy: true, Message: "ok"},
		EvalResult: &eval.Result{
			Suite:         "basic-smoke",
			Passed:        true,
			PassedCases:   2,
			TotalCases:    2,
			PassRate:      1.0,
			PassThreshold: 1.0,
			Cases: []eval.CaseResult{
				{Name: "ping-pong", Passed: true, Output: "PONG"},
			},
		},
	}

	t.Run("valid signed status dir and file", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "status-out")
		if err := WriteSignedDir(dir, want, sitePriv); err != nil {
			t.Fatalf("WriteSignedDir: %v", err)
		}
		got, err := ReadVerifiedDir(dir, sitePub)
		if err != nil {
			t.Fatalf("ReadVerifiedDir: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("status mismatch:\ngot:  %+v\nwant: %+v", got, want)
		}
		gotFile, err := ReadVerifiedFile(filepath.Join(dir, StatusFile), sitePub)
		if err != nil {
			t.Fatalf("ReadVerifiedFile: %v", err)
		}
		if !reflect.DeepEqual(gotFile, want) {
			t.Fatalf("status file mismatch:\ngot:  %+v\nwant: %+v", gotFile, want)
		}
	})

	t.Run("missing status.sig returns ErrUnsigned", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "status-out")
		if err := WriteDir(dir, want); err != nil {
			t.Fatalf("WriteDir: %v", err)
		}
		_, err := ReadVerifiedDir(dir, sitePub)
		if !errors.Is(err, ErrUnsigned) {
			t.Fatalf("expected ErrUnsigned, got %v", err)
		}
	})

	t.Run("tampered status.json returns ErrInvalidSignature", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "status-out")
		if err := WriteSignedDir(dir, want, sitePriv); err != nil {
			t.Fatalf("WriteSignedDir: %v", err)
		}
		p := filepath.Join(dir, StatusFile)
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		tampered := bytes.Replace(data, []byte(`"ok"`), []byte(`"forged"`), 1)
		if err := os.WriteFile(p, tampered, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err = ReadVerifiedDir(dir, sitePub)
		if !errors.Is(err, ErrInvalidSignature) {
			t.Fatalf("expected ErrInvalidSignature, got %v", err)
		}
	})

	t.Run("wrong signing key returns ErrUnknownKey", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "status-out")
		if err := WriteSignedDir(dir, want, otherPriv); err != nil {
			t.Fatalf("WriteSignedDir: %v", err)
		}
		_, err := ReadVerifiedDir(dir, sitePub)
		if !errors.Is(err, ErrUnknownKey) {
			t.Fatalf("expected ErrUnknownKey, got %v", err)
		}
	})
}
