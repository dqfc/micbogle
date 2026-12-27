enum Message {
    static let searching = "Looking for your PC…"
    static let connecting = "Connecting…"
    static let connected = "Your phone is the microphone"
    static let reconnecting = "Connection lost. Reconnecting…"
    static let unreachable = "Can't reach the PC. Is Micbogle open on it, and on the same Wi-Fi? "
        + "Micbogle also needs Local Network access in Settings."
    static let busy = "Another phone is already connected to that PC."
    static let noDevice = "The PC has no microphone device yet. Install it from Micbogle on the PC."
    static let noPad = "That PC doesn't let Micbogle press keys. On Linux, install Micbogle's .deb."
    static let oldPC = "That PC has an older Micbogle. Update it to use mGBA."
    static let microphoneFailed = "Can't open the phone's microphone. Is another app using it?"
    static let noPermission = "Micbogle needs microphone access. Allow it in Settings."

    static func found(_ name: String) -> String { "Found \(name)" }
}
