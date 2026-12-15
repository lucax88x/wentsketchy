import Cocoa

// Wentsketchy Menu shows popups as native menus. The start process runs it with
// --socket <path>; each connection sends one JSON request line and receives
// "ok" or an error line. Row commands are trusted shell commands built by
// wentsketchy, the same ones SketchyBar would run as click scripts.

private struct Rect: Decodable {
    let x: Double
    let y: Double
    let width: Double
    let height: Double
}

private struct Item: Decodable {
    let title: String?
    let subtitle: String?
    let command: String?
    let checked: Bool?
    let header: Bool?
    let separator: Bool?
    let disabled: Bool?
    let monospace: Bool?
    let calendar: Bool?
    // Items opens a submenu, such as one agent's details in a list.
    let items: [Item]?
}

// While the menu is open, the helper runs command every interval_ms. It prints
// the full item list as JSON, which replaces the menu's rows in place.
private struct Refresh: Decodable {
    let command: String
    let intervalMs: Int

    enum CodingKeys: String, CodingKey {
        case command
        case intervalMs = "interval_ms"
    }
}

private struct Request: Decodable {
    let host: String
    let anchor: Rect
    let bottom: Bool?
    let items: [Item]
    let refresh: Refresh?
}

private let maxRequestBytes = 1 << 20
private let minimumRefresh: TimeInterval = 0.5
// A click on the bar that closes an open menu can also reach SketchyBar,
// which then asks for the same menu again. Treat that as a toggle.
private let reopenGuard: TimeInterval = 0.35

private final class MenuController: NSObject {
    private var tracking: (host: String, menu: NSMenu)?
    private var pending: Request?
    private var lastClosed: (host: String, at: Date)?
    private var refreshing = false

    func request(_ request: Request) {
        if let tracking {
            pending = tracking.host == request.host ? nil : request
            tracking.menu.cancelTrackingWithoutAnimation()
            return
        }
        if let lastClosed, lastClosed.host == request.host,
           Date().timeIntervalSince(lastClosed.at) < reopenGuard {
            self.lastClosed = nil
            return
        }
        var next: Request? = request
        while let current = next {
            let menu = NSMenu()
            menu.autoenablesItems = false
            fill(menu, current.items)
            tracking = (current.host, menu)
            let timer = current.refresh.map { schedule($0, menu) }
            // popUp tracks the menu synchronously. Requests and timers arriving
            // meanwhile run in the tracking run loop's common modes.
            menu.popUp(positioning: nil, at: origin(current, menu), in: nil)
            timer?.invalidate()
            tracking = nil
            lastClosed = (current.host, Date())
            next = pending
            pending = nil
        }
    }

    private func fill(_ menu: NSMenu, _ entries: [Item]) {
        for entry in entries {
            menu.addItem(build(entry))
        }
    }

    private enum Kind: Int {
        case row, header, separator, calendar
    }

    private static func kind(_ entry: Item) -> Kind {
        if entry.separator == true { return .separator }
        if entry.header == true { return .header }
        if entry.calendar == true { return .calendar }
        return .row
    }

    // The tag records each item's kind, so a refresh can tell whether the
    // menu keeps its shape.
    private func build(_ entry: Item) -> NSMenuItem {
        let kind = Self.kind(entry)
        let item: NSMenuItem
        switch kind {
        case .separator:
            item = .separator()
        case .calendar:
            item = calendarItem()
        case .header:
            item = header(entry.title ?? "")
        case .row:
            item = NSMenuItem(title: "", action: nil, keyEquivalent: "")
            update(item, entry)
            if let children = entry.items, !children.isEmpty {
                let submenu = NSMenu()
                submenu.autoenablesItems = false
                fill(submenu, children)
                item.submenu = submenu
            }
        }
        item.tag = kind.rawValue
        return item
    }

