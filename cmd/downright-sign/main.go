// Command downright-sign generates Ed25519 keypairs and writes <file>.sig
// sidecar files signing each artifact's raw 32-byte SHA-256 digest.
// Downright's updater reads the expected SHA-256 digest from SHA256SUMS and the
// sibling <artifact>.sig sidecar, validates the downloaded artifact against that
// digest, and verifies this Ed25519 signature over the computed digest (fail closed).
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

func main() {
	keygen := flag.Bool("keygen", false, "Generate a new Ed25519 keypair (prints PRIV_HEX and PUB_HEX)")
	privHex := flag.String("key", os.Getenv("DOWNRIGHT_UPDATE_PRIVKEY_HEX"), "Hex-encoded 64-byte Ed25519 private key (or 32-byte seed)")
	verify := flag.Bool("verify", false, "Verify <file>.sig sidecars for the given files")
	pubKeyHex := flag.String("pubkey", os.Getenv("DOWNRIGHT_UPDATE_PUBKEY_HEX"), "Hex-encoded 32-byte Ed25519 public key for -verify")
	flag.Parse()

	if *keygen {
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			fmt.Fprintf(os.Stderr, "downright-sign: keygen: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("DOWNRIGHT_UPDATE_PUBKEY_HEX=%s\n", hex.EncodeToString(pub))
		fmt.Printf("DOWNRIGHT_UPDATE_PRIVKEY_HEX=%s\n", hex.EncodeToString(priv))
		return
	}

	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "Usage: downright-sign -keygen | downright-sign -key <hex> <file>... | downright-sign -verify -pubkey <hex> <file>...")
		os.Exit(2)
	}

	if *verify {
		pub, err := parsePublicKey(*pubKeyHex)
		if err != nil {
			fmt.Fprintf(os.Stderr, "downright-sign: %v\n", err)
			os.Exit(2)
		}
		for _, path := range flag.Args() {
			if err := verifyFileSignature(pub, path); err != nil {
				fmt.Fprintf(os.Stderr, "downright-sign: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("verified %s.sig\n", path)
		}
		return
	}

	priv, err := parsePrivateKey(*privHex)
	if err != nil {
		fmt.Fprintf(os.Stderr, "downright-sign: %v\n", err)
		os.Exit(2)
	}

	for _, path := range flag.Args() {
		sum, err := sha256File(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "downright-sign: %v\n", err)
			os.Exit(1)
		}
		sig := ed25519.Sign(priv, sum[:])
		sigPath := path + ".sig"
		if err := os.WriteFile(sigPath, []byte(hex.EncodeToString(sig)+"\n"), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "downright-sign: write %s: %v\n", sigPath, err)
			os.Exit(1)
		}
		fmt.Printf("signed %s\n", sigPath)
	}
}

func parsePublicKey(raw string) (ed25519.PublicKey, error) {
	b, err := hex.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("decode public key hex: %w", err)
	}
	if len(b) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("expected %d-byte public key hex, got %d bytes", ed25519.PublicKeySize, len(b))
	}
	return ed25519.PublicKey(b), nil
}

func verifyFileSignature(pub ed25519.PublicKey, path string) error {
	sum, err := sha256File(path)
	if err != nil {
		return err
	}
	sigPath := path + ".sig"
	raw, err := os.ReadFile(sigPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", sigPath, err)
	}
	sig, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		return fmt.Errorf("decode %s: %w", sigPath, err)
	}
	if len(sig) != ed25519.SignatureSize {
		return fmt.Errorf("%s has length %d, want %d bytes", sigPath, len(sig), ed25519.SignatureSize)
	}
	if !ed25519.Verify(pub, sum[:], sig) {
		return fmt.Errorf("%s failed Ed25519 verification", sigPath)
	}
	return nil
}

func parsePrivateKey(raw string) (ed25519.PrivateKey, error) {
	b, err := hex.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("decode private key hex: %w", err)
	}
	switch len(b) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(b), nil
	case ed25519.PrivateKeySize:
		return ed25519.PrivateKey(b), nil
	default:
		return nil, fmt.Errorf("expected 32-byte seed or 64-byte private key hex, got %d bytes", len(b))
	}
}

func sha256File(path string) ([32]byte, error) {
	var zero [32]byte
	f, err := os.Open(path)
	if err != nil {
		return zero, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return zero, err
	}
	copy(zero[:], h.Sum(nil))
	return zero, nil
}
