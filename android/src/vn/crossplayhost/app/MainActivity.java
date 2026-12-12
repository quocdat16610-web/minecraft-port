package vn.crossplayhost.app;

import android.annotation.SuppressLint;
import android.app.Activity;
import android.app.ActivityManager;
import android.app.AlertDialog;
import android.content.DialogInterface;
import android.os.Build;
import android.os.PowerManager;
import android.provider.Settings;
import android.app.DownloadManager;
import android.content.ActivityNotFoundException;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.net.Uri;
import android.net.wifi.WifiManager;
import android.os.Bundle;
import android.os.Environment;
import android.text.InputType;
import android.util.TypedValue;
import android.view.View;
import android.view.ViewGroup;
import android.webkit.CookieManager;
import android.webkit.DownloadListener;
import android.webkit.JavascriptInterface;
import android.webkit.URLUtil;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Button;
import android.widget.EditText;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;

import org.json.JSONObject;

import java.net.DatagramPacket;
import java.net.DatagramSocket;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.InterfaceAddress;
import java.net.NetworkInterface;
import java.net.SocketTimeoutException;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Enumeration;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * Crossplay Host cho Android – v1: điều khiển server đang chạy trên máy tính.
 * Tìm máy tính trong Wi-Fi (UDP 25601), rồi mở giao diện điều khiển (http://ip:25600, cần mã PIN) trong WebView.
 */
public class MainActivity extends Activity {

    static final int CONTROL_PORT = 25600;
    static final int DISCOVER_PORT = 25601;
    static final int FILE_CHOOSER = 42;

    static final int BG = 0xff121418, CARD = 0xff1b1e24, LINE = 0xff2b3039, TEXT = 0xffe9ebef,
            MUTE = 0xff9aa2ae, GREEN = 0xff43a047, BLUE = 0xff3d7bd9, GREY = 0xff2a2f38, AMBER = 0xffe3a33a;

    static class Pc {
        String ip, name = "", host = "", phase = "";
        int port = CONTROL_PORT;
    }

    FrameLayout root;
    View homeView;
    View connectView;
    boolean hostMode;
    WebView web;
    View errorView;
    LinearLayout results;
    TextView status;
    Button scanBtn;
    EditText addrEdit;
    String currentUrl;
    volatile boolean scanning;
    ValueCallback<Uri[]> fileCallback;
    final Map<String, Pc> found = Collections.synchronizedMap(new LinkedHashMap<String, Pc>());

    // ------------------------------------------------------------------ tiện ích UI

    int dp(float v) {
        return (int) TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v, getResources().getDisplayMetrics());
    }

    GradientDrawable box(int color, int stroke, float r) {
        GradientDrawable d = new GradientDrawable();
        d.setColor(color);
        d.setCornerRadius(dp(r));
        if (stroke != 0) d.setStroke(dp(1), stroke);
        return d;
    }

    TextView text(String s, float sp, int color, boolean bold) {
        TextView t = new TextView(this);
        t.setText(s);
        t.setTextSize(TypedValue.COMPLEX_UNIT_SP, sp);
        t.setTextColor(color);
        if (bold) t.setTypeface(Typeface.DEFAULT_BOLD);
        t.setLineSpacing(dp(2), 1f);
        return t;
    }

    Button button(String s, int color) {
        Button b = new Button(this);
        b.setText(s);
        b.setAllCaps(false);
        b.setTextColor(Color.WHITE);
        b.setTextSize(TypedValue.COMPLEX_UNIT_SP, 15);
        b.setTypeface(Typeface.DEFAULT_BOLD);
        b.setBackground(box(color, 0, 10));
        b.setPadding(dp(14), dp(10), dp(14), dp(10));
        return b;
    }

    LinearLayout card() {
        LinearLayout c = new LinearLayout(this);
        c.setOrientation(LinearLayout.VERTICAL);
        c.setBackground(box(CARD, LINE, 14));
        c.setPadding(dp(16), dp(14), dp(16), dp(14));
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(-1, -2);
        lp.bottomMargin = dp(12);
        c.setLayoutParams(lp);
        return c;
    }

    LinearLayout.LayoutParams top(int m) {
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(-1, -2);
        lp.topMargin = dp(m);
        return lp;
    }

    void toast(String s) {
        Toast.makeText(this, s, Toast.LENGTH_LONG).show();
    }

    SharedPreferences prefs() {
        return getSharedPreferences("crossplay", MODE_PRIVATE);
    }

    // ------------------------------------------------------------------ vòng đời

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        getWindow().setStatusBarColor(BG);
        getWindow().setNavigationBarColor(BG);
        root = new FrameLayout(this);
        root.setBackgroundColor(BG);
        setContentView(root);
        homeView = buildHomeView();
        root.addView(homeView);
        connectView = buildConnectView();
        connectView.setVisibility(View.GONE);
        root.addView(connectView);

        String last = prefs().getString("last", "");
        if (HostService.running) {
            openHostPanel();
        } else if (!last.isEmpty() && "remote".equals(prefs().getString("mode", "")) && state == null) {
            openPanel(last);
        } else {
            showHome();
        }
    }

    @Override
    protected void onNewIntent(Intent i) {
        super.onNewIntent(i);
        if (HostService.running && web == null) openHostPanel();
    }

    // ---------------------------------------------------------------- màn hình chính

    View buildHomeView() {
        ScrollView scroll = new ScrollView(this);
        scroll.setFillViewport(true);
        LinearLayout col = new LinearLayout(this);
        col.setOrientation(LinearLayout.VERTICAL);
        col.setPadding(dp(16), dp(24), dp(16), dp(24));
        scroll.addView(col);
        col.addView(text("Crossplay Host", 28, TEXT, true));
        TextView sub = text("Minecraft Java (TLauncher) và Bedrock (điện thoại) chơi chung một world.", 14, MUTE, false);
        sub.setLayoutParams(top(2));
        col.addView(sub);

        LinearLayout a = card();
        ((LinearLayout.LayoutParams) a.getLayoutParams()).topMargin = dp(18);
        a.addView(text("🖥  Điều khiển server trên máy tính", 18, TEXT, true));
        TextView ad = text("Máy tính chạy Crossplay Host (khuyên dùng – mạnh, ổn định). Điện thoại dùng để bật/tắt server, xem log, thêm bạn vào whitelist.", 13.5f, MUTE, false);
        ad.setLayoutParams(top(4));
        a.addView(ad);
        Button ab = button("Chọn máy tính", BLUE);
        ab.setLayoutParams(top(10));
        ab.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { showConnect(); }
        });
        a.addView(ab);
        col.addView(a);

        LinearLayout b = card();
        b.addView(text("📱  Chạy server trên điện thoại này", 18, TEXT, true));
        TextView bd = text("Thử nghiệm. Không cần máy tính: điện thoại làm server cho bạn bè cùng Wi-Fi. Cần máy mạnh (khuyên ≥ 6 GB RAM), nên cắm sạc. Lần đầu tải khoảng 250 MB.", 13.5f, MUTE, false);
        bd.setLayoutParams(top(4));
        b.addView(bd);
        Button bb = button("Chạy server trên máy này", GREEN);
        bb.setLayoutParams(top(10));
        bb.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { confirmHost(); }
        });
        b.addView(bb);
        col.addView(b);

        if (!HostService.lastError.isEmpty()) {
            TextView e = text("Lần trước: " + HostService.lastError, 13, 0xffff9a9a, false);
            e.setLayoutParams(top(6));
            col.addView(e);
        }
        return scroll;
    }

    void showHome() {
        closeWeb();
        connectView.setVisibility(View.GONE);
        root.removeView(homeView);
        homeView = buildHomeView();
        root.addView(homeView, 0);
        homeView.setVisibility(View.VISIBLE);
    }

    void closeWeb() {
        if (web != null) {
            root.removeView(web);
            web.destroy();
            web = null;
        }
        if (errorView != null) {
            root.removeView(errorView);
            errorView = null;
        }
        hostMode = false;
    }

    long totalRamMB() {
        ActivityManager.MemoryInfo mi = new ActivityManager.MemoryInfo();
        ((ActivityManager) getSystemService(ACTIVITY_SERVICE)).getMemoryInfo(mi);
        return mi.totalMem / (1024 * 1024);
    }

    boolean isArm64() {
        for (String abi : Build.SUPPORTED_64_BIT_ABIS) if ("arm64-v8a".equals(abi)) return true;
        return false;
    }

    void confirmHost() {
        if (HostService.running) {
            openHostPanel();
            return;
        }
        if (!isArm64()) {
            new AlertDialog.Builder(this).setTitle("Máy không hỗ trợ")
                    .setMessage("Chạy server cần điện thoại 64-bit (ARM64). Máy này chỉ dùng được chế độ điều khiển máy tính.")
                    .setPositiveButton("OK", null).show();
            return;
        }
        long ram = totalRamMB();
        String msg = "Máy có khoảng " + (ram / 1024.0 > 0 ? String.format(java.util.Locale.US, "%.1f", ram / 1024.0) : "?") + " GB RAM.\n\n"
                + "• Server dùng khoảng 1,5–2 GB RAM, máy sẽ nóng và tốn pin – hãy cắm sạc.\n"
                + "• Lần đầu tải ~250 MB (Java, Paper, Geyser). Cần Wi-Fi có Internet.\n"
                + "• Bạn bè cùng Wi-Fi vào được. Chơi khác mạng trên điện thoại chưa hỗ trợ playit.\n"
                + "• Vừa làm server vừa chơi Minecraft trên cùng máy chỉ nên với máy ≥ 8 GB RAM.";
        if (ram > 0 && ram < 3500) {
            new AlertDialog.Builder(this).setTitle("RAM quá ít")
                    .setMessage(msg + "\n\nMáy dưới 4 GB RAM gần như chắc chắn bị hệ điều hành tắt server. Hãy dùng máy tính làm server.")
                    .setPositiveButton("OK", null).show();
            return;
        }
        new AlertDialog.Builder(this).setTitle(ram < 6000 ? "⚠ Máy hơi yếu – vẫn thử?" : "Chạy server trên điện thoại?")
                .setMessage(msg)
                .setPositiveButton("Bắt đầu", new DialogInterface.OnClickListener() {
                    public void onClick(DialogInterface d, int w) { startHost(); }
                })
                .setNegativeButton("Huỷ", null).show();
    }

    @SuppressLint("BatteryLife")
    void startHost() {
        try {
            PowerManager pm = (PowerManager) getSystemService(POWER_SERVICE);
            if (!pm.isIgnoringBatteryOptimizations(getPackageName())) {
                startActivity(new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:" + getPackageName())));
                toast("Hãy cho phép \"Không tối ưu pin\" để server không bị tắt khi tắt màn hình.");
            }
        } catch (Exception ignored) {
        }
        prefs().edit().putString("mode", "host").apply();
        startForegroundService(new Intent(this, HostService.class).setAction(HostService.ACTION_START));
        showWaiting();
    }

    void showWaiting() {
        homeView.setVisibility(View.GONE);
        connectView.setVisibility(View.GONE);
        final LinearLayout col = new LinearLayout(this);
        col.setOrientation(LinearLayout.VERTICAL);
        col.setPadding(dp(20), dp(80), dp(20), dp(20));
        col.addView(text("Đang khởi động Crossplay Host…", 20, TEXT, true));
        col.addView(text("Bảng điều khiển sẽ mở trong giây lát. Sau đó bấm \"▶ Mở server\".", 14, MUTE, false));
        errorView = col;
        root.addView(col, new FrameLayout.LayoutParams(-1, -1));
        new Thread(new Runnable() {
            public void run() {
                long end = System.currentTimeMillis() + 25000;
                boolean ok = false;
                while (System.currentTimeMillis() < end && HostService.running) {
                    try {
                        if (HostService.http("GET", "/api/ping").contains("crossplay-host")) { ok = true; break; }
                    } catch (Exception ignored) {
                    }
                    try { Thread.sleep(500); } catch (InterruptedException ignored) { }
                }
                final boolean fok = ok;
                runOnUiThread(new Runnable() {
                    public void run() {
                        if (fok) openHostPanel();
                        else {
                            showHome();
                            new AlertDialog.Builder(MainActivity.this).setTitle("Không khởi động được")
                                    .setMessage(HostService.lastError.isEmpty() ? "Lõi Crossplay không phản hồi." : HostService.lastError)
                                    .setPositiveButton("OK", null).show();
                        }
                    }
                });
            }
        }).start();
    }

    void openHostPanel() {
        openPanel(HostService.BASE);
        hostMode = true;
    }

    @Override
    public void onBackPressed() {
        if (web != null && web.canGoBack()) {
            web.goBack();
        } else if (hostMode) {
            moveTaskToBack(true); // server vẫn chạy nền
        } else if (web != null || errorView != null || connectView.getVisibility() == View.VISIBLE) {
            showHome();
        } else {
            super.onBackPressed();
        }
    }

    @Override
    protected void onActivityResult(int req, int res, Intent data) {
        if (req == FILE_CHOOSER && fileCallback != null) {
            fileCallback.onReceiveValue(WebChromeClient.FileChooserParams.parseResult(res, data));
            fileCallback = null;
            return;
        }
        super.onActivityResult(req, res, data);
    }

    // ------------------------------------------------------------- màn hình kết nối

    View buildConnectView() {
        ScrollView scroll = new ScrollView(this);
        scroll.setFillViewport(true);
        LinearLayout col = new LinearLayout(this);
        col.setOrientation(LinearLayout.VERTICAL);
        col.setPadding(dp(16), dp(20), dp(16), dp(24));
        scroll.addView(col);

        col.addView(text("Crossplay Host", 26, TEXT, true));
        TextView sub = text("Điều khiển server Minecraft đang chạy trên máy tính: bật/tắt, xem log, whitelist, gửi địa chỉ cho bạn bè.", 14, MUTE, false);
        sub.setLayoutParams(top(2));
        col.addView(sub);

        LinearLayout c1 = card();
        ((LinearLayout.LayoutParams) c1.getLayoutParams()).topMargin = dp(16);
        c1.addView(text("Máy tính trong mạng", 17, TEXT, true));
        status = text("", 13, MUTE, false);
        status.setLayoutParams(top(4));
        c1.addView(status);
        scanBtn = button("🔍  Tìm máy tính", GREEN);
        scanBtn.setLayoutParams(top(10));
        scanBtn.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { scan(); }
        });
        c1.addView(scanBtn);
        results = new LinearLayout(this);
        results.setOrientation(LinearLayout.VERTICAL);
        c1.addView(results);
        col.addView(c1);

        LinearLayout c2 = card();
        c2.addView(text("Nhập địa chỉ thủ công", 17, TEXT, true));
        TextView h = text("Xem ở máy tính: tab \"📱 Điều khiển từ xa\" (vd. 192.168.1.7:25600).", 13, MUTE, false);
        h.setLayoutParams(top(4));
        c2.addView(h);
        addrEdit = new EditText(this);
        addrEdit.setHint("192.168.1.x:25600");
        addrEdit.setText(prefs().getString("manual", ""));
        addrEdit.setSingleLine(true);
        addrEdit.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI);
        addrEdit.setTextColor(TEXT);
        addrEdit.setHintTextColor(0xff666c78);
        addrEdit.setBackground(box(0xff0f1115, LINE, 8));
        addrEdit.setPadding(dp(12), dp(10), dp(12), dp(10));
        addrEdit.setLayoutParams(top(10));
        c2.addView(addrEdit);
        Button go = button("Kết nối", BLUE);
        go.setLayoutParams(top(10));
        go.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) {
                String a = addrEdit.getText().toString().trim();
                if (a.isEmpty()) {
                    toast("Hãy nhập địa chỉ máy tính");
                    return;
                }
                prefs().edit().putString("manual", a).apply();
                openPanel(normalize(a));
            }
        });
        c2.addView(go);
        col.addView(c2);

        LinearLayout c3 = card();
        c3.addView(text("Chuẩn bị trên máy tính (1 lần)", 17, TEXT, true));
        TextView g = text(
                "1. Mở Crossplay Host trên máy tính.\n"
                        + "2. Vào tab \"📱 Điều khiển từ xa\" → tick \"Bật điều khiển từ xa\". Ghi nhớ mã PIN 6 số.\n"
                        + "3. Bấm \"🛡 Mở tường lửa Windows\" ở cuối trang → chọn Yes.\n"
                        + "4. Điện thoại dùng chung Wi-Fi với máy tính → bấm \"Tìm máy tính\".\n\n"
                        + "Không thấy máy? Nhập tay địa chỉ hiện trên máy tính. Wi-Fi khách (Guest) và router bật \"AP Isolation\" sẽ chặn kết nối.",
                13.5f, MUTE, false);
        g.setLayoutParams(top(6));
        c3.addView(g);
        col.addView(c3);
        return scroll;
    }

    static String normalize(String a) {
        a = a.trim();
        if (a.startsWith("http://") || a.startsWith("https://")) return a.replaceAll("/+$", "");
        if (!a.matches(".*:\\d+$")) a = a + ":" + CONTROL_PORT;
        return "http://" + a;
    }

    void showConnect() {
        closeWeb();
        homeView.setVisibility(View.GONE);
        connectView.setVisibility(View.VISIBLE);
        if (found.isEmpty()) scan();
    }

    // ------------------------------------------------------------------ WebView

    class Bridge {
        @JavascriptInterface
        public void addServer(final String name, final String host, final String port) {
            runOnUiThread(new Runnable() {
                public void run() { addToMinecraft(name, host, port); }
            });
        }

        @JavascriptInterface
        public void switchPC() {
            runOnUiThread(new Runnable() {
                public void run() {
                    if (!hostMode) prefs().edit().remove("last").apply();
                    showHome();
                }
            });
        }

        @JavascriptInterface
        public boolean isHost() {
            return hostMode;
        }

        @JavascriptInterface
        public void stopHost() {
            runOnUiThread(new Runnable() {
                public void run() {
                    startService(new Intent(MainActivity.this, HostService.class).setAction(HostService.ACTION_STOP));
                    prefs().edit().putString("mode", "").apply();
                    toast("Đang lưu world và tắt server…");
                    showHome();
                }
            });
        }
    }

    @SuppressLint({"SetJavaScriptEnabled", "AddJavascriptInterface"})
    void openPanel(final String url) {
        currentUrl = url;
        connectView.setVisibility(View.GONE);
        homeView.setVisibility(View.GONE);
        if (errorView != null) {
            root.removeView(errorView);
            errorView = null;
        }
        if (web != null) {
            root.removeView(web);
            web.destroy();
        }
        web = new WebView(this);
        web.setBackgroundColor(BG);
        WebSettings ws = web.getSettings();
        ws.setJavaScriptEnabled(true);
        ws.setDomStorageEnabled(true);
        ws.setAllowFileAccess(false);
        CookieManager.getInstance().setAcceptCookie(true);
        web.addJavascriptInterface(new Bridge(), "CrossplayApp");
        web.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
                Uri u = r.getUrl();
                if (url.startsWith(u.getScheme() + "://" + u.getAuthority())) return false;
                try {
                    startActivity(new Intent(Intent.ACTION_VIEW, u)); // link ngoài (playit.gg…) mở bằng trình duyệt
                } catch (ActivityNotFoundException ignored) {
                }
                return true;
            }

            @Override
            public void onPageFinished(WebView v, String u) {
                if (!url.equals(HostService.BASE)) prefs().edit().putString("last", url).putString("mode", "remote").apply();
                CookieManager.getInstance().flush();
            }

            @Override
            public void onReceivedError(WebView v, WebResourceRequest r, WebResourceError e) {
                if (r.isForMainFrame()) showError(url, String.valueOf(e.getDescription()));
            }
        });
        web.setWebChromeClient(new WebChromeClient() {
            @Override
            public boolean onShowFileChooser(WebView v, ValueCallback<Uri[]> cb, FileChooserParams p) {
                if (fileCallback != null) fileCallback.onReceiveValue(null);
                fileCallback = cb;
                try {
                    startActivityForResult(p.createIntent(), FILE_CHOOSER);
                } catch (ActivityNotFoundException e) {
                    fileCallback = null;
                    return false;
                }
                return true;
            }
        });
        web.setDownloadListener(new DownloadListener() {
            public void onDownloadStart(String u, String ua, String cd, String mime, long len) {
                try {
                    DownloadManager.Request req = new DownloadManager.Request(Uri.parse(u));
                    req.addRequestHeader("Cookie", CookieManager.getInstance().getCookie(u));
                    String name = URLUtil.guessFileName(u, cd, mime);
                    req.setDestinationInExternalPublicDir(Environment.DIRECTORY_DOWNLOADS, name);
                    req.setNotificationVisibility(DownloadManager.Request.VISIBILITY_VISIBLE_NOTIFY_COMPLETED);
                    ((DownloadManager) getSystemService(DOWNLOAD_SERVICE)).enqueue(req);
                    toast("Đang tải " + name + " vào thư mục Download");
                } catch (Exception e) {
                    toast("Không tải được: " + e.getMessage());
                }
            }
        });
        root.addView(web, new FrameLayout.LayoutParams(-1, -1));
        web.loadUrl(url + "/");
    }

    void showError(final String url, String why) {
        if (web != null) {
            root.removeView(web);
            web.destroy();
            web = null;
        }
        LinearLayout col = new LinearLayout(this);
        col.setOrientation(LinearLayout.VERTICAL);
        col.setPadding(dp(20), dp(60), dp(20), dp(20));
        col.addView(text("Không kết nối được máy tính", 20, TEXT, true));
        TextView t = text(url + "\n\n" + why + "\n\nKiểm tra: máy tính đang mở Crossplay Host, đã bật \"Điều khiển từ xa\", đã mở tường lửa, và điện thoại dùng chung Wi-Fi.", 14, MUTE, false);
        t.setLayoutParams(top(10));
        col.addView(t);
        Button retry = button("Thử lại", GREEN);
        retry.setLayoutParams(top(16));
        retry.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { openPanel(url); }
        });
        col.addView(retry);
        Button other = button("Chọn máy khác", GREY);
        other.setLayoutParams(top(10));
        other.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) {
                if (!url.equals(HostService.BASE)) prefs().edit().remove("last").apply();
                showHome();
            }
        });
        col.addView(other);
        errorView = col;
        root.addView(col, new FrameLayout.LayoutParams(-1, -1));
    }

    void addToMinecraft(String name, String host, String port) {
        String clean = (name == null ? "" : name).replace("|", " ").replace(":", " ").trim();
        if (clean.isEmpty()) clean = "Crossplay";
        if (!host.matches("[A-Za-z0-9.\\-]{1,253}") || !port.matches("\\d{1,5}")) {
            toast("Địa chỉ không hợp lệ");
            return;
        }
        Uri uri = Uri.parse("minecraft://?addExternalServer=" + Uri.encode(clean, " ") + "|" + host + ":" + port);
        try {
            startActivity(new Intent(Intent.ACTION_VIEW, uri).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK));
            toast("Đã gửi sang Minecraft: Chơi → Máy chủ → kéo xuống cuối để thấy \"" + clean + "\"");
        } catch (ActivityNotFoundException e) {
            toast("Chưa cài Minecraft. Địa chỉ: " + host + " cổng " + port);
        }
    }

    // ------------------------------------------------------------- tìm máy tính

    void scan() {
        if (scanning) return;
        scanning = true;
        found.clear();
        scanBtn.setEnabled(false);
        scanBtn.setText("Đang tìm…");
        status.setText("Đang tìm Crossplay Host trong mạng Wi-Fi…");
        render();
        new Thread(new Runnable() {
            public void run() {
                String err = null;
                WifiManager wifi = (WifiManager) getApplicationContext().getSystemService(Context.WIFI_SERVICE);
                WifiManager.MulticastLock lock = null;
                try {
                    if (wifi != null) {
                        lock = wifi.createMulticastLock("crossplay");
                        lock.setReferenceCounted(false);
                        lock.acquire();
                    }
                    discover();
                } catch (Exception e) {
                    err = e.toString();
                } finally {
                    if (lock != null) try { lock.release(); } catch (Exception ignored) { }
                }
                final String fErr = err;
                runOnUiThread(new Runnable() {
                    public void run() {
                        scanning = false;
                        scanBtn.setEnabled(true);
                        scanBtn.setText("🔍  Tìm lại");
                        if (fErr != null) status.setText("Lỗi khi tìm: " + fErr);
                        else if (found.isEmpty()) status.setText("Không thấy máy tính nào. Kiểm tra máy tính đã bật \"Điều khiển từ xa\" và mở tường lửa chưa, hoặc nhập địa chỉ thủ công.");
                        else status.setText("Chạm vào máy tính để mở bảng điều khiển.");
                        render();
                    }
                });
            }
        }).start();
    }

    static class Net {
        InetAddress self, broadcast;
        int prefix;
    }

    List<Net> localNets() {
        List<Net> out = new ArrayList<Net>();
        try {
            Enumeration<NetworkInterface> it = NetworkInterface.getNetworkInterfaces();
            while (it != null && it.hasMoreElements()) {
                NetworkInterface ni = it.nextElement();
                if (!ni.isUp() || ni.isLoopback()) continue;
                String n = ni.getName().toLowerCase();
                if (n.startsWith("rmnet") || n.startsWith("ccmni") || n.startsWith("dummy") || n.startsWith("tun")) continue;
                for (InterfaceAddress ia : ni.getInterfaceAddresses()) {
                    if (!(ia.getAddress() instanceof Inet4Address)) continue;
                    Net net = new Net();
                    net.self = ia.getAddress();
                    net.broadcast = ia.getBroadcast();
                    net.prefix = ia.getNetworkPrefixLength();
                    out.add(net);
                }
            }
        } catch (Exception ignored) {
        }
        return out;
    }

    void discover() throws Exception {
        DatagramSocket sock = new DatagramSocket();
        sock.setBroadcast(true);
        sock.setSoTimeout(250);
        try {
            List<Net> nets = localNets();
            List<InetAddress> targets = new ArrayList<InetAddress>();
            targets.add(InetAddress.getByName("255.255.255.255"));
            for (Net n : nets) if (n.broadcast != null && !targets.contains(n.broadcast)) targets.add(n.broadcast);
            byte[] msg = "CROSSPLAY_DISCOVER".getBytes("UTF-8");
            byte[] buf = new byte[1024];
            long end = System.currentTimeMillis() + 3000;
            int round = 0;
            while (System.currentTimeMillis() < end) {
                if (round < 3) {
                    for (InetAddress a : targets) send(sock, msg, a);
                    if (round == 1) { // router chặn broadcast: gửi thẳng từng máy trong mạng /24
                        for (Net n : nets) {
                            if (n.prefix < 22) continue;
                            byte[] b = n.self.getAddress();
                            for (int h = 1; h < 255; h++) {
                                if ((b[3] & 0xff) == h) continue;
                                send(sock, msg, InetAddress.getByAddress(new byte[]{b[0], b[1], b[2], (byte) h}));
                            }
                        }
                    }
                    round++;
                }
                long until = Math.min(end, System.currentTimeMillis() + 700);
                while (System.currentTimeMillis() < until) {
                    DatagramPacket p = new DatagramPacket(buf, buf.length);
                    try {
                        sock.receive(p);
                    } catch (SocketTimeoutException e) {
                        continue;
                    }
                    try {
                        JSONObject o = new JSONObject(new String(p.getData(), 0, p.getLength(), "UTF-8"));
                        if (!"crossplay-host".equals(o.optString("app"))) continue;
                        Pc pc = new Pc();
                        pc.ip = p.getAddress().getHostAddress();
                        pc.port = o.optInt("port", CONTROL_PORT);
                        pc.name = o.optString("name");
                        pc.host = o.optString("host");
                        pc.phase = o.optString("phase");
                        found.put(pc.ip, pc);
                        runOnUiThread(new Runnable() {
                            public void run() { render(); }
                        });
                    } catch (Exception ignored) {
                    }
                }
            }
        } finally {
            sock.close();
        }
    }

    void send(DatagramSocket s, byte[] d, InetAddress a) {
        try {
            s.send(new DatagramPacket(d, d.length, a, DISCOVER_PORT));
        } catch (Exception ignored) {
        }
    }

    void render() {
        results.removeAllViews();
        List<Pc> list;
        synchronized (found) {
            list = new ArrayList<Pc>(found.values());
        }
        String last = prefs().getString("last", "");
        for (final Pc pc : list) {
            LinearLayout c = new LinearLayout(this);
            c.setOrientation(LinearLayout.VERTICAL);
            c.setBackground(box(0xff0f1115, "running".equals(pc.phase) ? GREEN : LINE, 10));
            c.setPadding(dp(12), dp(10), dp(12), dp(12));
            c.setLayoutParams(top(10));
            c.addView(text("🖥  " + (pc.host.isEmpty() ? pc.ip : pc.host), 16, TEXT, true));
            c.addView(text(pc.ip + ":" + pc.port + (pc.name.isEmpty() ? "" : "  •  " + pc.name), 13, MUTE, false));
            String st;
            int col;
            if ("running".equals(pc.phase)) { st = "● Server đang chạy"; col = GREEN; }
            else if ("preparing".equals(pc.phase) || "starting".equals(pc.phase)) { st = "● Server đang khởi động"; col = AMBER; }
            else if ("error".equals(pc.phase)) { st = "● Server báo lỗi"; col = 0xffe05252; }
            else { st = "● Server đang tắt – mở bảng điều khiển để bật"; col = MUTE; }
            TextView s = text(st, 13, col, true);
            s.setLayoutParams(top(4));
            c.addView(s);
            c.setOnClickListener(new View.OnClickListener() {
                public void onClick(View v) { openPanel("http://" + pc.ip + ":" + pc.port); }
            });
            results.addView(c);
        }
        if (list.isEmpty() && !last.isEmpty() && !scanning) {
            Button b = button("Mở lại máy lần trước (" + last.replace("http://", "") + ")", GREY);
            b.setLayoutParams(top(10));
            final String l = last;
            b.setOnClickListener(new View.OnClickListener() {
                public void onClick(View v) { openPanel(l); }
            });
            results.addView(b);
        }
    }
}
