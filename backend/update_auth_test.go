package backend

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pwdtt/internal/releaseauth"
)

func TestSignedUpdate(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	digest := strings.Repeat("ab", 32)
	msg, err := releaseauth.Message("1.2.3", "UWDT-macos-arm64.zip", digest)
	if err != nil {
		t.Fatal(err)
	}
	sig := ed25519.Sign(key, msg)
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	mux.HandleFunc("/releases", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `[{"tag_name":"v1.2.3","assets":[{"name":"old-UWDT-macos-arm64.zip","browser_download_url":"wrong"},{"name":"UWDT-macos-arm64.zip.sig","browser_download_url":"%s/sig"},{"name":"UWDT-macos-arm64.zip","browser_download_url":"%s/archive","digest":"sha256:%s"}]}]`, srv.URL, srv.URL, digest)
	})
	mux.HandleFunc("/sig", func(w http.ResponseWriter, r *http.Request) { w.Write(sig) })
	mux.HandleFunc("/long", func(w http.ResponseWriter, r *http.Request) { w.Write(sig); w.Write([]byte{0}) })
	info, err := checkUpdate(srv.Client(), srv.URL+"/releases", "1.2.2", "macos-arm64")
	if err != nil || info.URL != srv.URL+"/archive" {
		t.Fatalf("metadata: %v", err)
	}
	verify := func(i UpdateInfo, marker string) error { return verifyUpdateSignature(srv.Client(), pub, &i, marker) }
	if err = verify(*info, "macos-arm64"); err != nil {
		t.Fatal(err)
	}
	if verify(*info, "macos-amd64") == nil {
		t.Fatal("wrong platform")
	}
	for _, change := range []func(*UpdateInfo){
		func(i *UpdateInfo) { i.SHA256 = strings.Repeat("00", 32) },
		func(i *UpdateInfo) { i.Version = "2.0.0" },
		func(i *UpdateInfo) { i.signatureURL = "" },
		func(i *UpdateInfo) { i.signatureURL = srv.URL + "/long" },
		func(i *UpdateInfo) { i.signatureURL = srv.URL + "/missing" },
	} {
		c := *info
		change(&c)
		if verify(c, "macos-arm64") == nil {
			t.Fatal("accepted invalid update")
		}
	}
}

func TestUpdateSource(t *testing.T) {
	const url = "https://github.com/uslulu/uwdt/releases/download/v1.2.3/UWDT-macos-arm64.zip"
	info := UpdateInfo{Version: "1.2.3", URL: url, signatureURL: url + ".sig"}
	if !validReleaseSource(&info, "macos-arm64") {
		t.Fatal("release rejected")
	}
	for _, bad := range []string{"https://example.test/a", "http://127.0.0.1/a", url + "?other", strings.Replace(url, "1.2.3", "1.2.4", 1)} {
		i := info
		i.signatureURL = bad + ".sig"
		if validReleaseSource(&i, "macos-arm64") {
			t.Fatal("accepted foreign signature")
		}
		i.URL = bad
		if validReleaseSource(&i, "macos-arm64") {
			t.Fatal("accepted foreign archive")
		}
	}
}
