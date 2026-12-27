import Cocoa
import WebKit

final class Probe: NSObject, WKNavigationDelegate {
    var loads = 0
    var started = Date()
    func webView(_ view: WKWebView, didFinish navigation: WKNavigation!) {
        loads += 1
        check(view, attempts: 50)
    }
    func check(_ view: WKWebView, attempts: Int) {
        view.evaluateJavaScript("document.body.innerText.includes('UWDT_TEST_SNAPSHOT')") { result, error in
            if result as? Bool == true {
                print("render \(self.loads): \(Int(Date().timeIntervalSince(self.started)*1000)) ms")
                if self.loads == 2 { exit(0) }
                self.started = Date()
                view.reload()
            } else if attempts == 0 {
                print("Snapshot missing")
                exit(1)
            } else {
                DispatchQueue.main.asyncAfter(deadline: .now()+0.1) { self.check(view, attempts: attempts-1) }
            }
        }
    }
}

let app = NSApplication.shared
app.setActivationPolicy(.prohibited)
let config = WKWebViewConfiguration()
config.websiteDataStore = .nonPersistent()
let view = WKWebView(frame: NSRect(x:0,y:0,width:900,height:700), configuration:config)
let probe = Probe()
view.navigationDelegate = probe
view.load(URLRequest(url:URL(string:"http://127.0.0.1:\(Int(CommandLine.arguments[1])!)/")!))
DispatchQueue.main.asyncAfter(deadline: .now()+20) { exit(2) }
app.run()
