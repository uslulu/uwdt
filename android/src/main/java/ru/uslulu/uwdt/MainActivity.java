package ru.uslulu.uwdt;

import android.app.Activity;
import android.content.Intent;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.net.VpnService;
import android.os.*;
import android.text.InputType;
import android.view.*;
import android.widget.*;

public final class MainActivity extends Activity {
    static { System.loadLibrary("uwdt"); }
    private static boolean installed;
    static native byte[] runCore(byte[] link, String id);
    static native byte[] pollConfig();
    static native void stopCore();

    private LinearLayout column;
    private TextView status;
    private EditText link;
    private Button toggle;
    private final Handler handler = new Handler(Looper.getMainLooper());
    private final Runnable render = new Runnable() {
        @Override public void run() {
            status.setText(SessionService.status);
            link.setEnabled(!SessionService.active);
            toggle.setText(SessionService.active ? "Отключить" : "Подключить");
            handler.postDelayed(this, 400);
        }
    };
    private int dp(int n) { return Math.round(n * getResources().getDisplayMetrics().density); }
    private TextView label(String text, int size, int color, int margin) {
        TextView v = new TextView(this);
        v.setText(text);
        v.setTextSize(size);
        v.setTextColor(color);
        v.setPadding(0, dp(margin), 0, 0);
        column.addView(v);
        return v;
    }
    private GradientDrawable box(int color) {
        GradientDrawable bg = new GradientDrawable();
        bg.setColor(color);
        bg.setCornerRadius(dp(16));
        return bg;
    }
    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        if (!installed) {
            Diagnostics.install(getApplicationContext());
            installed = true;
        }
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        ScrollView root = new ScrollView(this);
        root.setBackgroundColor(0xfffaf8f3);
        root.setOnApplyWindowInsetsListener((v,i) -> {
            v.setPadding(0,i.getSystemWindowInsetTop(),0,i.getSystemWindowInsetBottom());
            return i;
        });
        column = new LinearLayout(this);
        column.setOrientation(LinearLayout.VERTICAL);
        column.setPadding(dp(24),dp(32),dp(24),dp(36));
        root.addView(column);
        setContentView(root);
        label("UWDT", 36, 0xff302a26, 0).setTypeface(Typeface.SERIF, Typeface.BOLD);
        label("ANDROID    /    1.11.0 BETA 2", 12, 0xff915139, 5);
        status = label("", 24, 0xff302a26, 48);
        String report = SessionService.active ? "" : Diagnostics.last(this);
        if (!report.isEmpty()) {
            label("Прошлый сеанс · " + report, 14, 0xff915139, 12);
            Button copy = new Button(this);
            copy.setText("Скопировать код диагностики");
            copy.setAllCaps(false);
            copy.setOnClickListener(v -> {
                getSystemService(android.content.ClipboardManager.class).setPrimaryClip(
                    android.content.ClipData.newPlainText("UWDT", report));
                copy.setText("Код скопирован");
            });
            column.addView(copy);
        }
        label("Ссылка сервера", 15, 0xff625a52, 32);
        link = new EditText(this);
        link.setSingleLine(true);
        link.setSaveEnabled(false);
        link.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS);
        link.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
        link.setHint("wdtt:// или qwdtt://");
        link.setTextSize(16);
        link.setBackground(box(0xffeeeae2));
        link.setPadding(dp(16),dp(16),dp(16),dp(16));
        column.addView(link);
        toggle = new Button(this);
        toggle.setAllCaps(false);
        toggle.setTextColor(0xffffffff);
        toggle.setTextSize(17);
        toggle.setBackground(box(0xffa64627));
        LinearLayout.LayoutParams params = new LinearLayout.LayoutParams(-1, dp(56));
        params.topMargin = dp(20);
        column.addView(toggle, params);
        label("Если в профиле нет ссылки на звонок, UWDT создаст её в VK WorkSpace. После трёх ошибок подряд ссылка заменится автоматически.", 15, 0xff625a52, 24);
        label("Ссылка сервера хранится только в памяти.", 13, 0xff625a52, 16);
        toggle.setOnClickListener(v -> {
            if (SessionService.active) {
                startService(new Intent(this, SessionService.class).setAction("stop"));
                return;
            }
            String raw = link.getText().toString().trim();
            if (!(raw.startsWith("wdtt://") || raw.startsWith("qwdtt://config?"))) {
                link.setError("Вставьте ссылку на сервер UWDT");
                return;
            }
            Diagnostics.mark(this, "01");
            Intent request = VpnService.prepare(this);
            if (request == null) connect();
            else startActivityForResult(request, 1);
        });
    }
    private void connect() {
        Diagnostics.mark(this, "02");
        startForegroundService(new Intent(this, SessionService.class).putExtra("link", link.getText().toString()));
        if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission("android.permission.POST_NOTIFICATIONS") != 0)
            requestPermissions(new String[]{"android.permission.POST_NOTIFICATIONS"}, 2);
    }
    @Override protected void onActivityResult(int request, int result, Intent data) {
        super.onActivityResult(request, result, data);
        if (request == 1 && result == RESULT_OK) connect();
    }
    @Override protected void onResume() { super.onResume(); render.run(); }
    @Override protected void onPause() { handler.removeCallbacks(render); super.onPause(); }
}
