import AVFoundation
import AudioToolbox

/// Records the microphone in the format the PC expects.
final class Microphone {
    private struct Failure: Error { let status: OSStatus }

    private let callbacks = DispatchQueue(label: "microphone", qos: .userInteractive)
    private var queue: AudioQueueRef?

    var isRunning: Bool { queue != nil }

    /// `onChunk` is called on a queue of the microphone's own.
    func start(onChunk: @escaping (Data) -> Void) throws {
        stop()
        let session = AVAudioSession.sharedInstance()
        // Mixing lets the phone keep playing music or a call in another app.
        try session.setCategory(.playAndRecord, options: [.mixWithOthers, .defaultToSpeaker])
        try session.setPreferredSampleRate(Wire.sampleRate)
        try session.setPreferredIOBufferDuration(0.01)
        try session.setActive(true)

        var format = AudioStreamBasicDescription(
            mSampleRate: Wire.sampleRate, mFormatID: kAudioFormatLinearPCM,
            mFormatFlags: kLinearPCMFormatFlagIsSignedInteger | kLinearPCMFormatFlagIsPacked,
            mBytesPerPacket: 2, mFramesPerPacket: 1, mBytesPerFrame: 2,
            mChannelsPerFrame: 1, mBitsPerChannel: 16, mReserved: 0)
        var created: AudioQueueRef?
        try check(AudioQueueNewInputWithDispatchQueue(&created, &format, 0, callbacks) { queue, buffer, _, _, _ in
            let size = Int(buffer.pointee.mAudioDataByteSize)
            if size > 0 {
                onChunk(Data(bytes: buffer.pointee.mAudioData, count: size))
            }
            AudioQueueEnqueueBuffer(queue, buffer, 0, nil)
        })
        guard let created else { throw Failure(status: -1) }
        queue = created
        do {
            for _ in 0..<8 {
                var buffer: AudioQueueBufferRef?
                try check(AudioQueueAllocateBuffer(created, UInt32(Wire.chunkBytes), &buffer))
                if let buffer {
                    try check(AudioQueueEnqueueBuffer(created, buffer, 0, nil))
                }
            }
            try check(AudioQueueStart(created, nil))
        } catch {
            stop()
            throw error
        }
    }

    func stop() {
        guard let queue else { return }
        self.queue = nil
        AudioQueueStop(queue, true)
        AudioQueueDispose(queue, true)
        try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
    }

    private func check(_ status: OSStatus) throws {
        if status != noErr { throw Failure(status: status) }
    }
}
