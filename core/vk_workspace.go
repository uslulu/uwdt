package core

// WorkSpace guest call exchange adapted from anton48/vk-turn-proxy-ios
// v1.0-build508, pkg/proxy/creds_workspace*.go (GPL-3.0).
import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

const workspaceLinkPrefix = "https://calls.myteam.mail.ru/join/"
const workspaceAPI = "https://u.myteam.vmailru.net/api/v150/"
const workspaceCallsAPI = "https://calls.okcdn.ru"

var workspaceCodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func workspaceCode(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.User != nil || !strings.EqualFold(u.Host, "calls.myteam.mail.ru") {
		return ""
	}
	code, ok := strings.CutPrefix(u.EscapedPath(), "/join/")
	if ok && workspaceCodePattern.MatchString(code) {
		return code
	}
	return ""
}

var workspaceHTTP = &http.Client{
	Timeout:       12 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func workspaceRequest(ctx context.Context, endpoint, contentType string, body []byte, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Origin", "https://myteam.mail.ru")
	req.Header.Set("Referer", "https://myteam.mail.ru/")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/146.0.0.0 Safari/537.36")
	resp, err := workspaceHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<20)).Decode(result); err != nil {
		return fmt.Errorf("неожиданный ответ API")
	}
	return nil
}

func workspaceRPC(ctx context.Context, method string, params map[string]any, result any) error {
	params["reqId"] = uuid.NewString()
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return workspaceRequest(ctx, workspaceAPI+"rapi/"+method, "application/json", body, result)
}

type workspaceSession struct {
	Token string
	Key   string
}

type workspaceAnswer struct {
	ErrorCode  int    `json:"error_code"`
	SessionKey string `json:"session_key"`
	ID         string `json:"id"`
	JoinLink   string `json:"join_link"`
	Turn       struct {
		User     string   `json:"username"`
		Password string   `json:"credential"`
		URLs     []string `json:"urls"`
	} `json:"turn_server"`
}

func (s workspaceSession) call(ctx context.Context, method string, form url.Values) (workspaceAnswer, error) {
	form.Set("method", method)
	form.Set("format", "JSON")
	form.Set("application_key", "CIAPPDKGDIHBABABA")
	if s.Key != "" {
		form.Set("session_key", s.Key)
	}
	var answer workspaceAnswer
	if err := workspaceRequest(ctx, workspaceCallsAPI+"/fb.do", "application/x-www-form-urlencoded", []byte(form.Encode()), &answer); err != nil {
		return answer, fmt.Errorf("VK WorkSpace %s: %w", method, err)
	}
	if answer.ErrorCode != 0 {
		return answer, fmt.Errorf("VK WorkSpace %s: код ошибки %d", method, answer.ErrorCode)
	}
	return answer, nil
}

