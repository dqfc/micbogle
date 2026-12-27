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

    func testPad() throws {
        pc = try FakePC(reply: "K")
        app.launch()
        expectStatus("Found TEST-PC")
        app.buttons["padButton"].tap()
        let pad = app.otherElements["pad"]
        XCTAssertTrue(pad.waitForExistence(timeout: 30))
        eventually("connected as a gamepad") { self.pc.hello.starts(with: Array("MICB\u{2}".utf8)) }
        eventually("turned to landscape") { pad.frame.width > pad.frame.height }

        // The same proportions as in PadView.
        let size = pad.frame.size
        let unit = min(size.width / 20, size.height / 10, 40)
        let middle = size.height - unit * 4.2
        func at(_ x: CGFloat, _ y: CGFloat) -> XCUICoordinate {
            pad.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: x, dy: y))
        }
        let cross = CGPoint(x: unit * 3.9, y: middle)
        for (bits, spot) in [
            (0x001, at(size.width - unit * 2.5, middle - unit * 0.9)), // A
            (0x002, at(size.width - unit * 5.8, middle + unit * 0.9)), // B
            (0x004, at(size.width / 2 - unit * 1.6, size.height - unit * 1.4)), // Select
            (0x008, at(size.width / 2 + unit * 1.6, size.height - unit * 1.4)), // Start
            (0x010, at(cross.x + unit * 2, cross.y)), // Right
            (0x020, at(cross.x - unit * 2, cross.y)), // Left
            (0x040, at(cross.x, cross.y - unit * 2)), // Up
            (0x080, at(cross.x, cross.y + unit * 2)), // Down
            (0x100, at(size.width - unit * 3.2, middle - unit * 4.5)), // R
            (0x200, at(unit * 3.2, middle - unit * 4.5)), // L
            (0x003, at(size.width - unit * 4.15, middle)), // A and B
            (0x050, at(cross.x + unit * 1.5, cross.y - unit * 1.5)), // Up and Right
        ] as [(UInt16, XCUICoordinate)] {
            pc.forgetButtons()
            spot.tap()
            eventually("only \(String(bits, radix: 16)) pressed and released") {
                let seen = self.pc.buttons.drop { $0 == 0 }
                return seen.first == bits && seen.last == 0 && Set(seen) == [bits, 0]
            }
        }
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        shot.name = "pad"
        shot.lifetime = .keepAlways
        add(shot)

        // Reconnects by itself.
        pc.hangUp()
        pc.forgetButtons()
        eventually("reconnected") { !self.pc.buttons.isEmpty }

        app.buttons["padClose"].tap()
        expectStatus("Found TEST-PC")
    }

    private func eventually(_ what: String, line: UInt = #line, _ ok: () -> Bool) {
        let end = Date() + 30
        while !ok() {
            if Date() > end { return XCTFail("never \(what)", line: line) }
            Thread.sleep(forTimeInterval: 0.1)
        }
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
        if XCTWaiter.wait(for: [shown], timeout: 60) != .completed {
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
    private var stream = Data()

    var hello: Data { queue.sync { received } }
    var audioBytes: Int { queue.sync { count } }
    /// What the gamepad has sent.
    var buttons: [UInt16] {
        let bytes = queue.sync { [UInt8](stream) }
        return stride(from: 0, to: bytes.count - 1, by: 2).map { UInt16(bytes[$0]) | UInt16(bytes[$0 + 1]) << 8 }
    }
    func forgetButtons() { queue.sync { stream = Data() } }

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
            if self.received.dropFirst(4).first == 2 { self.stream += data ?? Data() }
            if !done && error == nil { self.listen(connection) }
        }
    }
}
