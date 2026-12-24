package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

var errVKAccountExpired = errors.New("сессия VK недействительна: войдите заново в настройках UWDT")

// The authenticated call exchange follows anton48/vk-turn-proxy-ios
// (GPL-3.0, pkg/proxy/creds_vkcookie.go, v1.0-build502).
func fetchVKAccountTURN(ctx context.Context, link, cookies string) (string, string, []string, error) {
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	return fetchVKAccountTURNWithClient(ctx, client, link, cookies)
}

func fetchVKAccountTURNWithClient(ctx context.Context, client *http.Client, link, cookies string) (string, string, []string, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	post := func(stage, endpoint string, form url.Values, bearer string, withCookies bool, dst any) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
		if err != nil {
			return fmt.Errorf("%s: некорректный адрес API", stage)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", "https://vk.ru")
		req.Header.Set("Referer", "https://vk.ru/")
		req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/146.0.0.0 Safari/537.36")
		if withCookies {
			req.Header.Set("Cookie", cookies)
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("%s: запрос VK не выполнен", stage)
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return errVKAccountExpired
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("%s: HTTP %d", stage, resp.StatusCode)
		}
		if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<20)).Decode(dst); err != nil {
			return fmt.Errorf("%s: неожиданный ответ API", stage)
		}
		return nil
	}

	var web struct {
		Data struct {
			Token string `json:"access_token"`
		} `json:"data"`
	}
	if err := post("web_token", "https://login.vk.ru/?act=web_token",
		url.Values{"version": {"1"}, "app_id": {"6287487"}}, "", true, &web); err != nil {
		return "", "", nil, err
	}
	if web.Data.Token == "" {
		return "", "", nil, errVKAccountExpired
	}
	var settings struct {
		Response struct {
			Key      string `json:"public_key"`
			Settings struct {
				Key string `json:"public_key"`
			} `json:"settings"`
		} `json:"response"`
	}
	if err := post("calls.getSettings", "https://api.vk.ru/method/calls.getSettings",
		url.Values{"v": {"5.280"}}, web.Data.Token, true, &settings); err != nil {
		return "", "", nil, err
	}
	key := settings.Response.Settings.Key
	if key == "" {
		key = settings.Response.Key
	}
	if key == "" {
		key = "CGMMEJLGDIHBABABA"
	}
	var call struct {
		Response struct {
			Token string `json:"token"`
			Base  string `json:"api_base_url"`
		} `json:"response"`
		Error struct {
			Code int `json:"error_code"`
		} `json:"error"`
	}
	if err := post("messages.getCallToken", "https://api.vk.ru/method/messages.getCallToken",
		url.Values{"v": {"5.280"}, "env": {"production"}}, web.Data.Token, true, &call); err != nil {
		return "", "", nil, err
	}
	if call.Error.Code == 5 {
		return "", "", nil, errVKAccountExpired
	}
	if call.Response.Token == "" {
		return "", "", nil, fmt.Errorf("messages.getCallToken: VK не выдал токен звонка (код %d)", call.Error.Code)
	}
	endpoint, err := url.Parse(call.Response.Base)
	if err != nil || endpoint.Scheme != "https" || endpoint.User != nil ||
		(endpoint.Host != "calls.okcdn.ru" && endpoint.Host != "api.ok.ru") {
		return "", "", nil, errors.New("VK вернул неизвестный сервер звонков")
	}
	endpoint.Path = strings.TrimRight(endpoint.Path, "/")
	if !strings.HasSuffix(endpoint.Path, "/fb.do") {
		endpoint.Path += "/fb.do"
	}

	sessionData, err := json.Marshal(map[string]any{
		"version": 3, "device_id": uuid.NewString(), "client_version": "1.1",
		"client_type": "SDK_JS", "auth_token": call.Response.Token,
	})
	if err != nil {
		return "", "", nil, err
	}
	var login struct {
		Session string `json:"session_key"`
	}
	if err := post("auth.anonymLogin", endpoint.String(), url.Values{
		"method": {"auth.anonymLogin"}, "application_key": {key},
		"format": {"JSON"}, "session_data": {string(sessionData)},
	}, "", false, &login); err != nil {
		return "", "", nil, err
	}
	if login.Session == "" {
		return "", "", nil, errors.New("auth.anonymLogin: сервер не выдал сессию звонка")
	}

	var join struct {
		Turn struct {
			User string   `json:"username"`
			Pass string   `json:"credential"`
			URLs []string `json:"urls"`
		} `json:"turn_server"`
	}
	if err := post("vchat.joinConversationByLink", endpoint.String(), url.Values{
		"method": {"vchat.joinConversationByLink"}, "session_key": {login.Session},
		"application_key": {key}, "format": {"JSON"}, "joinLink": {link},
		"isVideo": {"false"}, "isAudio": {"false"}, "protocolVersion": {"5"}, "capabilities": {"2F7F"},
	}, "", false, &join); err != nil {
		return "", "", nil, err
	}
	var addrs []string
	for _, raw := range join.Turn.URLs {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "turn" && u.Scheme != "turns") {
			continue
		}
		if _, _, err := net.SplitHostPort(u.Opaque); err == nil {
			addrs = append(addrs, u.Opaque)
		}
	}
	if join.Turn.User == "" || join.Turn.Pass == "" || len(addrs) == 0 {
		return "", "", nil, errors.New("VK не выдал TURN-данные: проверьте доступ аккаунта к звонку")
	}
	return join.Turn.User, join.Turn.Pass, addrs, nil
}
