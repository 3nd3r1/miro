package bundle

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestKeyPairRoundTrip(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}

	dir := t.TempDir()
	privPath := filepath.Join(dir, "test.key")
	pubPath := filepath.Join(dir, "test.pub")

	if err := WritePrivateKey(privPath, priv); err != nil {
		t.Fatalf("WritePrivateKey: %v", err)
	}
	if err := WritePublicKey(pubPath, pub); err != nil {
		t.Fatalf("WritePublicKey: %v", err)
	}

	info, err := os.Stat(privPath)
	if err != nil {
		t.Fatalf("Stat private key: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected private key mode 0600, got %o", info.Mode().Perm())
	}

	gotPriv, err := ReadPrivateKey(privPath)
	if err != nil {
		t.Fatalf("ReadPrivateKey: %v", err)
	}
	gotPub, err := ReadPublicKey(pubPath)
	if err != nil {
		t.Fatalf("ReadPublicKey: %v", err)
	}

	if !bytes.Equal(gotPriv, priv) {
		t.Fatalf("private key mismatch after round-trip")
	}
	if !bytes.Equal(gotPub, pub) {
		t.Fatalf("public key mismatch after round-trip")
	}
	if !IsHexSHA256(KeyFingerprint(gotPub)) {
		t.Fatalf("expected 64-char hex fingerprint, got %q", KeyFingerprint(gotPub))
	}
}

func TestVerifySignedValidAndErrors(t *testing.T) {
	hubPub, hubPriv, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair hub: %v", err)
	}
	otherPub, otherPriv, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair other: %v", err)
	}

	t.Run("valid signed bundle", func(t *testing.T) {
		dir, want := createValidBundle(t)
		if err := SignManifest(dir, hubPriv); err != nil {
			t.Fatalf("SignManifest: %v", err)
		}
		got, err := VerifySigned(dir, "site-a", hubPub)
		if err != nil {
			t.Fatalf("VerifySigned: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("manifest mismatch:\ngot:  %+v\nwant: %+v", got, want)
		}
	})

	t.Run("missing signature returns ErrUnsigned", func(t *testing.T) {
		dir, _ := createValidBundle(t)
		_, err := VerifySigned(dir, "site-a", hubPub)
		if !errors.Is(err, ErrUnsigned) {
			t.Fatalf("expected ErrUnsigned, got %v", err)
		}
	})

	t.Run("tampered manifest returns ErrInvalidSignature", func(t *testing.T) {
		dir, _ := createValidBundle(t)
		if err := SignManifest(dir, hubPriv); err != nil {
			t.Fatalf("SignManifest: %v", err)
		}
		manifestPath := filepath.Join(dir, ManifestFile)
		data, err := os.ReadFile(manifestPath)
		if err != nil {
			t.Fatal(err)
		}
		tampered := bytes.Replace(data, []byte("site-a-0001"), []byte("site-a-9999"), 1)
		if err := os.WriteFile(manifestPath, tampered, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err = VerifySigned(dir, "site-a", hubPub)
		if !errors.Is(err, ErrInvalidSignature) {
			t.Fatalf("expected ErrInvalidSignature, got %v", err)
		}
	})

	t.Run("corrupted signature bytes return ErrInvalidSignature", func(t *testing.T) {
		dir, _ := createValidBundle(t)
		if err := SignManifest(dir, hubPriv); err != nil {
			t.Fatalf("SignManifest: %v", err)
		}
		sigPath := filepath.Join(dir, ManifestSigFile)
		sig, err := ReadSignatureFile(sigPath)
		if err != nil {
			t.Fatal(err)
		}
		sig.Signature = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=="
		if err := WriteSignatureFile(sigPath, sig); err != nil {
			t.Fatal(err)
		}
		_, err = VerifySigned(dir, "site-a", hubPub)
		if !errors.Is(err, ErrInvalidSignature) {
			t.Fatalf("expected ErrInvalidSignature, got %v", err)
		}
	})

	t.Run("unknown key returns ErrUnknownKey", func(t *testing.T) {
		dir, _ := createValidBundle(t)
		if err := SignManifest(dir, otherPriv); err != nil {
			t.Fatalf("SignManifest: %v", err)
		}
		_, err := VerifySigned(dir, "site-a", hubPub)
		if !errors.Is(err, ErrUnknownKey) {
			t.Fatalf("expected ErrUnknownKey, got %v", err)
		}
		// Confirm the same bundle verifies when checked against otherPub.
		if _, err := VerifySigned(dir, "site-a", otherPub); err != nil {
			t.Fatalf("expected verification to succeed with otherPub, got %v", err)
		}
	})

	t.Run("signed bundle with missing model returns ErrIncomplete", func(t *testing.T) {
		dir, m := createValidBundle(t)
		if err := WriteSignedManifest(dir, m, hubPriv); err != nil {
			t.Fatalf("WriteSignedManifest: %v", err)
		}
		if err := os.Remove(filepath.Join(dir, ModelsDir, m.Models[0].SHA256)); err != nil {
			t.Fatal(err)
		}
		_, err := VerifySigned(dir, "site-a", hubPub)
		if !errors.Is(err, ErrIncomplete) {
			t.Fatalf("expected ErrIncomplete, got %v", err)
		}
	})

	t.Run("truncated manifest without sig returns ErrIncomplete", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ManifestFile), []byte(`{"bundle_id": "x"`), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := VerifySigned(dir, "site-a", hubPub)
		if !errors.Is(err, ErrIncomplete) {
			t.Fatalf("expected ErrIncomplete, got %v", err)
		}
	})

	t.Run("bad algorithm in sig file returns ErrInvalidSignature", func(t *testing.T) {
		dir, _ := createValidBundle(t)
		badSig, _ := json.Marshal(&Signature{
			Algorithm: "rsa",
			KeyID:     KeyFingerprint(hubPub),
			Signature: "abc",
		})
		if err := os.WriteFile(filepath.Join(dir, ManifestSigFile), badSig, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := VerifySigned(dir, "site-a", hubPub)
		if !errors.Is(err, ErrInvalidSignature) {
			t.Fatalf("expected ErrInvalidSignature, got %v", err)
		}
	})
}
