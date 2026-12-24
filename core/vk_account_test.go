package core

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type vkAccountTestTransport func(*http.Request) (*http.Response, error)

func (f vkAccountTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestVKAccountTURNExchange(t *testing.T) {
	const session = "remixsid=fake; p=fake"
	steps := []struct {
		host, method, bearer, body string
	}{
		{"login.vk.ru", "", "", `{"data":{"access_token":"web-token"}}`},
		{"api.vk.ru", "", "Bearer web-token", `{"response":{"settings":{"public_key":"call-app"}}}`},
		{"api.vk.ru", "", "Bearer web-token", `{"response":{"token":"call-token","api_base_url":"https://calls.okcdn.ru"}}`},
		{"calls.okcdn.ru", "auth.anonymLogin", "", `{"session_key":"call-session"}`},
		{"calls.okcdn.ru", "vchat.joinConversationByLink", "", `{"turn_server":{"username":"turn-user","credential":"turn-pass","urls":["turn:relay.example:3478?transport=udp"]}}`},
	}

	step := 0
	client := &http.Client{Transport: vkAccountTestTransport(func(req *http.Request) (*http.Response, error) {
		if step >= len(steps) {
			t.Fatal("unexpected extra request")
		}
		want := steps[step]
		step++
		if err := req.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if req.URL.Host != want.host || req.Form.Get("method") != want.method || req.Header.Get("Authorization") != want.bearer {
			t.Fatalf("unexpected destination, method or authorization at step %d", step)
		}
		wantCookie := session
		if want.host == "calls.okcdn.ru" {
			wantCookie = ""
		}
		if req.Header.Get("Cookie") != wantCookie {
			t.Fatalf("unexpected session cookie at step %d", step)
		}
		if step == 5 && (req.Form.Get("joinLink") != "call-link" || req.Form.Get("session_key") != "call-session") {
			t.Fatal("join must carry the call link and logged-in session key")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(want.body))}, nil
	})}

	user, pass, addrs, err := fetchVKAccountTURNWithClient(context.Background(), client, "call-link", session)
	if err != nil || step != len(steps) || user != "turn-user" || pass != "turn-pass" || len(addrs) != 1 || addrs[0] != "relay.example:3478" {
		t.Fatalf("account exchange failed at step %d: %v", step, err)
	}
}
