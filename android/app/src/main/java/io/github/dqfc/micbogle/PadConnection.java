package io.github.dqfc.micbogle;

import android.os.Process;

import java.io.IOException;
import java.io.OutputStream;
import java.net.Socket;
import java.util.concurrent.BlockingQueue;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.concurrent.TimeUnit;

/** Sends the gamepad's buttons to the PC. Keeps trying to connect until cancelled. */
final class PadConnection extends Thread {
    interface Listener {
        /** Called on this thread, with a string resource, or 0 when connected. */
        void onStatus(int message);
    }

    private final String address;
    private final Listener listener;
    // Every change is sent, so that even the quickest tap arrives.
    private final BlockingQueue<Integer> changes = new LinkedBlockingQueue<>();
    private volatile int buttons;
    private volatile boolean cancelled;
    private volatile Socket socket;

    PadConnection(String address, Listener listener) {
        super("pad");
        this.address = address;
        this.listener = listener;
    }

    /** Sets which buttons are held, as Protocol.BUTTON_ bits. */
    void setButtons(int held) {
        buttons = held;
        changes.add(held);
    }

    /** Disconnects, on which the PC lets go of all buttons. */
    void cancel() {
        cancelled = true;
        interrupt();
        Connection.close(socket);
    }

    @Override
    public void run() {
        Process.setThreadPriority(Process.THREAD_PRIORITY_URGENT_DISPLAY);
        boolean wasConnected = false;
        while (!cancelled) {
            int problem;
            try (Socket s = new Socket()) {
                socket = s;
                if (cancelled) return;
                switch (Connection.open(s, address, Protocol.AS_PAD)) {
                    case Protocol.REPLY_OK:
                        wasConnected = true;
                        listener.onStatus(0);
                        Connection.watch(s);
                        send(s.getOutputStream());
                        return;
                    case Protocol.REPLY_BUSY:
                        problem = R.string.error_busy;
                        break;
                    case Protocol.REPLY_NO_DEVICE:
                        problem = R.string.error_no_pad;
                        break;
                    default:
                        problem = R.string.error_old;
                }
            } catch (IOException | IllegalArgumentException e) {
                problem = wasConnected ? R.string.reconnecting : R.string.error_unreachable;
            } catch (InterruptedException e) {
                return;
            }
            if (cancelled) return;
            listener.onStatus(problem);
            try {
                Thread.sleep(1000);
            } catch (InterruptedException e) {
                return;
            }
        }
    }

    /** Only ends by an exception. */
    private void send(OutputStream out) throws IOException, InterruptedException {
        changes.clear(); // from before the connection
        while (true) {
            // Repeats what is held twice a second, as a sign of life.
            Integer change = changes.poll(500, TimeUnit.MILLISECONDS);
            int held = change != null ? change : buttons;
            out.write(new byte[]{(byte) held, (byte) (held >> 8)});
        }
    }
}
