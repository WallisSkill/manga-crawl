package online.wis.manga;

import android.Manifest;
import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.BroadcastReceiver;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.IntentFilter;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.net.Uri;
import android.os.BatteryManager;
import android.os.Build;
import android.os.Bundle;
import android.os.Environment;
import android.view.View;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.webkit.JavascriptInterface;
import android.webkit.WebResourceRequest;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;
import java.io.File;
import java.io.IOException;

/** Shows the frontend the Go backend serves on the loopback interface */
public class MainActivity extends Activity {
    private static final int STORAGE = 1;
    private WebView web;
    private String battery = "";

    // the reader shows it in full screen, where the status bar is hidden
    private final BroadcastReceiver batteryReceiver = new BroadcastReceiver() {
        @Override
        public void onReceive(Context context, Intent intent) {
            int level = intent.getIntExtra(BatteryManager.EXTRA_LEVEL, -1);
            int scale = intent.getIntExtra(BatteryManager.EXTRA_SCALE, -1);
            if (level < 0 || scale <= 0) {
                return;
            }
            boolean charging = intent.getIntExtra(BatteryManager.EXTRA_PLUGGED, 0) != 0;
            battery = "window.wisBattery={level:" + (level / (float) scale) + ",charging:" + charging
                    + "};window.dispatchEvent(new Event('wisbattery'))";
            web.evaluateJavascript(battery, null);
        }
    };

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        FrameLayout root = new FrameLayout(this);
        root.setBackgroundColor(Color.rgb(6, 6, 10));
        web = new WebView(this);
        web.setBackgroundColor(Color.rgb(6, 6, 10));
        root.addView(web);
        // Android 15 draws apps under the system bars, so the page is kept off them
        root.setOnApplyWindowInsetsListener((view, insets) -> {
            if (Build.VERSION.SDK_INT >= 30) {
                android.graphics.Insets bars = insets.getInsets(
                        WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                view.setPadding(bars.left, bars.top, bars.right, bars.bottom);
                return WindowInsets.CONSUMED;
            }
            return view.onApplyWindowInsets(insets);
        });
        setContentView(root);
        setUp();

        if (Build.VERSION.SDK_INT <= 29
                && checkSelfPermission(Manifest.permission.WRITE_EXTERNAL_STORAGE) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[] {Manifest.permission.WRITE_EXTERNAL_STORAGE}, STORAGE);
        } else {
            open();
        }
    }

    @Override
    public void onRequestPermissionsResult(int code, String[] permissions, int[] results) {
        if (code == STORAGE) {
            open();
        }
    }

    @SuppressLint({"SetJavaScriptEnabled", "AddJavascriptInterface"})
    private void setUp() {
        web.getSettings().setJavaScriptEnabled(true);
        web.getSettings().setDomStorageEnabled(true);
        web.addJavascriptInterface(new Native(), "WisNative");
        web.setWebViewClient(new WebViewClient() {
            @Override
            public void onPageFinished(WebView view, String url) {
                view.evaluateJavascript(battery, null);
            }

            // only the app's own pages load here, as they can reach WisNative
            @Override
            public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                if ("127.0.0.1".equals(request.getUrl().getHost())) {
                    return false;
                }
                browse(request.getUrl().toString());
                return true;
            }
        });
    }

    /** Download/WiSManga, which file managers show; the app's own folder when it can't be written */
    private File downloads() {
        File shared = new File(Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS), "WiSManga");
        try {
            shared.mkdirs();
            File probe = new File(shared, ".probe");
            probe.delete();
            if (probe.createNewFile()) {
                probe.delete();
                return shared;
            }
        } catch (IOException | SecurityException e) {
            // falls through to the app's own folder
        }
        File own = getExternalFilesDir("WiSManga");
        return own != null ? own : new File(getFilesDir(), "WiSManga");
    }

    private void open() {
        String url = Backend.start(getFilesDir().getAbsolutePath(), downloads().getAbsolutePath());
        if (url.isEmpty()) {
            web.loadData("WiSManga could not start", "text/plain", "utf-8");
        } else {
            web.loadUrl(url);
        }
    }

    private void browse(String url) {
        Uri uri = Uri.parse(url);
        if (!"https".equals(uri.getScheme()) && !"http".equals(uri.getScheme())) {
            return;
        }
        try {
            startActivity(new Intent(Intent.ACTION_VIEW, uri));
        } catch (ActivityNotFoundException e) {
            // no browser on this phone
        }
    }

    @Override
    protected void onResume() {
        super.onResume();
        registerReceiver(batteryReceiver, new IntentFilter(Intent.ACTION_BATTERY_CHANGED));
        Backend.resume();
    }

    @Override
    protected void onPause() {
        unregisterReceiver(batteryReceiver);
        super.onPause();
    }

    @Override
    @SuppressWarnings("deprecation")
    public void onBackPressed() {
        web.evaluateJavascript("!!(window.wisBack && window.wisBack())", handled -> {
            if (!"true".equals(handled)) {
                // a download goes on, so the app steps back rather than closing
                moveTaskToBack(true);
            }
        });
    }

    @Override
    protected void onDestroy() {
        web.destroy();
        super.onDestroy();
    }

    /** What the page calls (frontend/src/remote.ts) */
    private final class Native {
        @JavascriptInterface
        @SuppressWarnings("deprecation")
        public void fullscreen(boolean on) {
            runOnUiThread(() -> {
                if (Build.VERSION.SDK_INT >= 30) {
                    WindowInsetsController bars = getWindow().getInsetsController();
                    if (bars == null) {
                        return;
                    }
                    bars.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
                    if (on) {
                        bars.hide(WindowInsets.Type.systemBars());
                    } else {
                        bars.show(WindowInsets.Type.systemBars());
                    }
                } else {
                    getWindow().getDecorView().setSystemUiVisibility(on
                            ? View.SYSTEM_UI_FLAG_FULLSCREEN | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION | View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY
                            : View.SYSTEM_UI_FLAG_VISIBLE);
                }
            });
        }

        @JavascriptInterface
        public void running(boolean on) {
            runOnUiThread(() -> {
                Intent service = new Intent(MainActivity.this, DownloadService.class);
                if (!on) {
                    stopService(service);
                    return;
                }
                if (Build.VERSION.SDK_INT >= 33
                        && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
                    requestPermissions(new String[] {Manifest.permission.POST_NOTIFICATIONS}, 2);
                }
                try {
                    startForegroundService(service);
                } catch (RuntimeException e) {
                    // not allowed from the background: the download goes on while the app is open
                }
            });
        }

        @JavascriptInterface
        public String clipboard() {
            ClipData clip = getSystemService(ClipboardManager.class).getPrimaryClip();
            if (clip == null || clip.getItemCount() == 0) {
                return "";
            }
            return String.valueOf(clip.getItemAt(0).coerceToText(MainActivity.this));
        }

        @JavascriptInterface
        public void open(String url) {
            runOnUiThread(() -> browse(url));
        }
    }
}