func openWorkspaceSession(ctx context.Context, scope string) (workspaceSession, error) {
	var guest struct {
		Status struct {
			Code int `json:"code"`
		} `json:"status"`
		Results struct {
			Token string          `json:"token"`
			SN    string          `json:"sn"`
			TS    json.RawMessage `json:"ts"`
		} `json:"results"`
	}
	err := workspaceRPC(ctx, "auth/guest", map[string]any{
		"params": map[string]any{"name": "UWDT", "scopes": []string{"calls/" + scope}},
	}, &guest)
	if err != nil {
		return workspaceSession{}, fmt.Errorf("вход гостя VK WorkSpace: %w", err)
	}
	g := guest.Results
	if guest.Status.Code != 20000 || g.Token == "" || g.SN == "" || len(g.TS) == 0 || string(g.TS) == "null" {
		return workspaceSession{}, fmt.Errorf("VK WorkSpace не выдал сессию гостя (код %d)", guest.Status.Code)
	}
	device := strings.ReplaceAll(uuid.NewString(), "-", "")
	form := url.Values{
		"k": {"ic1zmlWFTdkiTnkL"}, "view": {"online"}, "clientName": {"webVKTeams"},
		"language": {"en-US"}, "sessionTimeout": {"2592000"},
		"assertCaps": {"094613584C7F11D18222444553540000,0946135C4C7F11D18222444553540000,0946135b4c7f11d18222444553540000,0946135E4C7F11D18222444553540000"},
		"events":     {"myInfo,presence,buddylist,typing,hist,webrtcMsg"},
		"a":          {g.Token}, "ts": {strings.Trim(string(g.TS), "\"")}, "userSn": {g.SN}, "deviceId": {device},
	}
	var started struct {
		Response struct {
			Data struct {
				ID string `json:"aimsid"`
			} `json:"data"`
		} `json:"response"`
	}
	if err := workspaceRequest(ctx, workspaceAPI+"wim/aim/startSession", "application/x-www-form-urlencoded", []byte(form.Encode()), &started); err != nil {
		return workspaceSession{}, fmt.Errorf("сессия VK WorkSpace: %w", err)
	}
	if started.Response.Data.ID == "" {
		return workspaceSession{}, fmt.Errorf("VK WorkSpace не подтвердил сессию гостя")
	}
	var auth struct {
		Status struct {
			Code int `json:"code"`
		} `json:"status"`
		Results struct {
			Token  string `json:"token"`
			Server string `json:"apiServer"`
		} `json:"results"`
	}
	if err := workspaceRPC(ctx, "okcalls/getAuthToken", map[string]any{"aimsid": started.Response.Data.ID}, &auth); err != nil {
		return workspaceSession{}, fmt.Errorf("токен звонка VK WorkSpace: %w", err)
	}
	if auth.Status.Code != 20000 || auth.Results.Token == "" || strings.TrimRight(auth.Results.Server, "/") != workspaceCallsAPI {
		return workspaceSession{}, fmt.Errorf("VK WorkSpace не выдал токен для известного сервера звонков (код %d)", auth.Status.Code)
	}
	session := workspaceSession{Token: auth.Results.Token}
	data, err := json.Marshal(map[string]any{"auth_token": session.Token, "device_id": device, "version": 3, "client_version": 1.1, "client_type": "SDK_JS"})
	if err != nil {
		return workspaceSession{}, err
	}
	answer, err := session.call(ctx, "auth.anonymLogin", url.Values{"session_data": {string(data)}})
	if err != nil {
		return workspaceSession{}, err
	}
	if answer.SessionKey == "" {
		return workspaceSession{}, fmt.Errorf("VK WorkSpace не выдал ключ звонка")
	}
	session.Key = answer.SessionKey
	return session, nil
}

func (s workspaceSession) leave(id string) {
	if id == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = s.call(ctx, "vchat.hangupConversation", url.Values{"conversationId": {id}, "reason": {"HUNGUP"}})
}

func fetchWorkspaceTURN(ctx context.Context, code string) (string, string, []string, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	session, err := openWorkspaceSession(ctx, code)
	if err != nil {
		return "", "", nil, err
	}
	answer, err := session.call(ctx, "vchat.joinConversationByLink", url.Values{
		"joinLink": {code}, "anonymToken": {session.Token}, "isVideo": {"false"}, "protocolVersion": {"6"}, "capabilities": {"253F"},
	})
	if err != nil {
		return "", "", nil, err
	}
	go session.leave(answer.ID)
	var addrs []string
	for _, raw := range answer.Turn.URLs {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "turn" && u.Scheme != "turns") {
			continue
		}
		if _, _, err := net.SplitHostPort(u.Opaque); err == nil {
			addrs = append(addrs, u.Opaque)
		}
	}
	if answer.Turn.User == "" || answer.Turn.Password == "" || len(addrs) == 0 {
		return "", "", nil, fmt.Errorf("VK WorkSpace не выдал адреса и данные доступа TURN")
	}
	return answer.Turn.User, answer.Turn.Password, addrs, nil
}

func CreateWorkspaceCall(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	session, err := openWorkspaceSession(ctx, strings.ReplaceAll(uuid.NewString(), "-", "")[:12])
	if err != nil {
		return "", err
	}
	id := uuid.NewString()
	answer, err := session.call(ctx, "vchat.startConversation", url.Values{
		"anonymToken": {session.Token}, "conversationId": {id}, "isVideo": {"false"}, "protocolVersion": {"6"}, "createJoinLink": {"true"},
	})
	if answer.ID != "" {
		id = answer.ID
	}
	session.leave(id)
	if err != nil {
		return "", err
	}
	code := answer.JoinLink
	if !workspaceCodePattern.MatchString(code) {
		code = workspaceCode(code)
	}
	if code == "" {
		return "", fmt.Errorf("VK WorkSpace не вернул ссылку на звонок")
	}
	return workspaceLinkPrefix + code, nil
}

// Generated links belong only to this connection's worker groups.
func (tp *TurnParams) ensureCallLink(ctx context.Context, create func(context.Context) (string, error)) error {
	if len(tp.Hashes) != 0 {
		return nil
	}
	link, err := create(ctx)
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	tp.Hashes = []string{link}
	return nil
}
