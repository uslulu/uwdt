package backend

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdio.h>
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

@interface UWDTVKLogin : NSObject <NSWindowDelegate>
@property(nonatomic, strong) WKWebView *webView;
@property(nonatomic, strong) NSTimer *timer;
@end

@implementation UWDTVKLogin
- (void)windowWillClose:(NSNotification *)notification {
	[self.timer invalidate];
	[NSApp terminate:nil];
}

- (void)checkSession {
	[self.webView.configuration.websiteDataStore.httpCookieStore getAllCookies:^(NSArray<NSHTTPCookie *> *cookies) {
		NSString *session = nil;
		NSString *token = nil;
		for (NSHTTPCookie *cookie in cookies) {
			NSString *host = cookie.domain.lowercaseString;
			if ([host hasPrefix:@"."]) host = [host substringFromIndex:1];
			if ([cookie.expiresDate timeIntervalSinceNow] < 0) continue;
			if ([cookie.name isEqualToString:@"remixsid"] &&
			    ([host isEqualToString:@"vk.ru"] || [host isEqualToString:@"vk.com"])) {
				session = cookie.value;
			}
			if ([cookie.name isEqualToString:@"p"] &&
			    ([host isEqualToString:@"login.vk.ru"] || [host isEqualToString:@"login.vk.com"])) {
				token = cookie.value;
			}
		}
		if (session.length == 0 || token.length == 0) return;
		[self.timer invalidate];
		printf("remixsid=%s; p=%s\n", session.UTF8String, token.UTF8String);
		fflush(stdout);
		[NSApp terminate:nil];
	}];
}
@end

static void uwdtRunVKLogin(void) {
	@autoreleasepool {
		[NSApplication sharedApplication];
		[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];

		NSRect frame = NSMakeRect(0, 0, 580, 700);
		NSWindow *window = [[NSWindow alloc] initWithContentRect:frame
			styleMask:(NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskResizable)
			backing:NSBackingStoreBuffered defer:NO];
		UWDTVKLogin *handler = [UWDTVKLogin new];
		window.delegate = handler;
		window.title = @"Вход в VK — UWDT";
		WKWebViewConfiguration *config = [WKWebViewConfiguration new];
		config.websiteDataStore = [WKWebsiteDataStore nonPersistentDataStore];
		handler.webView = [[WKWebView alloc] initWithFrame:frame configuration:config];
		window.contentView = handler.webView;
		[handler.webView loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:@"https://vk.ru/"]]];
		handler.timer = [NSTimer scheduledTimerWithTimeInterval:1 repeats:YES block:^(NSTimer *timer) {
			[handler checkSession];
		}];
		[window center];
		[window makeKeyAndOrderFront:nil];
		[NSApp activateIgnoringOtherApps:YES];
		[NSApp run];
	}
}
*/
import "C"

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

var vkLoginMu sync.Mutex

func vkAccountSupported() bool { return true }

func RunVKAccountWindowDarwin() {
	runtime.LockOSThread()
	C.uwdtRunVKLogin()
}

func openVKAccountLogin() (string, error) {
	if !vkLoginMu.TryLock() {
		return "", errors.New("окно входа VK уже открыто")
	}
	defer vkLoginMu.Unlock()

	executable, err := os.Executable()
	if err != nil {
		return "", errors.New("не удалось открыть окно входа VK")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, executable, "--vk-account-window").Output()
	if err != nil {
		return "", errors.New("не удалось завершить вход в VK")
	}
	return strings.TrimSpace(string(out)), nil
}
