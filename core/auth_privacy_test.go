package core

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
)

func TestAuthDiagnosticsOmitSecrets(t *testing.T) {
	_, pairErr := parseVKCredentialsEnv(":SECRET")
	_, responseErr := parseCaptchaV2Check(map[string]any{"response": map[string]any{"token": "SECRET"}})
	requestErr := vkRequestFailure(context.Background(), &url.Error{Op: "POST", URL: "https://example.invalid/?access_token=SECRET", Err: errors.New("connection failed")})
	for _, err := range []error{pairErr, responseErr, requestErr, &VkCaptchaError{CaptchaSid: "SECRET", SessionToken: "SECRET", ErrorMsg: "SECRET"}} {
		if err == nil || strings.Contains(err.Error(), "SECRET") {
			t.Fatal("missing error or disclosed secret")
		}
	}
	if _, err := readAuthResponse(strings.NewReader(strings.Repeat("x", (4<<20)+1))); err == nil {
		t.Fatal("oversized response accepted")
	}
}
