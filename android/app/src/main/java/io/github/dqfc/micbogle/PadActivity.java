package io.github.dqfc.micbogle;

import android.app.Activity;
import android.content.Context;
import android.content.Intent;
import android.graphics.Insets;
import android.net.wifi.WifiManager;
import android.os.Build;
import android.os.Bundle;
import android.view.DisplayCutout;
import android.view.View;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.WindowManager;
import android.widget.TextView;

/** The phone as a gamepad for mGBA on the PC. Connected for as long as it is on the screen. */
public class PadActivity extends Activity {
    private static final String EXTRA_ADDRESS = "address";

    private TextView status;
    private PadView pad;
    private PadConnection connection;
    private WifiManager.WifiLock wifiLock;

    static void start(Context context, String address) {
        context.startActivity(new Intent(context, PadActivity.class).putExtra(EXTRA_ADDRESS, address));
    }

    @SuppressWarnings("deprecation") // The older Wi-Fi lock is for older Android.
    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.pad);
        status = findViewById(R.id.pad_status);
        pad = findViewById(R.id.pad);
        pad.setOnButtons(held -> {
            if (connection != null) connection.setButtons(held);
        });
        findViewById(R.id.pad_close).setOnClickListener(v -> finish());

        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        // Keep clear of the camera hole.
        findViewById(R.id.pad_root).setOnApplyWindowInsetsListener((v, insets) -> {
            if (Build.VERSION.SDK_INT >= 30) {
                Insets cutout = insets.getInsets(WindowInsets.Type.displayCutout());
                v.setPadding(cutout.left, cutout.top, cutout.right, cutout.bottom);
            } else if (Build.VERSION.SDK_INT >= 28 && insets.getDisplayCutout() != null) {
                DisplayCutout cutout = insets.getDisplayCutout();
                v.setPadding(cutout.getSafeInsetLeft(), cutout.getSafeInsetTop(),
                        cutout.getSafeInsetRight(), cutout.getSafeInsetBottom());
            }
            return insets;
        });
        // Without this, Wi-Fi saves power by delivering button presses late.
        wifiLock = ((WifiManager) getApplicationContext().getSystemService(WIFI_SERVICE))
                .createWifiLock(Build.VERSION.SDK_INT >= 29
                        ? WifiManager.WIFI_MODE_FULL_LOW_LATENCY
                        : WifiManager.WIFI_MODE_FULL_HIGH_PERF, "micbogle:pad");
    }

    @Override
    protected void onStart() {
        super.onStart();
        wifiLock.acquire();
        status.setText(R.string.connecting);
        PadConnection[] mine = new PadConnection[1];
        mine[0] = new PadConnection(getIntent().getStringExtra(EXTRA_ADDRESS),
                message -> runOnUiThread(() -> {
                    if (connection == mine[0]) status.setText(message == 0 ? "" : getString(message));
                }));
        connection = mine[0];
        connection.start();
    }

    @Override
    protected void onStop() {
        connection.cancel();
        connection = null;
        pad.releaseAll();
        wifiLock.release();
        super.onStop();
    }

    @SuppressWarnings("deprecation") // The old way of hiding the bars is for older Android.
    @Override
    public void onWindowFocusChanged(boolean hasFocus) {
        super.onWindowFocusChanged(hasFocus);
        if (!hasFocus) {
            pad.releaseAll();
            return;
        }
        if (Build.VERSION.SDK_INT >= 30) {
            WindowInsetsController bars = getWindow().getInsetsController();
            if (bars == null) return;
            bars.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
            bars.hide(WindowInsets.Type.systemBars());
        } else {
            getWindow().getDecorView().setSystemUiVisibility(View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY
                    | View.SYSTEM_UI_FLAG_FULLSCREEN | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION);
        }
    }
}
