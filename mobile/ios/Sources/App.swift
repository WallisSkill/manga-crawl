import UIKit
import WebKit

/// Shows the frontend the Go backend serves on the loopback interface
final class WebController: UIViewController, WKNavigationDelegate, WKScriptMessageHandler {
    private var web: WKWebView!
    private var fullscreen = false

    override var prefersStatusBarHidden: Bool { fullscreen }
    override var prefersHomeIndicatorAutoHidden: Bool { fullscreen }
    override var preferredStatusBarStyle: UIStatusBarStyle { .lightContent }

    override func viewDidLoad() {
        super.viewDidLoad()
        let background = UIColor(red: 6 / 255, green: 6 / 255, blue: 10 / 255, alpha: 1)
        view.backgroundColor = background

        let config = WKWebViewConfiguration()
        config.userContentController.add(self, name: "wis")
        web = WKWebView(frame: view.bounds, configuration: config)
        web.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        web.navigationDelegate = self
        web.isOpaque = false
        web.backgroundColor = background
        // the page keeps itself off the notch, with the safe area insets
        web.scrollView.contentInsetAdjustmentBehavior = .never
        web.scrollView.bounces = false
        view.addSubview(web)

        UIDevice.current.isBatteryMonitoringEnabled = true
        for name in [UIDevice.batteryLevelDidChangeNotification, UIDevice.batteryStateDidChangeNotification] {
            NotificationCenter.default.addObserver(self, selector: #selector(reportBattery), name: name, object: nil)
        }

        let files = FileManager.default
        let data = files.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
        let downloads = files.urls(for: .documentDirectory, in: .userDomainMask)[0]
        try? files.createDirectory(at: data, withIntermediateDirectories: true)
        let started = data.path.withCString { d in
            downloads.path.withCString { w in
                WisStart(UnsafeMutablePointer(mutating: d), UnsafeMutablePointer(mutating: w))
            }
        }
        guard let started else { return }
        let address = String(cString: started)
        free(started)
        if let url = URL(string: address), !address.isEmpty {
            web.load(URLRequest(url: url))
        }
    }

    // only the app's own pages load here; a link goes to the browser
    func webView(
        _ webView: WKWebView, decidePolicyFor action: WKNavigationAction,
        decisionHandler: @escaping (WKNavigationActionPolicy) -> Void
    ) {
        guard let url = action.request.url, url.host != "127.0.0.1", url.scheme != "about" else {
            decisionHandler(.allow)
            return
        }
        browse(url)
        decisionHandler(.cancel)
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        reportBattery()
    }

    // the reader shows it in full screen, where the status bar is hidden
    @objc private func reportBattery() {
        let device = UIDevice.current
        guard device.batteryLevel >= 0 else { return }
        let charging = device.batteryState == .charging || device.batteryState == .full
        web.evaluateJavaScript(
            "window.wisBattery={level:\(device.batteryLevel),charging:\(charging)};window.dispatchEvent(new Event('wisbattery'))")
    }

    // iOS ends the page's process of an app left in the background for long
    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        webView.reload()
    }

    private func browse(_ url: URL) {
        if url.scheme == "https" || url.scheme == "http" {
            UIApplication.shared.open(url)
        }
    }

    // what the page calls (frontend/src/remote.ts)
    func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
        guard let body = message.body as? [String: Any], let name = body["name"] as? String else { return }
        switch name {
        case "fullscreen":
            fullscreen = body["value"] as? Bool ?? false
            setNeedsStatusBarAppearanceUpdate()
            setNeedsUpdateOfHomeIndicatorAutoHidden()
        case "running":
            // iOS suspends an app that leaves the screen, so the screen stays on
            UIApplication.shared.isIdleTimerDisabled = body["value"] as? Bool ?? false
        case "open":
            if let text = body["value"] as? String, let url = URL(string: text) { browse(url) }
        default:
            break
        }
    }
}

@main
final class AppDelegate: UIResponder, UIApplicationDelegate {
    var window: UIWindow?
    private var task = UIBackgroundTaskIdentifier.invalid

    func application(
        _ application: UIApplication, didFinishLaunchingWithOptions options: [UIApplication.LaunchOptionsKey: Any]?
    ) -> Bool {
        window = UIWindow(frame: UIScreen.main.bounds)
        window?.rootViewController = WebController()
        window?.makeKeyAndVisible()
        return true
    }

    // the little time iOS gives lets the chapters under way finish
    func applicationDidEnterBackground(_ application: UIApplication) {
        task = application.beginBackgroundTask { [weak self] in self?.endTask() }
    }

    func applicationWillEnterForeground(_ application: UIApplication) {
        endTask()
        WisResume()
    }

    private func endTask() {
        if task != .invalid {
            UIApplication.shared.endBackgroundTask(task)
            task = .invalid
        }
    }
}
