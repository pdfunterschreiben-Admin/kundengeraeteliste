package de.schlueter.kundengeraeteliste;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Intent;
import android.net.Uri;
import android.provider.Settings;
import android.widget.Toast;

import androidx.core.content.FileProvider;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.util.Locale;

/** Neue App-Versionen aus den GitHub-Releases holen (dieselben wie beim Windows-Programm). */
final class Aktualisierung {
    static final String REPO = "pdfunterschreiben-Admin/kundengeraeteliste";
    static final String DATEI = "Kundengeraeteliste.apk";

    private final Activity akt;
    private File wartendeApk; // geladen, aber Installation noch nicht erlaubt

    Aktualisierung(Activity akt) { this.akt = akt; }

    /** Prüft im Hintergrund; still = keine Meldung, wenn alles aktuell ist. */
    void pruefen(boolean still) {
        new Thread(() -> {
            try {
                HttpURLConnection c = (HttpURLConnection) new URL("https://api.github.com/repos/" + REPO + "/releases/latest").openConnection();
                c.setRequestProperty("Accept", "application/vnd.github+json");
                c.setConnectTimeout(15000);
                c.setReadTimeout(20000);
                if (c.getResponseCode() != 200) throw new Exception("GitHub antwortet mit " + c.getResponseCode());
                JSONObject j = new JSONObject(lesen(c.getInputStream()));
                String version = j.optString("tag_name").replaceFirst("^v", "");
                String url = null;
                long groesse = 0;
                JSONArray assets = j.optJSONArray("assets");
                for (int i = 0; assets != null && i < assets.length(); i++) {
                    JSONObject a = assets.getJSONObject(i);
                    if (DATEI.equals(a.optString("name"))) {
                        url = a.optString("browser_download_url");
                        groesse = a.optLong("size");
                    }
                }
                if (url == null || !neuer(version, BuildConfig.VERSION_NAME)) {
                    if (!still) meldung("Die App ist aktuell (Version " + BuildConfig.VERSION_NAME + ").");
                    return;
                }
                final String u = url;
                final String mb = String.format(Locale.GERMANY, "%.1f", groesse / 1048576.0);
                akt.runOnUiThread(() -> {
                    if (akt.isFinishing()) return;
                    new AlertDialog.Builder(akt)
                            .setTitle("Neue Version " + version)
                            .setMessage("Für die Kundengeräteliste gibt es eine neue Version (" + mb + " MB). Jetzt laden und installieren?")
                            .setPositiveButton("Installieren", (d, w) -> laden(u))
                            .setNegativeButton("Später", null)
                            .show();
                });
            } catch (Exception e) {
                if (!still) meldung("Update-Prüfung nicht möglich: " + e.getMessage());
            }
        }, "kgl-update").start();
    }

    private void laden(String url) {
        meldung("Update wird geladen …");
        new Thread(() -> {
            try {
                File ordner = new File(akt.getCacheDir(), "update");
                ordner.mkdirs();
                File apk = new File(ordner, DATEI);
                HttpURLConnection c = (HttpURLConnection) new URL(url).openConnection();
                c.setInstanceFollowRedirects(true);
                c.setConnectTimeout(20000);
                c.setReadTimeout(60000);
                if (c.getResponseCode() != 200) throw new Exception("Download: " + c.getResponseCode());
                try (InputStream in = c.getInputStream(); OutputStream out = new FileOutputStream(apk)) {
                    byte[] b = new byte[65536];
                    int n;
                    while ((n = in.read(b)) > 0) out.write(b, 0, n);
                }
                akt.runOnUiThread(() -> installieren(apk));
            } catch (Exception e) {
                meldung("Update konnte nicht geladen werden: " + e.getMessage());
            }
        }, "kgl-download").start();
    }

    private void installieren(File apk) {
        if (!akt.getPackageManager().canRequestPackageInstalls()) {
            wartendeApk = apk;
            new AlertDialog.Builder(akt)
                    .setTitle("Installation erlauben")
                    .setMessage("Damit sich die App selbst aktualisieren kann, bitte im nächsten Fenster „Dieser Quelle vertrauen“ bzw. „Zulassen“ einschalten und dann zurück in die App wechseln.")
                    .setPositiveButton("Weiter", (d, w) -> akt.startActivity(new Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                            Uri.parse("package:" + akt.getPackageName()))))
                    .setNegativeButton("Abbrechen", null)
                    .show();
            return;
        }
        wartendeApk = null;
        Uri uri = FileProvider.getUriForFile(akt, akt.getPackageName() + ".dateien", apk);
        Intent i = new Intent(Intent.ACTION_VIEW);
        i.setDataAndType(uri, "application/vnd.android.package-archive");
        i.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_ACTIVITY_NEW_TASK);
        akt.startActivity(i);
    }

    /** Nach dem Erlauben in den Einstellungen weitermachen. */
    void fortsetzen() {
        if (wartendeApk != null && akt.getPackageManager().canRequestPackageInstalls()) installieren(wartendeApk);
    }

    private void meldung(String t) {
        akt.runOnUiThread(() -> Toast.makeText(akt, t, Toast.LENGTH_LONG).show());
    }

    static boolean neuer(String a, String b) {
        int[] x = teile(a), y = teile(b);
        for (int i = 0; i < 3; i++) if (x[i] != y[i]) return x[i] > y[i];
        return false;
    }

    private static int[] teile(String v) {
        int[] r = new int[3];
        String[] p = v.replaceAll("[-+ ].*$", "").split("\\.");
        for (int i = 0; i < 3 && i < p.length; i++) {
            try { r[i] = Integer.parseInt(p[i].trim()); } catch (NumberFormatException ignored) { }
        }
        return r;
    }

    static String lesen(InputStream in) throws Exception {
        java.io.ByteArrayOutputStream b = new java.io.ByteArrayOutputStream();
        byte[] buf = new byte[16384];
        int n;
        while ((n = in.read(buf)) > 0) b.write(buf, 0, n);
        in.close();
        return b.toString("UTF-8");
    }
}
