// Окно UniConnect для macOS. Сама программа — та же, что в Windows и Linux (Go), она лежит в Resources и показывает интерфейс на
// 127.0.0.1. Здесь только окно с этой страницей, значок в строке меню и запуск с остановкой программы.
//   swiftc -O -target arm64-apple-macos12 -framework Cocoa -framework WebKit App.swift -o UniConnect
import Cocoa
import WebKit

let port = ProcessInfo.processInfo.environment["UNICONNECT_PORT"] ?? "17890"
let home = URL(string: "http://127.0.0.1:\(port)/")!
let russian = Locale.preferredLanguages.first.map { ["ru", "uk", "be"].contains(String($0.prefix(2))) } ?? false
func L(_ ru: String, _ en: String) -> String { russian ? ru : en }

final class App: NSObject, NSApplicationDelegate, NSWindowDelegate, WKNavigationDelegate, WKUIDelegate, WKDownloadDelegate {
    var window: NSWindow!
    var web: WKWebView!
    var item: NSStatusItem!
    var core: Process?
    var tries = 0
    var stopping = false

    func applicationDidFinishLaunching(_ note: Notification) {
        makeMenu()
        makeWindow()
        makeStatus()
        ping { alive in
            if !alive { self.launch() } // уже работает — просто показываем её
            self.wait()
        }
    }

    // ---- программа ----
    func ping(_ done: @escaping (Bool) -> Void) {
        var request = URLRequest(url: home.appendingPathComponent("ping"))
        request.timeoutInterval = 2
        URLSession.shared.dataTask(with: request) { data, _, _ in
            let alive = data.flatMap { String(data: $0, encoding: .utf8) }?.hasPrefix("vpn-client") ?? false
            DispatchQueue.main.async { done(alive) }
        }.resume()
    }

    func launch() {
        guard let file = Bundle.main.resourceURL?.appendingPathComponent("UniConnect") else { return }
        let p = Process()
        p.executableURL = file
        p.arguments = ["--no-window"]
        p.environment = ProcessInfo.processInfo.environment.merging(["UNICONNECT_NO_WINDOW": "1", "UNICONNECT_SHELL": "mac"]) { $1 }
        p.terminationHandler = { _ in DispatchQueue.main.async { if !self.stopping { NSApp.terminate(nil) } } } // «Выход» нажали в самой программе
        do { try p.run(); core = p } catch { fail(error.localizedDescription) }
    }