    private func header(_ title: String) -> NSMenuItem {
        if #available(macOS 14.0, *) {
            return .sectionHeader(title: title)
        }
        let item = NSMenuItem(title: title, action: nil, keyEquivalent: "")
        item.isEnabled = false
        return item
    }

    // Rows without a command stay legible but do nothing when chosen.
    private func update(_ item: NSMenuItem, _ entry: Item) {
        let title = entry.title ?? ""
        let command = entry.command ?? ""
        item.title = title
        if entry.monospace == true {
            let font = NSFont.monospacedSystemFont(ofSize: NSFont.systemFontSize, weight: .regular)
            item.attributedTitle = NSAttributedString(string: title, attributes: [.font: font])
        } else {
            item.attributedTitle = nil
        }
        item.action = command.isEmpty ? nil : #selector(run(_:))
        item.target = command.isEmpty ? nil : self
        item.representedObject = command
        item.isEnabled = entry.disabled != true
        item.state = entry.checked == true ? .on : .off
        let subtitle = entry.subtitle ?? ""
        if #available(macOS 14.4, *) {
            item.subtitle = subtitle.isEmpty ? nil : subtitle
        } else {
            item.toolTip = subtitle.isEmpty ? nil : subtitle
        }
    }

    // The system month view, with its own month arrows, marking today.
    private func calendarItem() -> NSMenuItem {
        let picker = NSDatePicker()
        picker.datePickerStyle = .clockAndCalendar
        picker.datePickerElements = .yearMonthDay
        picker.isBezeled = false
        picker.isBordered = false
        picker.drawsBackground = false
        picker.dateValue = Date()
        picker.sizeToFit()
        let inset: CGFloat = 12
        let container = NSView(frame: NSRect(x: 0, y: 0, width: picker.frame.width + 2 * inset,
                                             height: picker.frame.height + inset))
        picker.setFrameOrigin(NSPoint(x: inset, y: inset / 2))
        container.addSubview(picker)
        let item = NSMenuItem()
        item.view = container
        return item
    }

    private func schedule(_ refresh: Refresh, _ menu: NSMenu) -> Timer {
        let interval = max(TimeInterval(refresh.intervalMs) / 1000, minimumRefresh)
        let timer = Timer(timeInterval: interval, repeats: true) { [weak self, weak menu] _ in
            guard let self, let menu else { return }
            self.reload(refresh.command, menu)
        }
        RunLoop.main.add(timer, forMode: .common)
        return timer
    }

    private func reload(_ command: String, _ menu: NSMenu) {
        if refreshing { return }
        refreshing = true
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            let entries = Self.collect(command)
            DispatchQueue.main.async {
                guard let self else { return }
                self.refreshing = false
                guard let entries, self.tracking?.menu === menu else { return }
                self.replace(menu, entries)
            }
        }
    }

    // Same-shaped lists update in place, so the highlighted row stays put.
    private func replace(_ menu: NSMenu, _ entries: [Item]) {
        let current = menu.items
        let sameShape = current.count == entries.count && zip(current, entries).allSatisfy { item, entry in
            item.tag == Self.kind(entry).rawValue && item.submenu == nil && (entry.items ?? []).isEmpty
        }
        if sameShape {
            for (item, entry) in zip(current, entries) {
                switch Self.kind(entry) {
                case .row:
                    update(item, entry)
                case .header:
                    item.title = entry.title ?? ""
                case .separator, .calendar:
                    break
                }
            }
            return
        }
        menu.removeAllItems()
        fill(menu, entries)
    }

    private static func collect(_ command: String) -> [Item]? {
        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/bin/sh")
        process.arguments = ["-c", command]
        let output = Pipe()
        process.standardOutput = output
        process.standardError = FileHandle.nullDevice
        do {
            try process.run()
        } catch {
            return nil
        }
        let data = output.fileHandleForReading.readDataToEndOfFile()
        process.waitUntilExit()
        guard process.terminationStatus == 0, data.count <= maxRequestBytes else { return nil }
        return try? JSONDecoder().decode([Item].self, from: data)
    }

    // SketchyBar reports frames with the origin at the main display's top
    // left; AppKit's origin is its bottom left. The point is the menu's top left.
    private func origin(_ request: Request, _ menu: NSMenu) -> NSPoint {
        let height = NSScreen.screens.first?.frame.height ?? 0
        let anchor = request.anchor
        if request.bottom == true {
            return NSPoint(x: anchor.x, y: height - anchor.y + menu.size.height)
        }
        return NSPoint(x: anchor.x, y: height - anchor.y - anchor.height)
    }

    @objc private func run(_ sender: NSMenuItem) {
        guard let command = sender.representedObject as? String, !command.isEmpty else { return }
        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/bin/sh")
        process.arguments = ["-c", command]
        do {
            try process.run()
        } catch {
            FileHandle.standardError.write(Data("wentsketchy-menu: \(error)\n".utf8))
        }
    }
}

private final class Server {
    private let path: String
    private let controller: MenuController
    private var descriptor: Int32 = -1

