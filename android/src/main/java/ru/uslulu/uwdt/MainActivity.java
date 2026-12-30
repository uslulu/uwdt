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
    private static boolean installed;

    private LinearLayout column;
    private TextView status;
    private EditText link;
    private Button toggle, forget;
    private ProfileStore store;
    private TextView saved;
    private String previous = "", selected;
    private boolean loading;
    private final Runnable persist = this::saveProfile;
    private final Handler handler = new Handler(Looper.getMainLooper());
    private final Runnable render = new Runnable() {
        @Override public void run() {
            status.setText(SessionService.status);
            link.setEnabled(!SessionService.active && !loading);
            forget.setEnabled(link.isEnabled());
            toggle.setEnabled(!loading);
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
        label("ANDROID    /    " + BuildConfig.VERSION_NAME, 12, 0xff915139, 5);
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
        label("Ссылка сервера или подписки", 15, 0xff625a52, 32);
        link = new EditText(this);
        link.setSingleLine(true);
        link.setSaveEnabled(false);
        link.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS);
        link.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
        link.setHint("wdtt://, qwdtt:// или https://");
        link.setTextSize(16);
        link.setBackground(box(0xffeeeae2));
        link.setPadding(dp(16),dp(16),dp(16),dp(16));
        column.addView(link);
        store = new ProfileStore(this);
        saved = label("", 13, 0xff625a52, 8);
        try {
            previous = store.read();
            link.setText(previous);
            saved.setText(previous.isEmpty() ? "Ссылка сохранится на устройстве" : "Ссылка сохранена");
        } catch (Exception e) {
            saved.setText("Не удалось прочитать ссылку. Вставьте её заново");
        }
        link.addTextChangedListener(new android.text.TextWatcher() {
            public void beforeTextChanged(CharSequence s, int start, int count, int after) {}
            public void onTextChanged(CharSequence s, int start, int before, int count) {}
            public void afterTextChanged(android.text.Editable s) {
                handler.removeCallbacks(persist);
                handler.postDelayed(persist, 400);
            }
        });
        forget = new Button(this);
        forget.setAllCaps(false);
        forget.setText("Удалить ссылку");
        forget.setOnClickListener(v -> {
            link.setText("");
            store.clear();
            previous = "";
            saved.setText("Ссылка удалена");
        });
        column.addView(forget);
        toggle = new Button(this);
        toggle.setAllCaps(false);
        toggle.setTextColor(0xffffffff);
        toggle.setTextSize(17);
        toggle.setBackground(box(0xffa64627));
        LinearLayout.LayoutParams params = new LinearLayout.LayoutParams(-1, dp(56));
        params.topMargin = dp(20);
        column.addView(toggle, params);
        label("Если в профиле нет ссылки на звонок, UWDT создаст её в VK WorkSpace. После трёх ошибок подряд ссылка заменится автоматически.", 15, 0xff625a52, 24);
        Button update = new Button(this);
        update.setAllCaps(false);
        column.addView(update);
        new Updates(this, update);
        toggle.setOnClickListener(v -> {
            if (SessionService.active) {
                startService(new Intent(this, SessionService.class).setAction("stop"));
                return;
            }
            String raw = link.getText().toString().trim();
            saveProfile();
            if (Links.server(raw)) prepare(raw);
            else if (Links.subscription(raw)) loadSubscription(raw);
            else link.setError("Вставьте ссылку UWDT или HTTPS-подписку");
        });
    }

    private void saveProfile() {
        handler.removeCallbacks(persist);
        String raw = link.getText().toString().trim();
        if (raw.equals(previous)) return;
        if (!Links.server(raw) && !Links.subscription(raw)) {
            saved.setText(previous.isEmpty() ? "Ссылка не сохранена" : "Сохранена предыдущая ссылка");
            return;
        }
        try {
            store.save(raw);
            previous = raw;
            saved.setText("Ссылка сохранена");
        } catch (Exception e) {
            saved.setText("Не удалось сохранить ссылку");
        }
    }

    private void loadSubscription(String url) {
        loading = true;
        toggle.setEnabled(false);
        link.setEnabled(false);
        forget.setEnabled(false);
        saved.setText("Загрузка подписки…");
        new Thread(() -> {
            try {
                java.util.List<String> servers = Links.parse(Links.fetch(url, 4 << 20));
                runOnUiThread(() -> {
                    loading = false;
                    if (isDestroyed() || isFinishing()) return;
                    saved.setText(previous.equals(url) ? "Ссылка сохранена" : "Ссылка не сохранена");
                    if (servers.isEmpty()) {
                        link.setError("В подписке нет серверов UWDT");
                    } else if (!hasWindowFocus()) {
                        saved.setText("Для подключения нажмите «Подключить»");
                    } else if (servers.size() == 1) {
                        prepare(servers.get(0));
                    } else {
                        String[] names = new String[servers.size()];
                        for (int i = 0; i < names.length; i++) {
                            String name = android.net.Uri.parse(servers.get(i)).getFragment();
                            names[i] = name == null || name.isEmpty() ? "Сервер " + (i + 1) : name;
                        }
                        new android.app.AlertDialog.Builder(this).setTitle("Выберите сервер")
                            .setItems(names, (dialog, i) -> prepare(servers.get(i))).show();
                    }
                });
            } catch (Exception e) {
                runOnUiThread(() -> {
                    loading = false;
                    saved.setText("Не удалось загрузить подписку. Попробуйте ещё раз");
                });
            }
        }).start();
    }

    private void prepare(String server) {
        selected = server;
        Diagnostics.mark(this, "01");
        Intent request = VpnService.prepare(this);
        if (request == null) connect();
        else startActivityForResult(request, 1);
    }
    private void connect() {
        Diagnostics.mark(this, "02");
        startForegroundService(new Intent(this, SessionService.class).putExtra("link", selected));
        if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission("android.permission.POST_NOTIFICATIONS") != 0)
            requestPermissions(new String[]{"android.permission.POST_NOTIFICATIONS"}, 2);
    }
    @Override protected void onActivityResult(int request, int result, Intent data) {
        super.onActivityResult(request, result, data);
        if (request == 1 && result == RESULT_OK && selected != null) connect();
    }
    @Override protected void onResume() { super.onResume(); render.run(); }
    @Override protected void onPause() { saveProfile(); handler.removeCallbacks(render); super.onPause(); }
}
