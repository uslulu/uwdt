// Package releaseauth defines the signed UWDT desktop update format.
package releaseauth

import (
	"crypto/ed25519"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

//go:embed public.key
var pinned string

// Only an explicit legacy build permits unsigned releases. Never read a
// verification key or policy from the server or user preferences.
func PublicKey() (ed25519.PublicKey, error) { return parseKey(strings.TrimSpace(pinned)) }
func parseKey(value string) (ed25519.PublicKey, error) {
	if value == "legacy-sha256" {
		return nil, nil
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(value)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, errors.New("неверный встроенный ключ обновлений")
	}
	return raw, nil
}

func Message(version, asset, digest string) ([]byte, error) {
	hash, err := hex.DecodeString(digest)
	if err != nil || len(hash) != 32 || version == "" || asset == "" || strings.ContainsAny(version+asset, "\x00\r\n") {
		return nil, errors.New("неверные данные обновления")
	}
	return []byte("UWDT release v1\n" + version + "\n" + asset + "\n" + strings.ToLower(digest) + "\n"), nil
}
