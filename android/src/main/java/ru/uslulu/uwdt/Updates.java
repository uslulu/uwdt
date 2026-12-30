package ru.uslulu.uwdt;

import android.app.Activity;
import android.content.Intent;
import android.content.pm.*;
import android.net.Uri;
import android.provider.Settings;
import android.widget.Button;
import androidx.core.content.FileProvider;
import java.io.*;
import java.security.*;
import java.util.Arrays;
import java.util.regex.*;
import org.json.JSONObject;

final class Updates {
    private static final String MANIFEST = "https://raw.githubusercontent.com/uslulu/uwdt/main/.github/releases/android.json";
    private static final Pattern VERSION = Pattern.compile("(\\d+)\\.(\\d+)\\.(\\d+)(?:-beta(\\d+))?");
    private final Activity activity;
    private final Button button;
    private String url, checksum;
    private File ready;

    Updates(Activity activity, Button button) {
        this.activity = activity;
        this.button = button;
        button.setOnClickListener(v -> {
            if (ready != null) install();
            else if (url != null) download();
            else check();
        });
        check();
    }

    static boolean newer(String candidate, String installed) {
        Matcher a = VERSION.matcher(candidate), b = VERSION.matcher(installed);
        if (!a.matches() || !b.matches()) throw new IllegalArgumentException();
        for (int i = 1; i <= 4; i++) {
            int x = a.group(i) == null ? Integer.MAX_VALUE : Integer.parseInt(a.group(i));
            int y = b.group(i) == null ? Integer.MAX_VALUE : Integer.parseInt(b.group(i));
            if (x != y) return x > y;
        }
        return false;
    }

    private void show(String message) {
        button.setText(message);
        button.setEnabled(true);
    }

    private void check() {
        button.setEnabled(false);
        button.setText("Проверка обновлений…");
        new Thread(() -> {
            try {
                JSONObject info = new JSONObject(Links.fetch(MANIFEST, 16384));
                String file = info.getString("file"), tag = info.getString("tag"), hash = info.getString("sha256");
                if (!file.startsWith("UWDT-") || !file.endsWith("-android.apk") ||
                    !tag.matches("v[0-9.]+") || !hash.matches("[a-fA-F0-9]{64}")) throw new IOException();
                String version = file.substring(5, file.length() - "-android.apk".length());
                boolean available = newer(version, BuildConfig.VERSION_NAME);
                activity.runOnUiThread(() -> {
                    if (available) {
                        url = "https://github.com/uslulu/uwdt/releases/download/" + tag + "/" + file;
                        checksum = hash;
                        show("Скачать UWDT " + version);
                    } else show("Обновлений нет · Проверить снова");
                });
            } catch (Exception e) {
                activity.runOnUiThread(() -> show("Проверка не удалась · Повторить"));
            }
        }).start();
    }

    private void download() {
        button.setEnabled(false);
        button.setText("Загрузка обновления…");
        new Thread(() -> {
            File apk = null;
            try {
                File dir = new File(activity.getCacheDir(), "updates");
                dir.mkdirs();
                apk = File.createTempFile("uwdt", ".apk", dir);
                MessageDigest digest = MessageDigest.getInstance("SHA-256");
                try (OutputStream out = new DigestOutputStream(new FileOutputStream(apk), digest)) {
                    Links.download(url, out, 128 << 20);
                }
                StringBuilder hash = new StringBuilder();
                for (byte b : digest.digest()) hash.append(String.format("%02x", b & 255));
                if (!checksum.equalsIgnoreCase(hash.toString())) throw new IOException();
                PackageManager pm = activity.getPackageManager();
                PackageInfo next = pm.getPackageArchiveInfo(apk.getPath(), PackageManager.GET_SIGNATURES);
                PackageInfo current = pm.getPackageInfo(activity.getPackageName(), PackageManager.GET_SIGNATURES);
                if (next == null || !current.packageName.equals(next.packageName) ||
                    next.versionCode <= current.versionCode || current.signatures == null ||
                    !Arrays.equals(current.signatures, next.signatures)) throw new IOException();
                File verified = apk;
                activity.runOnUiThread(() -> {
                    ready = verified;
                    show("Установить обновление");
                    if (activity.hasWindowFocus()) install();
                });
            } catch (Exception e) {
                if (apk != null) apk.delete();
                activity.runOnUiThread(() -> show("Ошибка загрузки или проверки · Повторить"));
            }
        }).start();
    }

    private void install() {
        try {
            if (!activity.getPackageManager().canRequestPackageInstalls()) {
                show("После выдачи разрешения нажмите для установки");
                activity.startActivity(new Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                    Uri.parse("package:" + activity.getPackageName())));
                return;
            }
            Uri uri = FileProvider.getUriForFile(activity, activity.getPackageName() + ".updates", ready);
            activity.startActivity(new Intent(Intent.ACTION_VIEW)
                .setDataAndType(uri, "application/vnd.android.package-archive")
                .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION));
            show("Установить обновление");
        } catch (RuntimeException e) {
            show("Не удалось открыть установщик · Повторить");
        }
    }
}
