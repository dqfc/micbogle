import Foundation

/// What the phone and the PC agree on. Keep in step with pc/server.go.
enum Wire {
    /// TCP for the phone, UDP for finding the PC.
    static let port: UInt16 = 48123

    static let discover = "MICB?"
    static let discoverReply = "MICB!"

    static let replyOK = UInt8(ascii: "K")
    static let replyBusy = UInt8(ascii: "B")
    static let replyNoDevice = UInt8(ascii: "D")

    /// 48 kHz, mono, 16-bit little endian, sent 10 ms at a time.
    static let sampleRate = 48000.0
    static let chunkBytes = 960

    /// What the phone is.
    enum Kind: UInt8 {
        case microphone = 1, pad = 2
    }

    static func hello(_ kind: Kind, name: String) -> Data {
        let name = Data(name.utf8.prefix(64))
        return Data("MICB".utf8) + [kind.rawValue, UInt8(name.count)] + name
    }
}

/// Held buttons, sent as these bits in two bytes, little endian.
struct PadButtons: OptionSet {
    let rawValue: UInt16

    static let a = PadButtons(rawValue: 1)
    static let b = PadButtons(rawValue: 1 << 1)
    static let select = PadButtons(rawValue: 1 << 2)
    static let start = PadButtons(rawValue: 1 << 3)
    static let right = PadButtons(rawValue: 1 << 4)
    static let left = PadButtons(rawValue: 1 << 5)
    static let up = PadButtons(rawValue: 1 << 6)
    static let down = PadButtons(rawValue: 1 << 7)
    static let r = PadButtons(rawValue: 1 << 8)
    static let l = PadButtons(rawValue: 1 << 9)
}
