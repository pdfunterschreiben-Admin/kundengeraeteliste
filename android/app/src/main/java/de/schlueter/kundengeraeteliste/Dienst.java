package de.schlueter.kundengeraeteliste;

import android.content.Context;
import android.net.ConnectivityManager;
import android.net.LinkProperties;
import android.net.Network;
import android.util.Log;

import java.io.BufferedReader;
import java.io.File;
import java.io.InputStreamReader;
import java.net.InetAddress;
import java.util.Map;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

/**
 * Startet das eigentliche Programm (dasselbe wie unter Windows, für Android gebaut: libkgl.so)
 * und merkt sich die Adresse der Oberfläche.
 */
final class Dienst {
    private static final String TAG = "KGL";
    private static Process prozess;
    private static String adresse;
    private static OcrDienst ocr;

    private Dienst() {}

    static synchronized boolean laeuft() {
        return prozess != null && prozess.isAlive() && adresse != null;
    }

    /** Startet das Programm (falls nötig) und liefert die Adresse der Oberfläche. Nicht im UI-Thread aufrufen. */
    static synchronized String starten(Context ctx) throws Exception {
        if (laeuft()) return adresse;
        if (prozess != null) prozess.destroy();
        prozess = null;
        adresse = null;

        Context app = ctx.getApplicationContext();
        if (ocr == null) {
            ocr = new OcrDienst(app);
            ocr.starten();
        }
        File programm = new File(app.getApplicationInfo().nativeLibraryDir, "libkgl.so");
        if (!programm.exists()) throw new IllegalStateException("Programmdatei fehlt: " + programm);
        File daten = new File(app.getFilesDir(), "daten");
        daten.mkdirs();
        File tmp = new File(app.getCacheDir(), "tmp");
        tmp.mkdirs();

        ProcessBuilder pb = new ProcessBuilder(programm.getAbsolutePath());
        pb.directory(daten);
        pb.redirectErrorStream(true);
        Map<String, String> env = pb.environment();
        env.put("KGL_DATEN", daten.getAbsolutePath());
        env.put("KGL_KEIN_FENSTER", "1");
        env.put("KGL_ELTERN", "1");
        env.put("KGL_HANDY", "1");
        env.put("TMPDIR", tmp.getAbsolutePath());
        env.put("HOME", app.getFilesDir().getAbsolutePath());
        env.put("KGL_OCR", ocr.adresse());
        env.put("KGL_DNS", dnsServer(app));

        final Process p = pb.start();
        final String[] gefunden = new String[1];
        final CountDownLatch bereit = new CountDownLatch(1);
        Thread leser = new Thread(() -> {
            try (BufferedReader r = new BufferedReader(new InputStreamReader(p.getInputStream(), "UTF-8"))) {
                String zeile;
                while ((zeile = r.readLine()) != null) {
                    if (gefunden[0] == null && zeile.startsWith("http://")) {
                        gefunden[0] = zeile.trim();
                        bereit.countDown();
                    } else {
                        Log.i(TAG, zeile);
                    }
                }
            } catch (Exception e) {
                Log.w(TAG, "Ausgabe", e);
            }
            bereit.countDown();
        }, "kgl-ausgabe");
        leser.setDaemon(true);
        leser.start();

        if (!bereit.await(30, TimeUnit.SECONDS) || gefunden[0] == null) {
            p.destroy();
            throw new IllegalStateException("Das Programm ist nicht gestartet.");
        }
        prozess = p;
        adresse = gefunden[0];
        return adresse;
    }

    /** DNS-Server des aktuellen Netzes (Android hat keine /etc/resolv.conf). */
    private static String dnsServer(Context ctx) {
        StringBuilder sb = new StringBuilder();
        try {
            ConnectivityManager cm = (ConnectivityManager) ctx.getSystemService(Context.CONNECTIVITY_SERVICE);
            Network n = cm.getActiveNetwork();
            LinkProperties lp = n == null ? null : cm.getLinkProperties(n);
            if (lp != null) {
                for (InetAddress a : lp.getDnsServers()) {
                    if (sb.length() > 0) sb.append(',');
                    sb.append(a.getHostAddress());
                }
            }
        } catch (Exception e) {
            Log.w(TAG, "DNS", e);
        }
        return sb.toString();
    }
}
