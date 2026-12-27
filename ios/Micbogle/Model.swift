import AVFoundation
import UIKit

@MainActor
final class Model: ObservableObject {
    private static let savedAddress = "address"

    /// nil while not connected or connecting.
    @Published private(set) var status: Session.Status?
    @Published private(set) var error: String?
    @Published private(set) var foundName: String?
    @Published var address = UserDefaults.standard.string(forKey: Model.savedAddress) ?? ""

    private var session: Session?
    private var discovery: Discovery?
    private var foundAddress: String?
    private var visible = false
    private var padOpen = false

    var text: String {
        switch status {
        case .connecting: return Message.connecting
        case .connected: return Message.connected
        case .reconnecting: return Message.reconnecting
        case .ended, nil:
            return error ?? foundName.map(Message.found) ?? Message.searching
        }
    }

    func setVisible(_ visible: Bool) {
        self.visible = visible
        updateDiscovery()
    }

    func connect() {
        let target = address.trimmingCharacters(in: .whitespaces)
        if target.isEmpty || session != nil { return }
        AVCaptureDevice.requestAccess(for: .audio) { allowed in
            DispatchQueue.main.async {
                if allowed {
                    self.start(target)
                } else {
                    self.error = Message.noPermission
                }
            }
        }
    }

    func openPad() {
        let target = address.trimmingCharacters(in: .whitespaces)
        if target.isEmpty || padOpen { return }
        let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
        guard let root = scenes.flatMap(\.windows).first(where: \.isKeyWindow)?.rootViewController else { return }
        UserDefaults.standard.set(target, forKey: Self.savedAddress)
        padOpen = true
        updateDiscovery()
        root.present(PadController(address: target) { [weak self] in
            self?.padOpen = false
            self?.updateDiscovery()
        }, animated: true)
    }

    func disconnect() {
        session?.cancel()
    }

    private func start(_ target: String) {
        if session != nil { return }
        UserDefaults.standard.set(target, forKey: Self.savedAddress)
        error = nil
        let session = Session(address: target, phoneName: UIDevice.current.name) { [weak self] status in
            guard let self else { return }
            if case .ended(let reason) = status {
                self.session = nil
                self.status = nil
                self.error = reason
            } else {
                self.status = status
            }
            self.updateDiscovery()
        }
        self.session = session
        session.start()
    }

    private func updateDiscovery() {
        guard visible, session == nil, !padOpen else {
            discovery?.stop()
            discovery = nil
            // Look again next time: the PC may have a new address by then.
            foundName = nil
            return
        }
        if discovery != nil { return }
        discovery = Discovery { [weak self] name, address in self?.found(name, address) }
    }

    private func found(_ name: String, _ newAddress: String) {
        foundName = name
        // Fill in the PC, unless the user is typing an address of their own.
        let known = ["", foundAddress, UserDefaults.standard.string(forKey: Self.savedAddress)]
        if known.contains(address.trimmingCharacters(in: .whitespaces)) {
            address = newAddress
        }
        foundAddress = newAddress
    }
}
