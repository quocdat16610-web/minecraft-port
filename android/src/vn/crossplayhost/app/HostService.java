package vn.crossplayhost.app;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.net.ConnectivityManager;
import android.net.LinkProperties;
import android.net.Network;
import android.net.wifi.WifiManager;
import android.os.IBinder;
import android.os.PowerManager;

import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.InetAddress;
import java.net.URL;
import java.util.Map;

/**
 * Chạy lõi Crossplay Host (Go) trên chính điện thoại, trong Foreground Service để không bị hệ điều hành giết.
 * Lõi tự tải Java 25 + Paper + Geyser và mở bảng điều khiển ở http://127.0.0.1:25599.
 */
public class HostService extends Service {
    static final String ACTION_START = "vn.crossplayhost.START";
    static final String ACTION_STOP = "vn.crossplayhost.STOP";
    static final String CHANNEL = "host";
    static final String BASE = "http://127.0.0.1:25599";

    static volatile boolean running;
    static volatile String lastError = "";

    Process proc;
    PowerManager.WakeLock wake;
    WifiManager.WifiLock wifiLock;
    WifiManager.MulticastLock mcLock;
    volatile boolean stopping;

    @Override
    public IBinder onBind(Intent i) {
        return null;
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        String a = intent == null ? ACTION_START : intent.getAction();
        if (ACTION_STOP.equals(a)) {
            stopGracefully();
        } else if (proc == null) {
            startCore();
        }
        return START_NOT_STICKY;
    }

    Notification notification(String text) {
        NotificationManager nm = (NotificationManager) getSystemService(NOTIFICATION_SERVICE);
        if (nm.getNotificationChannel(CHANNEL) == null) {
            NotificationChannel ch = new NotificationChannel(CHANNEL, "Server Minecraft", NotificationManager.IMPORTANCE_LOW);
            ch.setDescription("Thông báo khi server đang chạy trên điện thoại");
            nm.createNotificationChannel(ch);
        }
        PendingIntent open = PendingIntent.getActivity(this, 0, new Intent(this, MainActivity.class)
                .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP), PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
        PendingIntent stop = PendingIntent.getService(this, 1, new Intent(this, HostService.class).setAction(ACTION_STOP),
                PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
        return new Notification.Builder(this, CHANNEL)
                .setSmallIcon(getApplicationInfo().icon)
                .setContentTitle("Crossplay Host")
                .setContentText(text)
                .setContentIntent(open)
                .setOngoing(true)
                .addAction(new Notification.Action.Builder(null, "Tắt server", stop).build())
                .build();
    }

    void updateNotification(String text) {
        ((NotificationManager) getSystemService(NOTIFICATION_SERVICE)).notify(1, notification(text));
    }

    /** Chép lõi Go từ assets ra thư mục app (targetSdk 28 cho phép chạy file trong thư mục này). */
    static File installCore(Context c) throws Exception {
        File dir = new File(c.getFilesDir(), "bin");
        dir.mkdirs();
        File core = new File(dir, "crossplay-core");
        long ver = c.getPackageManager().getPackageInfo(c.getPackageName(), 0).lastUpdateTime;
        File stamp = new File(dir, "core.version");
        String want = String.valueOf(ver);
        if (!core.exists() || !stamp.exists() || !want.equals(read(stamp))) {
            InputStream in = c.getAssets().open("core/crossplay-core-arm64");
            File tmp = new File(dir, "crossplay-core.tmp");
            OutputStream out = new FileOutputStream(tmp);
            byte[] buf = new byte[1 << 16];
            int n;
            while ((n = in.read(buf)) > 0) out.write(buf, 0, n);
            out.close();
            in.close();
            tmp.setExecutable(true, false);
            if (!tmp.renameTo(core)) throw new Exception("không ghi được lõi");
            FileOutputStream s = new FileOutputStream(stamp);
            s.write(want.getBytes("UTF-8"));
            s.close();
        }
        return core;
    }

    static String read(File f) {
        try {
            java.io.FileInputStream in = new java.io.FileInputStream(f);
            byte[] b = new byte[(int) f.length()];
            int n = in.read(b);
            in.close();
            return new String(b, 0, Math.max(n, 0), "UTF-8");
        } catch (Exception e) {
            return "";
        }
    }

    String dnsServers() {
        StringBuilder sb = new StringBuilder();
        try {
            ConnectivityManager cm = (ConnectivityManager) getSystemService(CONNECTIVITY_SERVICE);
            Network n = cm.getActiveNetwork();
            LinkProperties lp = n == null ? null : cm.getLinkProperties(n);
            if (lp != null) {
                for (InetAddress a : lp.getDnsServers()) {
                    if (sb.length() > 0) sb.append(',');
                    sb.append(a.getHostAddress());
                }
            }
        } catch (Exception ignored) {
        }
        return sb.toString();
    }

    void startCore() {
        startForeground(1, notification("Đang khởi động…"));
        running = true;
        stopping = false;
        lastError = "";
        PowerManager pm = (PowerManager) getSystemService(POWER_SERVICE);
        wake = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "crossplay:server");
        wake.acquire();
        WifiManager wm = (WifiManager) getApplicationContext().getSystemService(WIFI_SERVICE);
        wifiLock = wm.createWifiLock(WifiManager.WIFI_MODE_FULL_HIGH_PERF, "crossplay:server");
        wifiLock.acquire();
        mcLock = wm.createMulticastLock("crossplay:lan");
        mcLock.setReferenceCounted(false);
        mcLock.acquire();
        try {
            File core = installCore(this);
            File data = new File(getFilesDir(), "crossplay");
            data.mkdirs();
            ProcessBuilder pb = new ProcessBuilder(core.getAbsolutePath());
            Map<String, String> env = pb.environment();
            env.put("CROSSPLAY_DATA", data.getAbsolutePath());
            env.put("CROSSPLAY_NO_WINDOW", "1");
            env.put("CROSSPLAY_DNS", dnsServers());
            env.put("HOME", data.getAbsolutePath());
            env.put("TMPDIR", getCacheDir().getAbsolutePath());
            pb.directory(data);
            pb.redirectErrorStream(true);
            pb.redirectOutput(new File(data, "core.log"));
            proc = pb.start();
        } catch (Exception e) {
            lastError = "Không chạy được lõi Crossplay: " + e.getMessage();
            cleanup();
            return;
        }
        updateNotification("Server Minecraft đang chạy trên điện thoại – chạm để mở");
        final Process p = proc;
        new Thread(new Runnable() {
            public void run() {
                try {
                    p.waitFor();
                } catch (InterruptedException ignored) {
                }
                if (!stopping) lastError = "Lõi Crossplay đã dừng bất ngờ (xem files/crossplay/core.log).";
                cleanup();
            }
        }).start();
    }

