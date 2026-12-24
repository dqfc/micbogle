package io.github.dqfc.micbogle;

/** What the phone and the PC agree on. Keep in step with windows/server.go. */
final class Protocol {
    /** TCP for the audio, UDP for finding the PC. */
    static final int PORT = 48123;

    static final String DISCOVER = "MICB?";
    static final String DISCOVER_REPLY = "MICB!";

    static final byte[] MAGIC = {'M', 'I', 'C', 'B', 1};

    static final int REPLY_OK = 'K';
    static final int REPLY_BUSY = 'B';
    static final int REPLY_NO_DEVICE = 'D';

    /** 48 kHz, mono, 16-bit little endian, sent 10 ms at a time. */
    static final int SAMPLE_RATE = 48000;
    static final int CHUNK_BYTES = SAMPLE_RATE / 100 * 2;

    private Protocol() {}
}