    init(path: String, controller: MenuController) {
        self.path = path
        self.controller = controller
    }

    func start() throws {
        var address = sockaddr_un()
        address.sun_family = sa_family_t(AF_UNIX)
        let bytes = Array(path.utf8CString)
        guard bytes.count <= MemoryLayout.size(ofValue: address.sun_path) else {
            throw failure("socket path too long")
        }
        withUnsafeMutableBytes(of: &address.sun_path) { raw in
            bytes.withUnsafeBytes { raw.copyMemory(from: $0) }
        }
        descriptor = socket(AF_UNIX, SOCK_STREAM, 0)
        guard descriptor >= 0 else { throw failure("socket") }
        // The start process prepared a private directory and removed any stale socket.
        let previous = umask(0o077)
        let bound = withUnsafePointer(to: &address) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                bind(descriptor, $0, socklen_t(MemoryLayout<sockaddr_un>.size))
            }
        }
        umask(previous)
        guard bound == 0 else { throw failure("bind") }
        guard chmod(path, 0o600) == 0, listen(descriptor, 8) == 0 else { throw failure("listen") }
        Thread { [self] in acceptLoop() }.start()
    }

    func stop() {
        unlink(path)
    }

    private func acceptLoop() {
        while true {
            let client = accept(descriptor, nil, nil)
            if client < 0 {
                if errno == EINTR { continue }
                return
            }
            handle(client)
        }
    }

    private func handle(_ client: Int32) {
        defer { close(client) }
        var timeout = timeval(tv_sec: 1, tv_usec: 0)
        setsockopt(client, SOL_SOCKET, SO_RCVTIMEO, &timeout, socklen_t(MemoryLayout<timeval>.size))
        setsockopt(client, SOL_SOCKET, SO_SNDTIMEO, &timeout, socklen_t(MemoryLayout<timeval>.size))
        var data = Data()
        var buffer = [UInt8](repeating: 0, count: 16384)
        while data.count <= maxRequestBytes, !data.contains(UInt8(ascii: "\n")) {
            let count = read(client, &buffer, buffer.count)
            if count <= 0 { break }
            data.append(buffer, count: count)
        }
        let reply: String
        if let line = data.split(separator: UInt8(ascii: "\n")).first, data.count <= maxRequestBytes {
            do {
                let request = try JSONDecoder().decode(Request.self, from: Data(line))
                DispatchQueue.main.async { [controller] in controller.request(request) }
                reply = "ok\n"
            } catch {
                reply = "invalid request: \(error)\n"
            }
        } else {
            reply = "invalid request\n"
        }
        _ = reply.utf8CString.withUnsafeBufferPointer { write(client, $0.baseAddress, $0.count - 1) }
    }

    private func failure(_ operation: String) -> NSError {
        NSError(domain: NSPOSIXErrorDomain, code: Int(errno),
                userInfo: [NSLocalizedDescriptionKey: "\(operation): \(String(cString: strerror(errno)))"])
    }
}

private func socketPath() -> String? {
    let arguments = CommandLine.arguments
    guard arguments.count == 3, arguments[1] == "--socket", !arguments[2].isEmpty else { return nil }
    return arguments[2]
}

guard let path = socketPath() else {
    FileHandle.standardError.write(Data("usage: wentsketchy-menu --socket <path>\n".utf8))
    exit(64)
}

let application = NSApplication.shared
application.setActivationPolicy(.accessory)
private let controller = MenuController()
private let server = Server(path: path, controller: controller)
do {
    try server.start()
} catch {
    FileHandle.standardError.write(Data("wentsketchy-menu: \(error.localizedDescription)\n".utf8))
    exit(1)
}

private func shutdown() -> Never {
    server.stop()
    exit(0)
}

// The start process owns this helper: leave with it, even if it is killed.
private let parent = getppid()
private let parentExit = DispatchSource.makeProcessSource(identifier: parent, eventMask: .exit, queue: .main)
parentExit.setEventHandler { shutdown() }
parentExit.resume()
if getppid() != parent || parent == 1 {
    shutdown()
}
private var signalSources: [DispatchSourceSignal] = []
for value in [SIGTERM, SIGINT, SIGHUP] {
    signal(value, SIG_IGN)
    let source = DispatchSource.makeSignalSource(signal: value, queue: .main)
    source.setEventHandler { shutdown() }
    source.resume()
    signalSources.append(source)
}

application.run()
