package ru.uslulu.uwdt;

import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.util.*;
import javax.net.ssl.HttpsURLConnection;

final class Links {
    static boolean server(String value) {
        if (value.startsWith("wdtt://")) {
            String[] fields = value.split("#", 2)[0].substring(7).split(":", 6);
            return fields.length >= 5 && !fields[0].isEmpty() && !fields[4].isEmpty();
        }
        return value.startsWith("qwdtt://config?") && value.contains("peer=") && value.contains("pass=");
    }

    static boolean subscription(String value) {
        try {
            return value.startsWith("https://") && new URI(value).getHost() != null;
        } catch (URISyntaxException e) { return false; }
    }

    static void download(String url, OutputStream out, int limit) throws IOException {
        HttpsURLConnection http = (HttpsURLConnection) new URL(url).openConnection();
        http.setConnectTimeout(10000);
        http.setReadTimeout(20000);
        http.setUseCaches(false);
        http.setRequestProperty("User-Agent", "UWDT/" + BuildConfig.VERSION_NAME);
        try {
            if (http.getResponseCode() != 200) throw new IOException();
            try (InputStream in = http.getInputStream()) {
                byte[] buffer = new byte[32768];
                for (int n; (n = in.read(buffer)) != -1;) {
                    if ((limit -= n) < 0) throw new IOException();
                    out.write(buffer, 0, n);
                }
            }
        } finally { http.disconnect(); }
    }

    static String fetch(String url, int limit) throws IOException {
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        download(url, out, limit);
        return new String(out.toByteArray(), StandardCharsets.UTF_8).trim();
    }

    static List<String> parse(String text) {
        if (!text.contains("://")) {
            String encoded = text.replaceAll("\\s", "").replace('-', '+').replace('_', '/');
            try { text = new String(Base64.getDecoder().decode(encoded), StandardCharsets.UTF_8); }
            catch (IllegalArgumentException ignored) { return Collections.emptyList(); }
        }
        List<String> result = new ArrayList<>();
        for (String line : text.split("\n")) {
            if (server(line.trim())) result.add(line.trim());
        }
        return result;
    }
}
