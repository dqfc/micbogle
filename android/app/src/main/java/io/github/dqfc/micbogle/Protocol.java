package io.github.dqfc.micbogle;

/** What the phone and the PC agree on. Keep in step with pc/server.go. */
final class Protocol {
    /** TCP for the phone, UDP for finding the PC. */
    static final int PORT = 48123;

    static final String DISCOVER = "MICB?";
    static final String DISCOVER_REPLY = "MICB!";

    static final byte[] MAGIC = {'M', 'I', 'C', 'B'};
    /** What the phone is, sent after MAGIC. */
    static final int AS_MIC = 1;
    static final int AS_PAD = 2;

    static final int REPLY_OK = 'K';
    static final int REPLY_BUSY = 'B';
    static final int REPLY_NO_DEVICE = 'D';

    /** 48 kHz, mono, 16-bit little endian, sent 10 ms at a time. */
    static final int SAMPLE_RATE = 48000;
    static final int CHUNK_BYTES = SAMPLE_RATE / 100 * 2;

    /** Held buttons are sent as these bits, in two bytes, little endian. */
    static final int BUTTON_A = 1;
    static final int BUTTON_B = 1 << 1;
    static final int BUTTON_SELECT = 1 << 2;
    static final int BUTTON_START = 1 << 3;
    static final int BUTTON_RIGHT = 1 << 4;
    static final int BUTTON_LEFT = 1 << 5;
    static final int BUTTON_UP = 1 << 6;
    static final int BUTTON_DOWN = 1 << 7;
    static final int BUTTON_R = 1 << 8;
    static final int BUTTON_L = 1 << 9;

    private Protocol() {}
}
