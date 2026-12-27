package io.github.dqfc.micbogle;

import android.os.Build;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.net.SocketException;
import java.nio.charset.StandardCharsets;

/** The start and end of a connection, which are the same for the microphone and the gamepad. */
final class Connection {
    private Connection() {}

    /**
     * Connects and introduces this phone.
     *
     * @return the PC's reply, or -1 if it hung up, as a Micbogle that is too old does
     */
    static int open(Socket s, String address, int kind) throws IOException {
        s.setTcpNoDelay(true);
        // Enough to ride out a Wi-Fi stall, but not to pile up seconds of old sound.
        s.setSendBufferSize(64 * 1024);
        s.connect(new InetSocketAddress(address, Protocol.PORT), 4000);
        // The PC sends a byte every second. Silence means it is gone.
        s.setSoTimeout(4000);

        byte[] name = Build.MODEL.getBytes(StandardCharsets.UTF_8);
        int length = Math.min(name.length, 64);
        ByteArrayOutputStream hello = new ByteArrayOutputStream();
        hello.write(Protocol.MAGIC, 0, Protocol.MAGIC.length);
        hello.write(kind);
        hello.write(length);
        hello.write(name, 0, length);
        try {
            s.getOutputStream().write(hello.toByteArray());
            return s.getInputStream().read();
        } catch (SocketException e) {
            return -1;
        }
    }

    /** Closes the socket, which ends any writing to it, as soon as the PC goes quiet. */
    static void watch(Socket s) {
        new Thread(() -> {
            try {
                InputStream in = s.getInputStream();
                byte[] buf = new byte[64];
                while (in.read(buf) >= 0) {
                    // Just a sign of life.
                }
            } catch (IOException ignored) {
            }
            try {
                s.close();
            } catch (IOException ignored) {
            }
        }, "watch").start();
    }

    /** Closes the socket, if any, from the main thread, which may not touch the network. */
    static void close(Socket s) {
        if (s == null) return;
        new Thread(() -> {
            try {
                s.close();
            } catch (IOException ignored) {
            }
        }).start();
    }
}
