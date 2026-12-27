// signrelease signs the three desktop archives in the release staging directory.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"pwdtt/internal/releaseauth"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: signrelease vX.Y.Z directory")
		os.Exit(2)
	}
	pub, err := releaseauth.PublicKey()
	if err == nil {
		seed := os.Getenv("UWDT_RELEASE_SEED")
		if pub == nil && seed == "" {
			fmt.Println("Legacy build: SHA-256 only")
			return
		}
		err = sign(pub, seed, strings.TrimPrefix(os.Args[1], "v"), os.Args[2])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func sign(pub ed25519.PublicKey, encoded, version, dir string) error {
	seed, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(seed) != ed25519.SeedSize {
		return errors.New("missing or invalid release signing seed")
	}
	key := ed25519.NewKeyFromSeed(seed)
	if !pub.Equal(key.Public()) {
		return errors.New("release key does not match pinned key")
	}
	for _, platform := range []string{"windows-amd64", "macos-arm64", "macos-amd64"} {
		name := "UWDT-" + platform + ".zip"
		path := filepath.Join(dir, name)
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil {
			return err
		}
		msg, err := releaseauth.Message(version, name, hex.EncodeToString(h.Sum(nil)))
		if err != nil {
			return err
		}
		if err = os.WriteFile(path+".sig", ed25519.Sign(key, msg), 0644); err != nil {
			return err
		}
	}
	return nil
}