    func wait() {
        ping { alive in
            if alive { self.web.load(URLRequest(url: home)); return }
            self.tries += 1
            if self.tries > 60 { self.fail(L("Программа не отвечает. Попробуйте открыть её ещё раз.", "The program does not answer. Try to open it once more.")); return }
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) { self.wait() }
        }
    }

    func fail(_ text: String) {
        let a = NSAlert()
        a.messageText = L("UniConnect не запустился", "UniConnect has not started")
        a.informativeText = text
        a.runModal()
        NSApp.terminate(nil)
    }

    // ---- окно ----
    func makeWindow() {
        let config = WKWebViewConfiguration()
        let mark = WKUserScript(source: "document.documentElement.dataset.titlebar = 'mac'", injectionTime: .atDocumentStart, forMainFrameOnly: true)
        config.userContentController.addUserScript(mark) // место под кнопки окна: стили в looks.css
        web = WKWebView(frame: .zero, configuration: config)
        web.navigationDelegate = self
        web.uiDelegate = self
        web.setValue(false, forKey: "drawsBackground")
        window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 1080, height: 740), styleMask: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView], backing: .buffered, defer: false)
        window.title = "UniConnect"
        window.titleVisibility = .hidden
        window.titlebarAppearsTransparent = true
        window.backgroundColor = NSColor(red: 0.06, green: 0.063, blue: 0.08, alpha: 1)
        window.minSize = NSSize(width: 900, height: 600)
        window.isReleasedWhenClosed = false
        window.delegate = self
        let strip = Strip(frame: NSRect(x: 0, y: 0, width: 1080, height: 28)) // за верхний край окно тащат
        let box = NSView()
        for v in [web!, strip] as [NSView] {
            v.translatesAutoresizingMaskIntoConstraints = false
            box.addSubview(v)
        }
        NSLayoutConstraint.activate([
            web.leadingAnchor.constraint(equalTo: box.leadingAnchor), web.trailingAnchor.constraint(equalTo: box.trailingAnchor),
            web.topAnchor.constraint(equalTo: box.topAnchor), web.bottomAnchor.constraint(equalTo: box.bottomAnchor),
            strip.leadingAnchor.constraint(equalTo: box.leadingAnchor), strip.trailingAnchor.constraint(equalTo: box.trailingAnchor),
            strip.topAnchor.constraint(equalTo: box.topAnchor), strip.heightAnchor.constraint(equalToConstant: 28),
        ])
        window.contentView = box
        window.center()
        window.setFrameAutosaveName("UniConnect")
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    func windowShouldClose(_ sender: NSWindow) -> Bool { // VPN продолжает работать, программа остаётся в строке меню
        window.orderOut(nil)
        return false
    }

    @objc func show() {
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows: Bool) -> Bool { show(); return true }

    // ---- строка меню ----
    func makeStatus() {
        item = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
        let icon = NSImage(systemSymbolName: "shield.lefthalf.filled", accessibilityDescription: "UniConnect")
        icon?.isTemplate = true
        item.button?.image = icon
        let menu = NSMenu()
        menu.addItem(withTitle: L("Открыть UniConnect", "Open UniConnect"), action: #selector(show), keyEquivalent: "").target = self
        menu.addItem(withTitle: L("Включить или выключить VPN", "Switch the VPN on or off"), action: #selector(toggle), keyEquivalent: "").target = self
        menu.addItem(.separator())
        menu.addItem(withTitle: L("Выход (VPN отключится)", "Quit (the VPN goes off)"), action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
        item.menu = menu
    }

    @objc func toggle() { web.evaluateJavaScript("call('toggle').catch((e) => toast(e.message, true)); 0") }

    func makeMenu() { // без пункта «Правка» в полях не работали бы ⌘C и ⌘V
        let bar = NSMenu()
        func sub(_ title: String, _ items: [(String, Selector, String)]) {
            let m = NSMenu(title: title), i = NSMenuItem()
            for (name, action, key) in items { m.addItem(withTitle: name, action: action, keyEquivalent: key) }
            i.submenu = m
            bar.addItem(i)
        }
        sub("UniConnect", [(L("Скрыть UniConnect", "Hide UniConnect"), #selector(NSApplication.hide(_:)), "h"), (L("Выйти", "Quit"), #selector(NSApplication.terminate(_:)), "q")])
        sub(L("Правка", "Edit"), [(L("Отменить", "Undo"), Selector(("undo:")), "z"), (L("Вырезать", "Cut"), #selector(NSText.cut(_:)), "x"), (L("Копировать", "Copy"), #selector(NSText.copy(_:)), "c"),
            (L("Вставить", "Paste"), #selector(NSText.paste(_:)), "v"), (L("Выделить всё", "Select all"), #selector(NSText.selectAll(_:)), "a")])
        sub(L("Окно", "Window"), [(L("Свернуть", "Minimize"), #selector(NSWindow.performMiniaturize(_:)), "m"), (L("Закрыть", "Close"), #selector(NSWindow.performClose(_:)), "w")])
        NSApp.mainMenu = bar
    }

    // ---- страница ----
    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        guard let file = ProcessInfo.processInfo.environment["UNICONNECT_SHOT"] else { return } // снимок окна для проверки сборки
        DispatchQueue.main.asyncAfter(deadline: .now() + 6) {
            webView.takeSnapshot(with: nil) { image, _ in
                if let t = image?.tiffRepresentation, let png = NSBitmapImageRep(data: t)?.representation(using: .png, properties: [:]) { try? png.write(to: URL(fileURLWithPath: file)) }
            }
        }
    }

    func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction, decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        if action.shouldPerformDownload { decisionHandler(.download); return }
        if let u = action.request.url, let scheme = u.scheme, ["http", "https", "tg"].contains(scheme), u.host != "127.0.0.1" { // чужие страницы — в браузере
            NSWorkspace.shared.open(u)
            decisionHandler(.cancel)
            return
        }
        decisionHandler(.allow)
    }

    func webView(_ webView: WKWebView, createWebViewWith configuration: WKWebViewConfiguration, for action: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
        if let u = action.request.url { NSWorkspace.shared.open(u) }
        return nil
    }

    func webView(_ webView: WKWebView, runOpenPanelWith parameters: WKOpenPanelParameters, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping ([URL]?) -> Void) {
        let panel = NSOpenPanel()
        panel.allowsMultipleSelection = parameters.allowsMultipleSelection
        panel.canChooseDirectories = parameters.allowsDirectories
        panel.beginSheetModal(for: window) { completionHandler($0 == .OK ? panel.urls : nil) }
    }

    func webView(_ webView: WKWebView, navigationAction: WKNavigationAction, didBecome download: WKDownload) { download.delegate = self }
    func download(_ download: WKDownload, decideDestinationUsing response: URLResponse, suggestedFilename: String, completionHandler: @escaping (URL?) -> Void) {
        let panel = NSSavePanel()
        panel.nameFieldStringValue = suggestedFilename
        panel.beginSheetModal(for: window) { answer in
            if let u = panel.url, answer == .OK { try? FileManager.default.removeItem(at: u); completionHandler(u) } else { completionHandler(nil) }
        }
    }

    // ---- выход: программа сама отключает VPN и возвращает настройки сети ----
    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        guard let p = core, p.isRunning, !stopping else { return .terminateNow }
        stopping = true
        p.terminate()
        DispatchQueue.global().async {
            p.waitUntilExit()
            DispatchQueue.main.async { NSApp.reply(toApplicationShouldTerminate: true) }
        }
        return .terminateLater
    }
}

final class Strip: NSView {
    override var mouseDownCanMoveWindow: Bool { true }
    override func mouseDown(with event: NSEvent) {
        if event.clickCount == 2 { window?.performZoom(nil) } else { window?.performDrag(with: event) }
    }
}

let app = NSApplication.shared
let delegate = App()
app.delegate = delegate
app.setActivationPolicy(.regular)
app.run()
