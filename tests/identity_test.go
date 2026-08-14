package tests

import (
	"crypto/ed25519"
	"os"
	"path/filepath"
	"testing"
	"toy-blockchain/node"
)

func TestKeyGeneration(t *testing.T) {
	kp, err := node.GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair failed: %v", err)
	}
	if len(kp.PublicKey) != ed25519.PublicKeySize {
		t.Errorf("public key wrong size: got %d, want %d", len(kp.PublicKey), ed25519.PublicKeySize)
	}
	if len(kp.PrivateKey) != ed25519.PrivateKeySize {
		t.Errorf("private key wrong size: got %d, want %d", len(kp.PrivateKey), ed25519.PrivateKeySize)
	}
}

func TestKeyUniqueness(t *testing.T) {
	kp1, _ := node.GenerateKeyPair()
	kp2, _ := node.GenerateKeyPair()
	if string(kp1.PublicKey) == string(kp2.PublicKey) {
		t.Error("two generated key pairs should not have the same public key")
	}
	if string(kp1.PrivateKey) == string(kp2.PrivateKey) {
		t.Error("two generated key pairs should not have the same private key")
	}
}

func TestKeySaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity.json")

	original, err := node.GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair failed: %v", err)
	}
	if err := node.SaveKeyPair(original, path); err != nil {
		t.Fatalf("SaveKeyPair failed: %v", err)
	}
	loaded, err := node.LoadKeyPair(path)
	if err != nil {
		t.Fatalf("LoadKeyPair failed: %v", err)
	}
	if string(original.PublicKey) != string(loaded.PublicKey) {
		t.Error("public key mismatch after round trip")
	}
	if string(original.PrivateKey) != string(loaded.PrivateKey) {
		t.Error("private key mismatch after round trip")
	}
}

func TestLoadInvalidKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity.json")

	if err := os.WriteFile(path, []byte(`{"public_key":"notvalidhex!!","private_key":"notvalidhex!!"}`), 0600); err != nil {
		t.Fatalf("failed to write corrupt file: %v", err)
	}
	_, err := node.LoadKeyPair(path)
	if err == nil {
		t.Error("expected error loading corrupt identity file, got nil")
	}
}
