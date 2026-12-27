import Foundation
import Network

/// Sends the gamepad's buttons to the PC. Keeps trying to connect until
/// cancelled. Everything happens on `queue`.
final class PadConnection {
    private let queue = DispatchQueue(label: "pad", qos: .userInteractive)
    private let host: NWEndpoint.Host
    private let phoneName: String
    private let onStatus: (String?) -> Void

    private var connection: NWConnection?
    private var greeted = false
    private var welcome = false
    private var wasConnected = false
    private var over = false
    private var buttons: UInt16 = 0
    private var lastHeard = Date()
    private var timer: DispatchSourceTimer?

    /// `onStatus` is called on the main queue with what is wrong, or nil when connected.
    init(address: String, phoneName: String, onStatus: @escaping (String?) -> Void) {
        host = NWEndpoint.Host(address)
        self.phoneName = phoneName
        self.onStatus = { problem in DispatchQueue.main.async { onStatus(problem) } }
    }

    func start() {
        queue.async { self.attempt() }
    }

    /// Sets which buttons are held. Every change is sent, so that even the
    /// quickest tap arrives.
    func set(_ held: PadButtons) {
        queue.async {
            self.buttons = held.rawValue
            self.send()
        }
    }

    /// Disconnects, on which the PC lets go of all buttons.
    func cancel() {
        queue.async {
            self.over = true
            self.disconnect()
        }
    }

    private func attempt() {
        if over { return }
        let options = NWProtocolTCP.Options()
        options.noDelay = true
        let connection = NWConnection(host: host, port: NWEndpoint.Port(rawValue: Wire.port)!,
                                      using: NWParameters(tls: nil, tcp: options))
        self.connection = connection
        greeted = false
        welcome = false
        lastHeard = Date()
        connection.stateUpdateHandler = { [weak self, weak connection] state in
            guard let self, let connection, connection === self.connection else { return }
            switch state {
            case .ready:
                self.greeted = true
                connection.send(content: Wire.hello(.pad, name: self.phoneName), completion: .idempotent)
                self.listen(connection)
            case .waiting, .failed:
                self.hungUp()
            default:
                break
            }
        }
        connection.start(queue: queue)
        tick()
    }

    /// The first byte is the PC's answer. After that it sends one every second.
    private func listen(_ connection: NWConnection) {
        connection.receive(minimumIncompleteLength: 1, maximumLength: 64) { [weak self] data, _, isComplete, error in
            guard let self, connection === self.connection else { return }
            if let first = data?.first {
                self.lastHeard = Date()
                if !self.welcome {
                    switch first {
                    case Wire.replyOK:
                        self.welcome = true
                        self.wasConnected = true
                        self.onStatus(nil)
                        self.send()
                    case Wire.replyBusy:
                        return self.lost(Message.busy)
                    case Wire.replyNoDevice:
                        return self.lost(Message.noPad)
                    default:
                        return self.hungUp()
                    }
                }
            }
            if isComplete || error != nil {
                self.hungUp()
            } else {
                self.listen(connection)
            }
        }
    }

    private func send() {
        guard welcome, let connection else { return }
        connection.send(content: Data([UInt8(buttons & 0xFF), UInt8(buttons >> 8)]), completion: .idempotent)
    }

    /// Repeats what is held twice a second, as a sign of life, and notices a PC
    /// that has gone quiet.
    private func tick() {
        timer?.cancel()
        let timer = DispatchSource.makeTimerSource(queue: queue)
        timer.schedule(deadline: .now() + 0.5, repeating: 0.5)
        timer.setEventHandler { [weak self] in
            guard let self else { return }
            if Date().timeIntervalSince(self.lastHeard) > 4 {
                self.lost(self.wasConnected ? Message.reconnecting : Message.unreachable)
            } else {
                self.send()
            }
        }
        timer.resume()
        self.timer = timer
    }

    private func hungUp() {
        if greeted && !welcome {
            lost(Message.oldPC) // it doesn't know what a gamepad is
        } else {
            lost(wasConnected ? Message.reconnecting : Message.unreachable)
        }
    }

    private func lost(_ problem: String) {
        if over || connection == nil { return }
        disconnect()
        onStatus(problem)
        queue.asyncAfter(deadline: .now() + 1) { [weak self] in self?.attempt() }
    }

    private func disconnect() {
        timer?.cancel()
        timer = nil
        welcome = false
        connection?.cancel()
        connection = nil
    }
}
