package ru.uslulu.uwdt;

import android.app.ActivityManager;
import android.app.ApplicationExitInfo;
import android.content.Context;
import android.content.SharedPreferences;
import android.os.Build;
import java.util.List;

// Only the last milestone and exception type. Never persist URLs, messages or keys.
final class Diagnostics {
    private static volatile String current = "";
    private static SharedPreferences prefs(Context c) {
        return c.getSharedPreferences("diagnosis", Context.MODE_PRIVATE);
    }
    static void mark(Context c, String stage) {
        current = stage;
        prefs(c).edit().putString("stage", stage).putLong("time", System.currentTimeMillis()).commit();
    }
    static void install(Context c) {
        Thread.UncaughtExceptionHandler previous = Thread.getDefaultUncaughtExceptionHandler();
        if (previous == null) return;
        Thread.setDefaultUncaughtExceptionHandler((thread, error) -> {
            try {
                String type = error.getClass().getSimpleName();
                StackTraceElement[] frames = error.getStackTrace();
                String where = frames.length == 0 ? "" : " " + frames[0].getClassName()
                        + "." + frames[0].getMethodName() + ":" + frames[0].getLineNumber();
                mark(c, current + " " + type + where);
            } finally {
                previous.uncaughtException(thread, error);
            }
        });
    }
    static String last(Context c) {
        SharedPreferences p = prefs(c);
        String stage = p.getString("stage", "");
        String exit = "";
        if (Build.VERSION.SDK_INT >= 30) {
            try {
                List<ApplicationExitInfo> records = c.getSystemService(ActivityManager.class)
                        .getHistoricalProcessExitReasons(null, 0, 10);
                for (ApplicationExitInfo r : records) {
                    if (r.getTimestamp() < p.getLong("time", 0) - 2000) continue;
                    int reason = r.getReason();
                    if (reason == ApplicationExitInfo.REASON_CRASH ||
                        reason == ApplicationExitInfo.REASON_CRASH_NATIVE ||
                        reason == ApplicationExitInfo.REASON_ANR ||
                        reason == ApplicationExitInfo.REASON_SIGNALED ||
                        reason == ApplicationExitInfo.REASON_LOW_MEMORY) {
                        exit = " E" + reason + "-" + r.getStatus();
                        break;
                    }
                }
            } catch (RuntimeException ignored) {}
        }
        if (stage.isEmpty() && exit.isEmpty()) return "";
        return "UWDT " + (stage.isEmpty() ? "prev" : stage) + exit + " / Android " + Build.VERSION.SDK_INT;
    }
}
