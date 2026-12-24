import Network
import XCTest

/// Drives the real app against a stand-in PC running inside the test.
final class MicbogleUITests: XCTestCase {
    private var pc: FakePC!
    private var app: XCUIApplication!

    override func setUp() {
        continueAfterFailure = false
        app = XCUIApplication()
    }

    override func tearDown() {
        app.terminate()
        pc?.stop()
    }

    func testFindsPCAndStreams() throws {
        pc = try FakePC(reply: "K")
        app.launch()
        expectStatus("Found TEST-PC")
        XCTAssertNotEqual(address.value as? String, "PC address")

        tapConnect()
        expectStatus("Your phone is the microphone")
        XCTAssertTrue(pc.hello.starts(with: Array("MICB\u{1}".utf8)))
        XCTAssertGreaterThan(pc.hello.count, 6)

        // Real time is 96000 bytes a second.
        let before = pc.audioBytes
        Thread.sleep(forTimeInterval: 3)
        let rate = Double(pc.audioBytes - before) / 3
        XCTAssertEqual(rate, 96000, accuracy: 15000)

        // Keeps going in the background, and reconnects by itself.
        XCUIDevice.shared.press(.home)
        Thread.sleep(forTimeInterval: 5)
        let inBackground = pc.audioBytes
        Thread.sleep(forTimeInterval: 2)
        XCTAssertGreaterThan(pc.audioBytes, inBackground + 96000)
        app.activate()
        pc.hangUp()
        let afterHangUp = pc.audioBytes
        Thread.sleep(forTimeInterval: 4)
        XCTAssertGreaterThan(pc.audioBytes, afterHangUp + 96000)
        expectStatus("Your phone is the microphone")

        app.buttons["button"].tap()
        expectStatus("Found TEST-PC")
        XCTAssertEqual(app.buttons["button"].label, "Connect")
    }

    func testBusyPC() throws {
        pc = try FakePC(reply: "B")
        app.launch()
        expectStatus("Found TEST-PC")
        tapConnect()
        expectStatus("Another phone is already connected to that PC.")
    }

    func testNoPC() {
        app.launchArguments = ["-address", "127.0.0.1"] // read through UserDefaults
        app.launch()
        tapConnect()
        expectStatus("Can't reach the PC")
    }

    private var address: XCUIElement { app.textFields["address"] }

    private func tapConnect() {
        let button = app.buttons["button"]
        XCTAssertTrue(button.isHittable)
        button.tap()
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        for title in ["Allow", "OK"] where springboard.buttons[title].waitForExistence(timeout: 2) {
            springboard.buttons[title].tap()
            break
        }
    }

    private func expectStatus(_ text: String, line: UInt = #line) {
        let status = app.staticTexts["status"]
        let shown = expectation(for: NSPredicate(format: "label BEGINSWITH %@", text), evaluatedWith: status)
        if XCTWaiter.wait(for: [shown], timeout: 15) != .completed {
            XCTFail("status is \"\(status.label)\", not \"\(text)\"", line: line)
        }
    }
}

private final class FakePC {
    private let queue = DispatchQueue(label: "pc")
    private let audio: NWListener
    private let discovery: NWListener
    private let reply: String
    private var phone: NWConnection?
    private var received = Data()
    private var count = 0

    var hello: Data { queue.sync { received } }
    var audioBytes: Int { queue.sync { count } }

    init(reply: String) throws {
        self.reply = reply
        let parameters = NWParameters.tcp
        parameters.allowLocalEndpointReuse = true
        audio = try NWListener(using: parameters, on: 48123)
        discovery = try NWListener(using: .udp, on: 48123)
        audio.newConnectionHandler = { [unowned self] in self.accept($0) }
        discovery.newConnectionHandler = { [unowned self] connection in
            connection.start(queue: self.queue)
            connection.receiveMessage { data, _, _, _ in
                guard data == Data("MICB?".utf8) else { return }
                connection.send(content: Data("MICB!TEST-PC".utf8), completion: .idempotent)
            }
        }
        audio.start(queue: queue)
        discovery.start(queue: queue)
    }

    func hangUp() { queue.sync { phone?.cancel() } }

    func stop() {
        hangUp()
        audio.cancel()
        discovery.cancel()
    }

    private func accept(_ connection: NWConnection) {
        phone = connection
        connection.start(queue: queue)
        connection.receive(minimumIncompleteLength: 6, maximumLength: 70) { [unowned self] data, _, _, _ in
            self.received = data ?? Data()
            connection.send(content: Data(self.reply.utf8), completion: .idempotent)
            if self.reply == "K" {
                self.beat(connection)
                self.listen(connection)
            }
        }
    }

    private func beat(_ connection: NWConnection) {
        queue.asyncAfter(deadline: .now() + 1) { [weak self] in
            guard let self, connection === self.phone, connection.state == .ready else { return }
            connection.send(content: Data(".".utf8), completion: .idempotent)
            self.beat(connection)
        }
    }

    private func listen(_ connection: NWConnection) {
        connection.receive(minimumIncompleteLength: 1, maximumLength: 65536) { [weak self] data, _, done, error in
            guard let self else { return }
            self.count += data?.count ?? 0
            if !done && error == nil { self.listen(connection) }
        }
    }
}
