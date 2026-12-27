package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"pwdtt/internal/releaseauth"
)

func TestSign(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	encoded := base64.StdEncoding.EncodeToString(key.Seed())
	files := []string{"UWDT-windows-amd64.zip", "UWDT-macos-amd64.zip", "UWDT-macos-arm64.zip"}
	for _, name := range files {
		if err = os.WriteFile(filepath.Join(dir, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if sign(pub, "", "1.2.3", dir) == nil || sign(nil, encoded, "1.2.3", dir) == nil {
		t.Fatal("accepted incomplete configuration")
	}
	if err = sign(pub, encoded, "1.2.3", dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		sig, err := os.ReadFile(filepath.Join(dir, name+".sig"))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(name))
		msg, err := releaseauth.Message("1.2.3", name, hex.EncodeToString(sum[:]))
		if err != nil || !ed25519.Verify(pub, msg, sig) {
			t.Fatal(name)
		}
	}
}
