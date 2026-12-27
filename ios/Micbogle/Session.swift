import AVFoundation
import Network

/// One press of Connect: connects, streams, and reconnects until cancelled.
/// Everything happens on `queue`.
final class Session {
    enum Status: Equatable {
        case connecting, connected, reconnecting
        /// Over for good, with the reason unless the user ended it.
        case ended(String?)
    }

    private let queue = DispatchQueue(label: "session", qos: .userInteractive)
    private let host: NWEndpoint.Host
    private let phoneName: String
    private let onStatus: (Status) -> Void
    private let microphone = Microphone()

    private var connection: NWConnection?
    private var streaming = false
    private var wasConnected = false
    private var over = false
    private var lastHeard = Date()
    private var lastChunk = Date()
    private var unsent = 0
    private var watchdog: DispatchSourceTimer?
    private var interruptions: NSObjectProtocol?

    /// `onStatus` is called on the main queue.
    init(address: String, phoneName: String, onStatus: @escaping (Status) -> Void) {
        host = NWEndpoint.Host(address)
        self.phoneName = phoneName
        self.onStatus = { status in DispatchQueue.main.async { onStatus(status) } }
    }

    func start() {
        onStatus(.connecting)
        interruptions = NotificationCenter.default.addObserver(
            forName: AVAudioSession.interruptionNotification, object: nil, queue: nil
        ) { [weak self] note in
            // A phone call, say. Keep trying until the microphone is ours again.
            guard note.userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt
                    == AVAudioSession.InterruptionType.began.rawValue else { return }
            self?.queue.async {
                self?.microphone.stop()
                self?.lost()
            }
        }
        queue.async { self.attempt() }
    }

    func cancel() {
        queue.async { self.end(nil) }
    }

    private func attempt() {
        if over { return }
        // The microphone comes first and stays on between attempts: it is what
        // allows the app to run in the background.
        if !microphone.isRunning {
            do {
                try microphone.start { [weak self] chunk in
                    self?.queue.async { self?.send(chunk) }
                }
            } catch {
                if wasConnected {
                    retry()
                } else {
                    end(Message.microphoneFailed)
                }
                return
            }
        }

        let options = NWProtocolTCP.Options()
        options.noDelay = true
        let connection = NWConnection(host: host, port: NWEndpoint.Port(rawValue: Wire.port)!,
                                      using: NWParameters(tls: nil, tcp: options))
        self.connection = connection
        streaming = false
        unsent = 0
        lastHeard = Date()
        connection.stateUpdateHandler = { [weak self, weak connection] state in
            guard let self, let connection, connection === self.connection else { return }
            switch state {
            case .ready:
                self.greet(connection)
            case .waiting, .failed:
                self.lost()
            default:
                break
            }
        }
        connection.start(queue: queue)
        watch()
    }

    private func greet(_ connection: NWConnection) {
        connection.send(content: Wire.hello(.microphone, name: phoneName), completion: .idempotent)
        listen(connection)
    }

    /// The first byte is the PC's answer. After that it sends one every second.
    private func listen(_ connection: NWConnection) {
        connection.receive(minimumIncompleteLength: 1, maximumLength: 64) { [weak self] data, _, isComplete, error in
            guard let self, connection === self.connection else { return }
            if let first = data?.first {
                self.lastHeard = Date()
                if !self.streaming {
                    switch first {
                    case Wire.replyOK:
                        self.streaming = true
                        self.wasConnected = true
                        self.onStatus(.connected)
                    case Wire.replyBusy:
                        return self.end(Message.busy)
                    case Wire.replyNoDevice:
                        return self.end(Message.noDevice)
                    default:
                        return self.lost()
                    }
                }
            }
            if isComplete || error != nil {
                self.lost()
            } else {
                self.listen(connection)
            }
        }
    }

    private func send(_ chunk: Data) {
        lastChunk = Date()
        // Past half a second of unsent sound, skip some rather than fall behind.
        guard streaming, let connection, unsent < 50 else { return }
        unsent += 1
        connection.send(content: chunk, completion: .contentProcessed { [weak self] _ in
            guard let self, connection === self.connection else { return }
            self.unsent -= 1
        })
    }

    /// Notices a PC that doesn't answer, or has gone quiet.
    private func watch() {
        watchdog?.cancel()
        let timer = DispatchSource.makeTimerSource(queue: queue)
        timer.schedule(deadline: .now() + 1, repeating: 1)
        timer.setEventHandler { [weak self] in
            guard let self, Date().timeIntervalSince(self.lastHeard) > 4 else { return }
            self.lost()
        }
        timer.resume()
        watchdog = timer
    }

    private func disconnect() {
        watchdog?.cancel()
        watchdog = nil
        streaming = false
        connection?.cancel()
        connection = nil
    }

    private func lost() {
        if over || connection == nil { return }
        disconnect()
        // Start the microphone afresh if iOS has silently stopped it.
        if Date().timeIntervalSince(lastChunk) > 2 { microphone.stop() }
        if wasConnected {
            onStatus(.reconnecting)
            retry()
        } else {
            end(Message.unreachable)
        }
    }

    private func retry() {
        queue.asyncAfter(deadline: .now() + 1) { [weak self] in self?.attempt() }
    }

    private func end(_ reason: String?) {
        if over { return }
        over = true
        disconnect()
        microphone.stop()
        if let interruptions { NotificationCenter.default.removeObserver(interruptions) }
        onStatus(.ended(reason))
    }
}
