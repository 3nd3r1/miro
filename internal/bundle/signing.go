package bundle

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// ManifestSigFile is the filename of the detached ed25519 signature for manifest.json.
	ManifestSigFile = "manifest.sig"
	// SignatureAlgorithm identifies the signature scheme used in detached signature files.
	SignatureAlgorithm = "ed25519"
)

var (
	// ErrUnsigned indicates a required signature file is missing or empty.
	ErrUnsigned = errors.New("unsigned payload")
	// ErrInvalidSignature indicates a signature file is malformed or does not match the payload.
	ErrInvalidSignature = errors.New("invalid signature")
	// ErrUnknownKey indicates the payload was signed by a key that does not match the trusted public key.
	ErrUnknownKey = errors.New("unknown signing key")
)

// Signature is the detached JSON signature envelope written to manifest.sig and status.sig.
type Signature struct {
	Algorithm string `json:"algorithm"`
	KeyID     string `json:"key_id"`
	Signature string `json:"signature"`
}

// GenerateKeyPair generates a fresh ed25519 keypair using crypto/rand.
func GenerateKeyPair() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate ed25519 keypair: %w", err)
	}
	return pub, priv, nil
}

// KeyFingerprint returns the lowercase hex SHA-256 digest of an ed25519 public key.
func KeyFingerprint(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:])
}

// WritePrivateKey encodes an ed25519 private key as PKCS#8 PEM and writes it atomically with 0600 permissions.
func WritePrivateKey(path string, priv ed25519.PrivateKey) error {
	if len(priv) != ed25519.PrivateKeySize {
		return fmt.Errorf("invalid ed25519 private key length %d", len(priv))
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return fmt.Errorf("marshal ed25519 private key: %w", err)
	}
	block := pem.EncodeToMemory(&pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: der,
	})
	return writeFileAtomic(path, block, 0o600)
}

// WritePublicKey encodes an ed25519 public key as PKIX PEM and writes it atomically with 0644 permissions.
func WritePublicKey(path string, pub ed25519.PublicKey) error {
	if len(pub) != ed25519.PublicKeySize {
		return fmt.Errorf("invalid ed25519 public key length %d", len(pub))
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return fmt.Errorf("marshal ed25519 public key: %w", err)
	}
	block := pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: der,
	})
	return writeFileAtomic(path, block, 0o644)
}

// ReadPrivateKey reads a PKCS#8 PEM-encoded ed25519 private key from path.
func ReadPrivateKey(path string) (ed25519.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read private key %s: %w", path, err)
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("decode private key %s: invalid PEM", path)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse private key %s: %w", path, err)
	}
	priv, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("parse private key %s: expected ed25519 key", path)
	}
	return priv, nil
}

// ReadPublicKey reads a PKIX PEM-encoded ed25519 public key from path.
func ReadPublicKey(path string) (ed25519.PublicKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read public key %s: %w", path, err)
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("decode public key %s: invalid PEM", path)
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse public key %s: %w", path, err)
	}
	pub, ok := parsed.(ed25519.PublicKey)
	if !ok {
		return nil, fmt.Errorf("parse public key %s: expected ed25519 key", path)
	}
	return pub, nil
}

// SignBytes creates an ed25519 Signature envelope over payload.
func SignBytes(payload []byte, priv ed25519.PrivateKey) (*Signature, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("invalid ed25519 private key length %d", len(priv))
	}
	pub, ok := priv.Public().(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("derive ed25519 public key failed")
	}
	rawSig := ed25519.Sign(priv, payload)
	return &Signature{
		Algorithm: SignatureAlgorithm,
		KeyID:     KeyFingerprint(pub),
		Signature: base64.StdEncoding.EncodeToString(rawSig),
	}, nil
}

// WriteSignatureFile writes sig atomically as formatted JSON to path.
func WriteSignatureFile(path string, sig *Signature) error {
	if sig == nil {
		return fmt.Errorf("%w: nil signature", ErrInvalidSignature)
	}
	data, err := json.MarshalIndent(sig, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal signature: %w", err)
	}
	data = append(data, '\n')
	return writeFileAtomic(path, data, 0o644)
}

// ReadSignatureFile reads and validates the structure of a detached signature file.
func ReadSignatureFile(path string) (*Signature, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: missing %s", ErrUnsigned, filepath.Base(path))
		}
		return nil, fmt.Errorf("read signature %s: %w", path, err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil, fmt.Errorf("%w: empty %s", ErrUnsigned, filepath.Base(path))
	}
	var sig Signature
	if err := json.Unmarshal(data, &sig); err != nil {
		return nil, fmt.Errorf("%w: parse %s: %w", ErrInvalidSignature, filepath.Base(path), err)
	}
	if sig.Algorithm != SignatureAlgorithm {
		return nil, fmt.Errorf("%w: unsupported algorithm %q", ErrInvalidSignature, sig.Algorithm)
	}
	if !IsHexSHA256(sig.KeyID) {
		return nil, fmt.Errorf("%w: invalid key_id %q", ErrInvalidSignature, sig.KeyID)
	}
	return &sig, nil
}

