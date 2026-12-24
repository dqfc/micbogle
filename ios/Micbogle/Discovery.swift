import Foundation

/// Asks the local network "is there a Micbogle PC here?" until one answers.
///
/// iOS only lets apps with a special permission from Apple broadcast, so this
/// asks every address on the Wi-Fi network one by one instead.
final class Discovery {
    private let lock = NSLock()
    private var stopped = false

    /// `onFound` is called on the main queue with the PC's name and address.
    init(onFound: @escaping (String, String) -> Void) {
        let thread = Thread { [weak self] in
            while let self, !self.isStopped {
                if let (name, address) = Self.search() {
                    DispatchQueue.main.async {
                        if !self.isStopped { onFound(name, address) }
                    }
                    return
                }
                Thread.sleep(forTimeInterval: 1)
            }
        }
        thread.name = "discovery"
        thread.start()
    }

    func stop() {
        lock.lock()
        stopped = true
        lock.unlock()
    }

    private var isStopped: Bool {
        lock.lock()
        defer { lock.unlock() }
        return stopped
    }

    private static func search() -> (name: String, address: String)? {
        let fd = socket(AF_INET, SOCK_DGRAM, 0)
        guard fd >= 0 else { return nil }
        defer { close(fd) }
        var timeout = timeval(tv_sec: 1, tv_usec: 0)
        setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &timeout, socklen_t(MemoryLayout<timeval>.size))

        let question = Array(Wire.discover.utf8)
        for (n, host) in wifiHosts().enumerated() {
            var to = sockaddr_in()
            to.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
            to.sin_family = sa_family_t(AF_INET)
            to.sin_port = Wire.port.bigEndian
            to.sin_addr.s_addr = host.bigEndian
            withSockaddr(&to) { _ = sendto(fd, question, question.count, 0, $0, $1) }
            if n % 16 == 15 { usleep(2000) } // don't flood the Wi-Fi
        }

        var buffer = [UInt8](repeating: 0, count: 256)
        var from = sockaddr_in()
        while true {
            var length = socklen_t(MemoryLayout<sockaddr_in>.size)
            let count = withUnsafeMutablePointer(to: &from) {
                $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                    recvfrom(fd, &buffer, buffer.count, 0, $0, &length)
                }
            }
            if count <= 0 { return nil }
            let text = String(decoding: buffer[..<count], as: UTF8.self)
            if text.hasPrefix(Wire.discoverReply) {
                return (String(text.dropFirst(Wire.discoverReply.count)),
                        String(cString: inet_ntoa(from.sin_addr)))
            }
        }
    }

    /// Every address on the phone's Wi-Fi network, or the nearest 1022 on a big one.
    private static func wifiHosts() -> [UInt32] {
        var list: UnsafeMutablePointer<ifaddrs>?
        guard getifaddrs(&list) == 0 else { return [] }
        defer { freeifaddrs(list) }
        var hosts: [UInt32] = []
        var next = list
        while let nic = next?.pointee {
            next = nic.ifa_next
            guard let address = nic.ifa_addr, let mask = nic.ifa_netmask,
                  address.pointee.sa_family == sa_family_t(AF_INET),
                  String(cString: nic.ifa_name).hasPrefix("en") else { continue }
            let own = ipv4(address)
            let span = min(~ipv4(mask), 1023)
            guard span > 1 else { continue }
            let first = own & ~span
            hosts += (first + 1)..<(first + span)
        }
        return hosts
    }

    private static func ipv4(_ address: UnsafeMutablePointer<sockaddr>) -> UInt32 {
        address.withMemoryRebound(to: sockaddr_in.self, capacity: 1) {
            UInt32(bigEndian: $0.pointee.sin_addr.s_addr)
        }
    }

    private static func withSockaddr(_ address: inout sockaddr_in,
                                     _ body: (UnsafePointer<sockaddr>, socklen_t) -> Void) {
        withUnsafePointer(to: &address) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                body($0, socklen_t(MemoryLayout<sockaddr_in>.size))
            }
        }
    }
}
