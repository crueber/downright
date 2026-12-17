package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestParseKeysValidation(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parsePublicKey(hex.EncodeToString(pub)); err != nil {
		t.Fatalf("parsePublicKey valid key failed: %v", err)
	}
	for _, bad := range []string{"", "zzzz", "abcd", hex.EncodeToString(pub[:16])} {
		if _, err := parsePublicKey(bad); err == nil {
			t.Fatalf("parsePublicKey(%q) should fail", bad)
		}
	}
	if _, err := parsePrivateKey(hex.EncodeToString(priv)); err != nil {
		t.Fatalf("parsePrivateKey valid 64-byte key failed: %v", err)
	}
	if _, err := parsePrivateKey(hex.EncodeToString(priv.Seed())); err != nil {
		t.Fatalf("parsePrivateKey valid 32-byte seed failed: %v", err)
	}
	for _, bad := range []string{"", "zzzz", "abcd"} {
		if _, err := parsePrivateKey(bad); err == nil {
			t.Fatalf("parsePrivateKey(%q) should fail", bad)
		}
	}
}

func TestVerifyFileSignature(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	artifact := filepath.Join(dir, "artifact.bin")
	payload := []byte("downright release artifact")
	if err := os.WriteFile(artifact, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	sig := ed25519.Sign(priv, sum[:])
	if err := os.WriteFile(artifact+".sig", []byte(hex.EncodeToString(sig)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyFileSignature(pub, artifact); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}

	// Tampered artifact must fail.
	if err := os.WriteFile(artifact, []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyFileSignature(pub, artifact); err == nil {
		t.Fatal("expected tampered artifact verification to fail")
	}

	// Missing signature sidecar must fail.
	if err := os.Remove(artifact + ".sig"); err != nil {
		t.Fatal(err)
	}
	if err := verifyFileSignature(pub, artifact); err == nil {
		t.Fatal("expected missing .sig sidecar to fail")
	}
}
