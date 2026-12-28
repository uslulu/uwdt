package ru.uslulu.uwdt;

import android.app.*;
import android.content.Intent;
import android.content.ComponentName;
import android.content.ServiceConnection;
import android.os.RemoteException;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import android.os.IBinder;
import android.os.SystemClock;
import com.wireguard.android.backend.GoBackend;
import com.wireguard.android.backend.Tunnel;
import com.wireguard.config.Config;
import java.io.ByteArrayInputStream;
import java.nio.charset.StandardCharsets;
import java.util.UUID;
import java.util.concurrent.FutureTask;

public final class SessionService extends Service implements Tunnel {
    static volatile boolean active;
    static volatile String status = "Отключено";
    private volatile boolean cancelled;
    private static final String CHANNEL = "vpn";
    private static final int FLAGS = PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT;

    @Override public String getName() { return "UWDT"; }
    @Override public IBinder onBind(Intent intent) { return null; }
    @Override public void onStateChange(State state) {
        if (state == State.DOWN) cancelled = true;
    }
    private Notification notification(String title) {
        PendingIntent open = PendingIntent.getActivity(this, 0, new Intent(this, MainActivity.class), FLAGS);
        PendingIntent stop = PendingIntent.getService(this, 1, new Intent(this, SessionService.class).setAction("stop"), FLAGS);
        return new Notification.Builder(this, CHANNEL).setSmallIcon(R.drawable.icon)
            .setContentTitle("UWDT").setContentText(title).setOngoing(true).setContentIntent(open)
            .addAction(new Notification.Action.Builder(null, "Отключить", stop).build()).build();
    }
    @Override public int onStartCommand(Intent intent, int flags, int startId) {
        if (intent == null || "stop".equals(intent.getAction())) {
            cancelled = true;
            if (!active) stopSelf();
            return START_NOT_STICKY;
        }
        if (active) return START_NOT_STICKY;
        String link = intent.getStringExtra("link");
        if (link == null) { stopSelf(); return START_NOT_STICKY; }
        getSystemService(NotificationManager.class).createNotificationChannel(
            new NotificationChannel(CHANNEL, "VPN", NotificationManager.IMPORTANCE_LOW));
        status = "Подключение…";
        active = true;
        cancelled = false;
        Diagnostics.mark(this, "03");
        startForeground(1, notification(status));
        new Thread(() -> runTunnel(link), "uwdt-session").start();
        return START_NOT_STICKY;
    }
    private void runTunnel(String link) {
        GoBackend backend = null;
        String result = "Отключено";
        String id = getSharedPreferences("device", MODE_PRIVATE).getString("id", null);
        if (id == null) {
            id = UUID.randomUUID().toString();
            getSharedPreferences("device", MODE_PRIVATE).edit().putString("id", id).apply();
        }
        final String device = id;
        class Connection implements ServiceConnection {
            final CountDownLatch ready = new CountDownLatch(1);
            volatile ICore remote;
            volatile boolean lost;
            public void onServiceConnected(ComponentName name, IBinder binder) {
                remote = ICore.Stub.asInterface(binder);
                ready.countDown();
            }
            public void onServiceDisconnected(ComponentName name) {
                lost = true;
                ready.countDown();
            }
        }
        Connection connection = new Connection();
        boolean bound = false;
        FutureTask<byte[]> task = null;
        ICore core = null;
        Diagnostics.mark(this, "B3-04");
        try {
            bound = bindService(new Intent(this, CoreService.class), connection, BIND_AUTO_CREATE);
            if (!bound || !connection.ready.await(15, TimeUnit.SECONDS) || connection.remote == null)
                throw new IllegalStateException();
            if (cancelled) return;
            final ICore remote = connection.remote;
            core = remote;
            task = new FutureTask<>(() -> remote.run(link.getBytes(StandardCharsets.UTF_8), device));
            new Thread(task, "uwdt-core").start();
            long deadline = SystemClock.elapsedRealtime() + 180000;
            while (!cancelled && !task.isDone()) {
                if (backend == null) {
                    if (SystemClock.elapsedRealtime() > deadline) {
                        result = "Сервер не ответил за три минуты";
                        break;
                    }
                    byte[] data = remote.poll();
                    if (data != null) {
                        Diagnostics.mark(this, "B3-05");
                        String text = new String(data, StandardCharsets.UTF_8);
                        StringBuilder cfg = new StringBuilder();
                        boolean local = false;
                        for (String line : text.split("\\r?\\n")) {
                            String key = line.split("=", 2)[0].trim();
                            if (key.equalsIgnoreCase("ExcludedApplications") || key.equalsIgnoreCase("IncludedApplications")) continue;
                            if (key.equalsIgnoreCase("Endpoint")) {
                                if (!line.trim().matches("(?i)Endpoint\\s*=\\s*127\\.0\\.0\\.1:[0-9]+"))
                                    throw new IllegalArgumentException();
                                local = true;
                            }
                            cfg.append(line).append('\n');
                            if (line.trim().equalsIgnoreCase("[Interface]"))
                                cfg.append("ExcludedApplications = ").append(getPackageName()).append('\n');
                        }
                        if (!local) throw new IllegalArgumentException();
                        Diagnostics.mark(this, "B3-06");
                        Config config = Config.parse(new ByteArrayInputStream(cfg.toString().getBytes(StandardCharsets.UTF_8)));
                        if (cancelled) break;
                        Diagnostics.mark(this, "B3-07");
                        backend = new GoBackend(getApplicationContext());
                        Diagnostics.mark(this, "B3-08");
                        if (backend.setState(this, State.UP, config) != State.UP) throw new IllegalStateException();
                        Diagnostics.mark(this, "B3-09");
                        status = "VPN включён";
                        getSystemService(NotificationManager.class).notify(1, notification(status));
                    }
                }
                Thread.sleep(300);
            }
            if (!cancelled && task.isDone()) {
                result = switch (new String(task.get(), StandardCharsets.UTF_8)) {
                    case "invalid" -> "Проверьте ссылку сервера";
                    case "auth" -> "Не удалось получить доступ к звонку или серверу";
                    default -> "Соединение прервано";
                };
            }
        } catch (Exception | LinkageError e) {
            result = "Не удалось запустить WireGuard · " + e.getClass().getSimpleName();
        } finally {
            if (backend != null) {
                try { backend.setState(this, State.DOWN, null); } catch (Exception ignored) {}
            }
            if (task != null && !connection.lost) do {
                try { core.stop(); } catch (RemoteException e) { break; }
                if (!task.isDone()) SystemClock.sleep(100);
            } while (!task.isDone());
            if (bound) unbindService(connection);
            if (connection.lost || (core != null && !core.asBinder().isBinderAlive())) {
                result = "Ядро остановлено · B3-CORE";
                Diagnostics.mark(this, "B3-CORE");
            } else {
                Diagnostics.mark(this, "");
            }
            status = result;
            stopForeground(STOP_FOREGROUND_REMOVE);
            stopSelf();
            active = false;
        }
    }
    @Override public void onDestroy() {
        cancelled = true;
        super.onDestroy();
    }
}
