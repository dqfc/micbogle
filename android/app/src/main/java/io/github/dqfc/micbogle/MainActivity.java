package io.github.dqfc.micbogle;

import android.Manifest;
import android.app.Activity;
import android.content.Context;
import android.content.SharedPreferences;
import android.content.pm.PackageManager;
import android.os.Build;
import android.os.Bundle;
import android.view.View;
import android.view.inputmethod.InputMethodManager;
import android.widget.Button;
import android.widget.EditText;
import android.widget.TextView;

public class MainActivity extends Activity {
    private static final String PREF_ADDRESS = "address";

    private TextView status;
    private EditText address;
    private Button button;
    private Discovery discovery;
    private String foundName;
    private String foundAddress;
    private boolean permissionDenied;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.main);
        status = findViewById(R.id.status);
        address = findViewById(R.id.address);
        button = findViewById(R.id.button);
        if (savedInstanceState == null) {
            address.setText(prefs().getString(PREF_ADDRESS, ""));
        }
        button.setOnClickListener(v -> onButton());
        findViewById(R.id.pad_button).setOnClickListener(v -> onPadButton());
    }

    @Override
    protected void onStart() {
        super.onStart();
        MicService.onChange = this::update;
        update();
    }

    @Override
    protected void onStop() {
        MicService.onChange = null;
        stopDiscovery();
        super.onStop();
    }

    private SharedPreferences prefs() {
        return getPreferences(Context.MODE_PRIVATE);
    }

    private void onButton() {
        if (MicService.status != MicService.Status.IDLE) {
            MicService.stop(this);
            return;
        }
        if (!hasTarget()) return;
        if (checkSelfPermission(Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(Build.VERSION.SDK_INT >= 33
                    ? new String[]{Manifest.permission.RECORD_AUDIO, Manifest.permission.POST_NOTIFICATIONS}
                    : new String[]{Manifest.permission.RECORD_AUDIO}, 1);
            return;
        }
        connect();
    }

    private void onPadButton() {
        if (hasTarget()) PadActivity.start(this, takeTarget());
    }

    /** Whether there is a PC to connect to. If not, asks for its address. */
    private boolean hasTarget() {
        if (!address.getText().toString().trim().isEmpty()) return true;
        address.requestFocus();
        return false;
    }

    @Override
    public void onRequestPermissionsResult(int requestCode, String[] permissions, int[] results) {
        for (int i = 0; i < permissions.length; i++) {
            if (!permissions[i].equals(Manifest.permission.RECORD_AUDIO)) continue;
            permissionDenied = results[i] != PackageManager.PERMISSION_GRANTED;
            if (permissionDenied) {
                update();
            } else {
                connect();
            }
        }
    }

    private void connect() {
        permissionDenied = false;
        MicService.start(this, takeTarget());
    }

    /** The PC's address, which is also remembered for next time. */
    private String takeTarget() {
        String target = address.getText().toString().trim();
        prefs().edit().putString(PREF_ADDRESS, target).apply();
        getSystemService(InputMethodManager.class).hideSoftInputFromWindow(address.getWindowToken(), 0);
        return target;
    }

    private void update() {
        boolean idle = MicService.status == MicService.Status.IDLE;
        button.setText(idle ? R.string.connect : R.string.disconnect);
        address.setVisibility(idle ? View.VISIBLE : View.INVISIBLE);
        status.setText(statusText());
        if (idle) {
            startDiscovery();
        } else {
            stopDiscovery();
        }
    }

    private String statusText() {
        switch (MicService.status) {
            case CONNECTING:
                return getString(R.string.connecting);
            case CONNECTED:
                return getString(R.string.connected);
            case RECONNECTING:
                return getString(R.string.reconnecting);
            default:
                if (permissionDenied) return getString(R.string.error_permission);
                if (MicService.error != 0) return getString(MicService.error);
                if (foundName != null) return getString(R.string.found, foundName);
                return getString(R.string.searching);
        }
    }

    private void startDiscovery() {
        if (discovery != null || foundName != null) return;
        discovery = new Discovery((name, ip) -> runOnUiThread(() -> onFound(name, ip)));
        discovery.start();
    }

    private void stopDiscovery() {
        // Look again next time: the PC may have a new address by then.
        foundName = null;
        if (discovery == null) return;
        discovery.cancel();
        discovery = null;
    }

    private void onFound(String name, String ip) {
        if (discovery == null) return;
        discovery = null;
        foundName = name;
        // Fill in the PC, unless the user is typing an address of their own.
        String current = address.getText().toString().trim();
        if (current.isEmpty() || current.equals(foundAddress)
                || current.equals(prefs().getString(PREF_ADDRESS, ""))) {
            address.setText(ip);
        }
        foundAddress = ip;
        update();
    }
}