    /** Gửi lệnh tắt server (lưu world), chờ server tắt hẳn rồi mới dừng lõi. */
    void stopGracefully() {
        if (stopping) return;
        stopping = true;
        updateNotification("Đang lưu world và tắt server…");
        new Thread(new Runnable() {
            public void run() {
                try {
                    http("POST", "/api/stop");
                    long end = System.currentTimeMillis() + 120000;
                    while (System.currentTimeMillis() < end) {
                        String st = http("GET", "/api/status?srv=999999999&net=999999999");
                        if (st.contains("\"phase\":\"idle\"") || st.contains("\"phase\":\"error\"")) break;
                        Thread.sleep(1500);
                    }
                } catch (Exception ignored) {
                }
                if (proc != null) proc.destroy();
                cleanup();
            }
        }).start();
    }

    static String http(String method, String path) throws Exception {
        HttpURLConnection c = (HttpURLConnection) new URL(BASE + path).openConnection();
        c.setRequestMethod(method);
        c.setConnectTimeout(3000);
        c.setReadTimeout(10000);
        if ("POST".equals(method)) {
            c.setDoOutput(true);
            c.setRequestProperty("Content-Type", "application/json");
            OutputStream o = c.getOutputStream();
            o.write("{}".getBytes("UTF-8"));
            o.close();
        }
        InputStream in = c.getResponseCode() < 400 ? c.getInputStream() : c.getErrorStream();
        StringBuilder sb = new StringBuilder();
        byte[] b = new byte[8192];
        int n;
        while (in != null && (n = in.read(b)) > 0) sb.append(new String(b, 0, n, "UTF-8"));
        if (in != null) in.close();
        return sb.toString();
    }

    synchronized void cleanup() {
        running = false;
        proc = null;
        try { if (wake != null && wake.isHeld()) wake.release(); } catch (Exception ignored) { }
        try { if (wifiLock != null && wifiLock.isHeld()) wifiLock.release(); } catch (Exception ignored) { }
        try { if (mcLock != null && mcLock.isHeld()) mcLock.release(); } catch (Exception ignored) { }
        stopForeground(true);
        stopSelf();
    }

    @Override
    public void onDestroy() {
        if (proc != null) proc.destroy();
        running = false;
        super.onDestroy();
    }
}
