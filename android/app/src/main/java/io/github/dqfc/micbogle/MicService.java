package io.github.dqfc.micbogle;

import android.annotation.SuppressLint;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.media.AudioFormat;
import android.media.AudioRecord;
import android.media.MediaRecorder;
import android.net.wifi.WifiManager;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import android.os.PowerManager;
import android.os.Process;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.nio.charset.StandardCharsets;

/** Streams the microphone to the PC. A foreground service, so it keeps going with the screen off. */
public class MicService extends Service {
    enum Status { IDLE, CONNECTING, CONNECTED, RECONNECTING }

    private static final String EXTRA_ADDRESS = "address";
    private static final String CHANNEL = "mic";

    // Read and written on the main thread only.
    static Status status = Status.IDLE;
    /** Why the last connection ended, as a string resource, or 0. */
    static int error;
    static Runnable onChange;

    private final Handler main = new Handler(Looper.getMainLooper());
    private Session session;
    private PowerManager.WakeLock wakeLock;
    private WifiManager.WifiLock wifiLock;

    static void start(Context context, String address) {
        context.startForegroundService(
                new Intent(context, MicService.class).putExtra(EXTRA_ADDRESS, address));
    }

    static void stop(Context context) {
        context.stopService(new Intent(context, MicService.class));
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }

    @SuppressWarnings("deprecation") // The replacement Wi-Fi lock only works with the screen on.
    @Override
    public void onCreate() {
        super.onCreate();
        wakeLock = getSystemService(PowerManager.class)
                .newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "micbogle:mic");
        wifiLock = ((WifiManager) getApplicationContext().getSystemService(WIFI_SERVICE))
                .createWifiLock(WifiManager.WIFI_MODE_FULL_HIGH_PERF, "micbogle:mic");
    }

    @SuppressLint("WakelockTimeout") // Held for as long as the user keeps the mic connected.
    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        showNotification();
        if (session != null) session.cancel();
        if (!wakeLock.isHeld()) wakeLock.acquire();
        if (!wifiLock.isHeld()) wifiLock.acquire();
        session = new Session(intent.getStringExtra(EXTRA_ADDRESS));
        publish(Status.CONNECTING, 0);
        session.start();
        return START_NOT_STICKY;
    }

    @Override
    public void onDestroy() {
        if (session != null) {
            session.cancel();
            session = null;
            publish(Status.IDLE, 0);
        }
        if (wakeLock.isHeld()) wakeLock.release();
        if (wifiLock.isHeld()) wifiLock.release();
        super.onDestroy();
    }

    private static void publish(Status newStatus, int newError) {
        status = newStatus;
        error = newError;
        if (onChange != null) onChange.run();
    }

    private void showNotification() {
        getSystemService(NotificationManager.class).createNotificationChannel(new NotificationChannel(
                CHANNEL, getString(R.string.app_name), NotificationManager.IMPORTANCE_LOW));
        PendingIntent open = PendingIntent.getActivity(this, 0,
                new Intent(this, MainActivity.class), PendingIntent.FLAG_IMMUTABLE);
        Notification notification = new Notification.Builder(this, CHANNEL)
                .setSmallIcon(R.drawable.ic_mic)
                .setContentTitle(getString(R.string.running))
                .setContentIntent(open)
                .setOngoing(true)
                .build();
        if (Build.VERSION.SDK_INT >= 30) {
            startForeground(1, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE);
        } else {
            startForeground(1, notification);
        }
    }

    /** Ends the connection for good; retrying would not help. */
    private static final class Fatal extends Exception {
        final int message;

        Fatal(int message) {
            this.message = message;
        }
    }

    /** One press of Connect: connects, streams, and reconnects until cancelled. */
    private final class Session extends Thread {
        private final String address;
        private volatile boolean cancelled;
        private volatile Socket socket;

        Session(String address) {
            super("mic");
            this.address = address;
        }

        void cancel() {
            cancelled = true;
            interrupt();
            closeSocket();
        }

        private void closeSocket() {
            Socket s = socket;
            if (s == null) return;
            // Closing can touch the network, which the main thread may not do.
            new Thread(() -> {
                try {
                    s.close();
                } catch (IOException ignored) {
                }
            }).start();
        }

        private void post(Status newStatus, int newError) {
            main.post(() -> {
                if (session != this) return;
                if (newStatus == Status.IDLE) {
                    session = null;
                    stopSelf();
                }
                publish(newStatus, newError);
            });
        }

        @Override
        public void run() {
            Process.setThreadPriority(Process.THREAD_PRIORITY_URGENT_AUDIO);
            boolean wasConnected = false;
            while (!cancelled) {
                try (Socket s = new Socket()) {
                    socket = s;
                    if (cancelled) return;
                    connect(s);
                    wasConnected = true;
                    post(Status.CONNECTED, 0);
                    stream(s);
                } catch (Fatal e) {
                    post(Status.IDLE, e.message);
                    return;
                } catch (IOException | IllegalArgumentException e) {
                    if (cancelled) return;
                    if (!wasConnected) {
                        post(Status.IDLE, R.string.error_unreachable);
                        return;
                    }
                    post(Status.RECONNECTING, 0);
                }
                try {
                    Thread.sleep(1000);
                } catch (InterruptedException e) {
                    return;
                }
            }
        }

        private void connect(Socket s) throws IOException, Fatal {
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
            hello.write(length);
            hello.write(name, 0, length);
            s.getOutputStream().write(hello.toByteArray());

            switch (s.getInputStream().read()) {
                case Protocol.REPLY_OK:
                    return;
                case Protocol.REPLY_BUSY:
                    throw new Fatal(R.string.error_busy);
                case Protocol.REPLY_NO_DEVICE:
                    throw new Fatal(R.string.error_no_device);
                default:
                    throw new IOException("unexpected reply");
            }
        }

        @SuppressLint("MissingPermission") // MainActivity checks before starting the service.
        private void stream(Socket s) throws IOException, Fatal {
            int minimum = AudioRecord.getMinBufferSize(Protocol.SAMPLE_RATE,
                    AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT);
            AudioRecord mic;
            try {
                mic = new AudioRecord(MediaRecorder.AudioSource.MIC, Protocol.SAMPLE_RATE,
                        AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT,
                        // Half a second, so nothing is lost while the Wi-Fi stalls.
                        Math.max(minimum, Protocol.CHUNK_BYTES * 50));
            } catch (IllegalArgumentException | SecurityException e) {
                throw new Fatal(R.string.error_mic);
            }
            try {
                if (mic.getState() != AudioRecord.STATE_INITIALIZED) {
                    throw new Fatal(R.string.error_mic);
                }
                mic.startRecording();
                if (mic.getRecordingState() != AudioRecord.RECORDSTATE_RECORDING) {
                    throw new Fatal(R.string.error_mic);
                }
                watch(s);
                OutputStream out = s.getOutputStream();
                byte[] chunk = new byte[Protocol.CHUNK_BYTES];
                while (!cancelled) {
                    int n = mic.read(chunk, 0, chunk.length);
                    if (n <= 0) throw new Fatal(R.string.error_mic);
                    out.write(chunk, 0, n);
                }
            } catch (IllegalStateException e) {
                throw new Fatal(R.string.error_mic);
            } finally {
                mic.release();
            }
        }

        /** Closes the socket, which ends stream(), as soon as the PC goes quiet. */
        private void watch(Socket s) {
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
            }, "mic-watch").start();
        }
    }
}
