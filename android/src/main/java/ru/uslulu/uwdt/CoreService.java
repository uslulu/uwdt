package ru.uslulu.uwdt;

import android.app.Service;
import android.content.Intent;
import android.os.IBinder;

// Keep UWDT's Go runtime out of the WireGuard process. Only this service loads JNI.
public final class CoreService extends Service {
    static { System.loadLibrary("uwdt"); }
    private static native byte[] runCore(byte[] link, String id);
    private static native byte[] pollConfig();
    private static native void stopCore();

    private volatile boolean closed;
    private volatile boolean running;
    private final ICore.Stub binder = new ICore.Stub() {
        @Override public byte[] run(byte[] profile, String device) {
            running = true;
            try {
                return closed ? null : runCore(profile, device);
            } finally {
                running = false;
            }
        }
        @Override public byte[] poll() { return pollConfig(); }
        @Override public void stop() { stopCore(); }
    };

    @Override public IBinder onBind(Intent intent) { return binder; }

    @Override public void onDestroy() {
        closed = true;
        // The VPN process may have died before issuing stop().
        if (running) new Thread(() -> {
            while (running) {
                stopCore();
                android.os.SystemClock.sleep(100);
            }
        }, "uwdt-cleanup").start();
        super.onDestroy();
    }
}
