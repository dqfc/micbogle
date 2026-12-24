import Foundation

/// What the phone and the PC agree on. Keep in step with pc/server.go.
enum Wire {
    /// TCP for the audio, UDP for finding the PC.
    static let port: UInt16 = 48123

    static let discover = "MICB?"
    static let discoverReply = "MICB!"

    static let replyOK = UInt8(ascii: "K")
    static let replyBusy = UInt8(ascii: "B")
    static let replyNoDevice = UInt8(ascii: "D")

    /// 48 kHz, mono, 16-bit little endian, sent 10 ms at a time.
    static let sampleRate = 48000.0
    static let chunkBytes = 960

    static func hello(name: String) -> Data {
        let name = Data(name.utf8.prefix(64))
        return Data("MICB".utf8) + [1, UInt8(name.count)] + name
    }
}
