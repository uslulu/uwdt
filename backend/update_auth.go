package backend

import (
	"crypto/ed25519"
	"errors"
	"io"
	"net/http"
	"time"

	"pwdtt/internal/releaseauth"
)

func authenticateUpdate(info *UpdateInfo) error {
	if !validReleaseSource(info, assetMarker()) {
		return errors.New("неверный адрес архива или подписи UWDT")
	}
	pub, err := releaseauth.PublicKey()
	if err != nil || pub == nil {
		return err
	}
	return verifyUpdateSignature(&http.Client{Timeout: 12 * time.Second}, pub, info, assetMarker())
}

func verifyUpdateSignature(client *http.Client, pub ed25519.PublicKey, info *UpdateInfo, marker string) error {
	name := "UWDT-" + marker + ".zip"
	if info.signatureURL == "" {
		return errors.New("у обновления нет подписи издателя")
	}
	msg, err := releaseauth.Message(info.Version, name, info.SHA256)
	if err != nil {
		return err
	}
	resp, err := client.Get(info.signatureURL)
	if err != nil {
		return errors.New("не удалось загрузить подпись обновления")
	}
	defer resp.Body.Close()
	sig, err := io.ReadAll(io.LimitReader(resp.Body, ed25519.SignatureSize+1))
	if resp.StatusCode != http.StatusOK || err != nil || len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, msg, sig) {
		return errors.New("подпись обновления не прошла проверку")
	}
	return nil
}

func validReleaseSource(info *UpdateInfo, marker string) bool {
	if !validReleaseVersion(info.Version) {
		return false
	}
	base := "https://github.com/" + UpdateRepo + "/releases/download/"
	name := "/UWDT-" + marker + ".zip"
	return (info.URL == base+"v"+info.Version+name || info.URL == base+info.Version+name) && (info.signatureURL == "" || info.signatureURL == info.URL+".sig")
}
