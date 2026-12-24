package backend

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	ole "github.com/go-ole/go-ole"
	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/pkg/webview2"
	"golang.org/x/sys/windows"
)

var vkLoginMu sync.Mutex

func vkAccountSupported() bool { return true }

func openVKAccountLogin() (string, error) {
	if !vkLoginMu.TryLock() {
		return "", errors.New("окно входа VK уже открыто")
	}
	defer vkLoginMu.Unlock()
	executable, err := os.Executable()
	if err != nil {
		return "", errors.New("не удалось открыть окно входа VK")
	}
	profile, err := os.MkdirTemp("", "uwdt-vk-login-")
	if err != nil {
		return "", errors.New("не удалось создать временный профиль VK")
	}
	defer os.RemoveAll(profile)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	output, err := exec.CommandContext(ctx, executable, "--vk-account-window", profile).Output()
	if err != nil {
		return "", errors.New("не удалось завершить вход в VK через WebView2")
	}
	return strings.TrimSpace(string(output)), nil
}

type vkCookiePair struct {
	sid, token string
}

type vkCookieQuery struct {
	pending bool
	session vkCookiePair
	handler *webview2.ICoreWebView2GetCookiesCompletedHandler
}

var vkCookieHandlerIID = webview2.NewGUID("{5A4F5069-5C15-47C3-8646-F4DE1C116670}")
var vkUnknownIID = webview2.NewGUID("{00000000-0000-0000-C000-000000000046}")

func (q *vkCookieQuery) QueryInterface(iid, out uintptr) uintptr {
	if out == 0 {
		return 0x80004003
	}
	target := (**webview2.ICoreWebView2GetCookiesCompletedHandler)(unsafe.Pointer(out))
	*target = nil
	if iid == 0 {
		return 0x80004002
	}
	requested := (*webview2.GUID)(unsafe.Pointer(iid))
	if *requested != *vkCookieHandlerIID && *requested != *vkUnknownIID {
		return 0x80004002
	}
	*target = q.handler
	return 0
}

func (q *vkCookieQuery) AddRef() uintptr  { return 1 }
func (q *vkCookieQuery) Release() uintptr { return 1 }

func (q *vkCookieQuery) GetCookiesCompleted(status uintptr, list *webview2.ICoreWebView2CookieList) uintptr {
	defer func() { q.pending = false }()
	if status != 0 || list == nil {
		return 0
	}
	count, err := list.GetCount()
	if err != nil {
		return 0
	}
	pairs := map[string]*vkCookiePair{"vk.ru": {}, "vk.com": {}}
	for i := uint32(0); i < count; i++ {
		cookie, err := list.GetValueAtIndex(i)
		if err != nil || cookie == nil {
			continue
		}
		name, _ := cookie.GetName()
		domain, _ := cookie.GetDomain()
		domain = strings.TrimPrefix(strings.ToLower(domain), ".")
		if pair := pairs[domain]; name == "remixsid" && pair != nil {
			pair.sid, _ = cookie.GetValue()
		}
		if pair := pairs[strings.TrimPrefix(domain, "login.")]; name == "p" && strings.HasPrefix(domain, "login.") && pair != nil {
			pair.token, _ = cookie.GetValue()
		}
		cookie.Vtbl.Release.Call(uintptr(unsafe.Pointer(cookie)))
	}
	for _, host := range []string{"vk.ru", "vk.com"} {
		if pair := pairs[host]; pair.sid != "" && pair.token != "" {
			q.session = *pair
			break
		}
	}
	return 0
}

// winLoginMessage matches Win32 MSG on both 32- and 64-bit Windows.
type winLoginMessage struct {
	hwnd           uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	x, y           int32
	private        uint32
}

func RunVKAccountWindowWindows(profile string) {
	entries, err := os.ReadDir(profile)
	if err != nil || len(entries) != 0 {
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		if result, ok := err.(*ole.OleError); !ok || result.Code() != 1 {
			return
		}
	}
	defer ole.CoUninitialize()

	user32 := windows.NewLazySystemDLL("user32.dll")
	create := user32.NewProc("CreateWindowExW")
	destroy := user32.NewProc("DestroyWindow")
	isWindow := user32.NewProc("IsWindow")
	peek := user32.NewProc("PeekMessageW")
	translate := user32.NewProc("TranslateMessage")
	dispatch := user32.NewProc("DispatchMessageW")
	class, _ := windows.UTF16PtrFromString("STATIC")
	title, _ := windows.UTF16PtrFromString("Вход в VK — UWDT")
	const useDefault = 0x80000000
	const windowStyle = 0x10CA0000 // WS_VISIBLE | WS_CAPTION | WS_SYSMENU | WS_MINIMIZEBOX
	hwnd, _, _ := create.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)),
		windowStyle, useDefault, useDefault, 580, 720, 0, 0, 0, 0)
	if hwnd == 0 {
		return
	}
	defer destroy.Call(hwnd)

	view := edge.NewChromium()
	view.DataPath = profile
	if !view.Embed(hwnd) || view.GetController() == nil {
		return
	}
	controller := view.GetController()
	query := &vkCookieQuery{}
	defer func() {
		view.ShuttingDown()
		_ = (*webview2.ICoreWebView2Controller)(unsafe.Pointer(controller)).Close()
		runtime.KeepAlive(query)
	}()
	view.SetGlobalPermission(edge.CoreWebView2PermissionStateDeny)
	settings, err := view.GetSettings()
	if err != nil || settings.PutIsWebMessageEnabled(false) != nil || settings.PutAreDevToolsEnabled(false) != nil {
		return
	}
	coreView, err := controller.GetCoreWebView2()
	if err != nil || coreView == nil {
		return
	}
	defer coreView.Release()
	// Both packages wrap the same COM interface. The generated WebView2 binding
	// provides the asynchronous GetCookies signature.
	api := (*webview2.ICoreWebView2)(unsafe.Pointer(coreView)).GetICoreWebView2_2()
	if api == nil {
		return
	}
	defer api.Vtbl.Release.Call(uintptr(unsafe.Pointer(api)))
	manager, err := api.GetCookieManager()
	if err != nil || manager == nil {
		return
	}
	defer manager.Vtbl.Release.Call(uintptr(unsafe.Pointer(manager)))

	view.Resize()
	view.Navigate("https://vk.ru/")
	query.handler = webview2.NewICoreWebView2GetCookiesCompletedHandler(query)
	var next time.Time
	for {
		var message winLoginMessage
		for {
			queued, _, _ := peek.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0, 1)
			if queued == 0 {
				break
			}
			if message.message == 0x0012 {
				return
			} // WM_QUIT
			translate.Call(uintptr(unsafe.Pointer(&message)))
			dispatch.Call(uintptr(unsafe.Pointer(&message)))
		}
		if alive, _, _ := isWindow.Call(hwnd); alive == 0 {
			return
		}
		if now := time.Now(); !now.Before(next) {
			next = now.Add(time.Second)
			view.Resize()
			if pair := query.session; pair.sid != "" && pair.token != "" {
				fmt.Printf("remixsid=%s; p=%s\n", pair.sid, pair.token)
				return
			}
			if !query.pending {
				query.pending = true
				// The profile is dedicated to this login. The callback keeps only
				// the two VK cookies needed for the authenticated call exchange.
				if err := manager.GetCookies("", query.handler); err != nil {
					query.pending = false
				}
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
}
