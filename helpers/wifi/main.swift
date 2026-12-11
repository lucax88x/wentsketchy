import Cocoa
import CoreLocation
import CoreWLAN

private struct NetworkName: Encodable {
    let ssid: String
    let access: String
}

private enum Mode {
    case authorize
    case query(interface: String, output: URL)
}

private func accessState(_ manager: CLLocationManager) -> String {
    guard CLLocationManager.locationServicesEnabled() else { return "disabled" }
    switch manager.authorizationStatus {
    case .authorizedAlways, .authorizedWhenInUse:
        return "authorized"
    case .notDetermined:
        return "not_determined"
    case .restricted:
        return "restricted"
    case .denied:
        return "denied"
    @unknown default:
        return "unavailable"
    }
}

// Short-lived LaunchServices sessions keep CoreWLAN queries attributed to the
// authorized app. Query mode never requests or changes Location permissions.
private final class WiFiApp: NSObject, NSApplicationDelegate, CLLocationManagerDelegate {
    private var manager: CLLocationManager?
    private let mode: Mode
    private var finished = false
    private var receivedAuthorization = false
    private var requestedAuthorization = false

    init(mode: Mode) {
        self.mode = mode
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        // Register the Core Location client only after LaunchServices has
        // finished registering this process as the app that owns its grant.
        let manager = CLLocationManager()
        self.manager = manager
        manager.delegate = self
        switch mode {
        case .authorize:
            guard CLLocationManager.locationServicesEnabled() else {
                NSApp.terminate(nil)
                return
            }
            Timer.scheduledTimer(withTimeInterval: 60, repeats: false) { _ in
                NSApp.terminate(nil)
            }
        case .query:
            // Only the delegate callback establishes the initial state.
            // A timeout is a distinct failure, never a claim that access is denied.
            DispatchQueue.main.asyncAfter(deadline: .now() + 2) { self.completeQuery() }
        }
    }

    func locationManagerDidChangeAuthorization(_ manager: CLLocationManager) {
        receivedAuthorization = true
        switch mode {
        case .authorize:
            if manager.authorizationStatus == .notDetermined {
                if !requestedAuthorization {
                    requestedAuthorization = true
                    NSApp.activate(ignoringOtherApps: true)
                    manager.requestWhenInUseAuthorization()
                }
            } else {
                NSApp.terminate(nil)
            }
        case .query:
            completeQuery()
        }
    }

    private func completeQuery() {
        guard !finished, let manager = manager, case let .query(interface, output) = mode else { return }
        finished = true
        let access = receivedAuthorization ? accessState(manager) : "initialization_timeout"
        let ssid = access == "authorized"
            ? CWWiFiClient.shared().interface(withName: interface)?.ssid() : nil
        do {
            let data = try JSONEncoder().encode(NetworkName(ssid: ssid ?? "", access: access))
            try data.write(to: output, options: .atomic)
        } catch {
            fputs("Could not write the Wi-Fi network name response.\n", stderr)
        }
        NSApp.terminate(nil)
    }
}

private let arguments = Array(CommandLine.arguments.dropFirst())
private let mode: Mode
if arguments.count == 3, arguments[0] == "--query" {
    mode = .query(interface: arguments[1], output: URL(fileURLWithPath: arguments[2]))
} else if arguments.isEmpty || arguments == ["--authorize"] {
    mode = .authorize
} else {
    fputs("Usage: wentsketchy-wifi [--authorize | --query <device> <response-file>]\n", stderr)
    exit(64)
}

private let application = NSApplication.shared
private let delegate = WiFiApp(mode: mode)
application.setActivationPolicy(.accessory)
application.delegate = delegate
withExtendedLifetime(delegate) {
    application.run()
}