// SignFile signs the raw bytes of payloadPath and writes the detached signature to sigPath.
func SignFile(payloadPath, sigPath string, priv ed25519.PrivateKey) error {
	payload, err := os.ReadFile(payloadPath)
	if err != nil {
		return fmt.Errorf("read payload %s: %w", payloadPath, err)
	}
	sig, err := SignBytes(payload, priv)
	if err != nil {
		return err
	}
	return WriteSignatureFile(sigPath, sig)
}

// VerifyFileSignature verifies sigPath against payloadPath using trustedPub.
// It returns ErrUnsigned, ErrUnknownKey, or ErrInvalidSignature on verification failures.
func VerifyFileSignature(payloadPath, sigPath string, trustedPub ed25519.PublicKey) error {
	if len(trustedPub) != ed25519.PublicKeySize {
		return fmt.Errorf("%w: trusted public key is not configured", ErrUnknownKey)
	}
	sig, err := ReadSignatureFile(sigPath)
	if err != nil {
		return err
	}
	wantKeyID := KeyFingerprint(trustedPub)
	if sig.KeyID != wantKeyID {
		return fmt.Errorf("%w: got key %s, want %s", ErrUnknownKey, sig.KeyID, wantKeyID)
	}
	rawSig, err := base64.StdEncoding.DecodeString(sig.Signature)
	if err != nil || len(rawSig) != ed25519.SignatureSize {
		return fmt.Errorf("%w: malformed signature bytes", ErrInvalidSignature)
	}
	payload, err := os.ReadFile(payloadPath)
	if err != nil {
		return fmt.Errorf("read payload %s: %w", payloadPath, err)
	}
	if !ed25519.Verify(trustedPub, payload, rawSig) {
		return fmt.Errorf("%w: ed25519 verification failed", ErrInvalidSignature)
	}
	return nil
}

// SignManifest signs manifest.json inside bundleDir and writes manifest.sig.
func SignManifest(bundleDir string, priv ed25519.PrivateKey) error {
	manifestPath := filepath.Join(bundleDir, ManifestFile)
	sigPath := filepath.Join(bundleDir, ManifestSigFile)
	return SignFile(manifestPath, sigPath, priv)
}

// WriteSignedManifest writes manifest.json deterministically into bundleDir and signs it into manifest.sig.
func WriteSignedManifest(bundleDir string, m *Manifest, priv ed25519.PrivateKey) error {
	manifestPath := filepath.Join(bundleDir, ManifestFile)
	if err := WriteManifest(manifestPath, m); err != nil {
		return err
	}
	return SignManifest(bundleDir, priv)
}

// VerifyManifestSignature verifies manifest.sig against manifest.json in bundleDir.
func VerifyManifestSignature(bundleDir string, trustedPub ed25519.PublicKey) error {
	manifestPath := filepath.Join(bundleDir, ManifestFile)
	sigPath := filepath.Join(bundleDir, ManifestSigFile)
	return VerifyFileSignature(manifestPath, sigPath, trustedPub)
}

// VerifySigned checks manifest.sig against trustedPub before verifying the manifest, site ID,
// and every listed model and cache file checksum in bundleDir.
func VerifySigned(bundleDir, expectedSiteID string, trustedPub ed25519.PublicKey) (*Manifest, error) {
	manifestPath := filepath.Join(bundleDir, ManifestFile)
	sigPath := filepath.Join(bundleDir, ManifestSigFile)

	// Missing or empty manifest.json indicates an in-progress copy, not an unsigned bundle.
	if err := checkManifestPresent(manifestPath, sigPath); err != nil {
		return nil, err
	}
	if err := VerifyFileSignature(manifestPath, sigPath, trustedPub); err != nil {
		return nil, err
	}
	return Verify(bundleDir, expectedSiteID)
}

func checkManifestPresent(manifestPath, sigPath string) error {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: missing %s", ErrIncomplete, ManifestFile)
		}
		return fmt.Errorf("read manifest: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return fmt.Errorf("%w: empty %s", ErrIncomplete, ManifestFile)
	}
	// If manifest.sig has not arrived yet and manifest.json is truncated, treat as incomplete copy.
	if _, statErr := os.Stat(sigPath); errors.Is(statErr, os.ErrNotExist) {
		var tmp Manifest
		if err := json.Unmarshal(data, &tmp); err != nil &&
			strings.Contains(err.Error(), "unexpected end of JSON input") {
			return fmt.Errorf("%w: truncated %s: %w", ErrIncomplete, ManifestFile, err)
		}
	}
	return nil
}
