package io.github.dqfc.micbogle;

import java.io.IOException;
import java.net.DatagramPacket;
import java.net.DatagramSocket;
import java.net.InetAddress;
import java.net.InterfaceAddress;
import java.net.NetworkInterface;
import java.net.SocketTimeoutException;
import java.nio.charset.StandardCharsets;
import java.util.Collections;

/** Asks the local network "is there a Micbogle PC here?" until one answers. */
final class Discovery extends Thread {
    interface Listener {
        /** Called on the discovery thread. */
        void onFound(String name, String address);
    }

    private final Listener listener;
    private volatile boolean stopped;
    private volatile DatagramSocket socket;

    Discovery(Listener listener) {
        super("discovery");
        this.listener = listener;
    }

    void cancel() {
        stopped = true;
        DatagramSocket s = socket;
        if (s != null) s.close();
    }

    @Override
    public void run() {
        while (!stopped) {
            try (DatagramSocket s = new DatagramSocket()) {
                socket = s;
                s.setBroadcast(true);
                s.setSoTimeout(1500);
                ask(s);
                byte[] buf = new byte[256];
                DatagramPacket reply = new DatagramPacket(buf, buf.length);
                s.receive(reply);
                String text = new String(buf, 0, reply.getLength(), StandardCharsets.UTF_8);
                if (text.startsWith(Protocol.DISCOVER_REPLY) && !stopped) {
                    listener.onFound(text.substring(Protocol.DISCOVER_REPLY.length()),
                            reply.getAddress().getHostAddress());
                    return;
                }
            } catch (SocketTimeoutException e) {
                // Nobody answered, ask again.
            } catch (IOException e) {
                // Usually no Wi-Fi yet.
                try {
                    Thread.sleep(1500);
                } catch (InterruptedException ignored) {
                    return;
                }
            }
        }
    }

    private static void ask(DatagramSocket s) throws IOException {
        byte[] msg = Protocol.DISCOVER.getBytes(StandardCharsets.UTF_8);
        for (NetworkInterface nic : Collections.list(NetworkInterface.getNetworkInterfaces())) {
            if (!nic.isUp() || nic.isLoopback()) continue;
            for (InterfaceAddress a : nic.getInterfaceAddresses()) {
                InetAddress broadcast = a.getBroadcast();
                if (broadcast == null) continue;
                try {
                    s.send(new DatagramPacket(msg, msg.length, broadcast, Protocol.PORT));
                } catch (IOException ignored) {
                    // This network doesn't take broadcasts; try the others.
                }
            }
        }
    }
}
