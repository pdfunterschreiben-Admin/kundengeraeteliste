package de.schlueter.kundengeraeteliste;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.Intent;
import android.graphics.Color;
import android.net.Uri;
import android.os.Bundle;
import android.provider.MediaStore;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.webkit.JavascriptInterface;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.TextView;
import android.widget.Toast;

import androidx.core.content.FileProvider;

import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.net.URLDecoder;
import java.util.ArrayList;
import java.util.List;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

public class MainActivity extends Activity {
    private static final int WAHL = 41;

    private WebView web;
    private View ladeBild;
    private TextView ladeText;
    private ValueCallback<Uri[]> dateiRueckruf;
    private Uri fotoUri;
    private Aktualisierung aktualisierung;
    private boolean gestartet;

    @Override
    protected void onCreate(Bundle b) {
        super.onCreate(b);
        FrameLayout rahmen = new FrameLayout(this);
        rahmen.setBackgroundColor(Color.parseColor("#1E2228"));

        web = new WebView(this);
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(true);
        s.setMediaPlaybackRequiresUserGesture(true);
        s.setTextZoom(100);
        web.setBackgroundColor(Color.parseColor("#1E2228"));
        web.addJavascriptInterface(new Bruecke(), "KGLAndroid");
        web.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
                Uri u = r.getUrl();
                if ("127.0.0.1".equals(u.getHost())) return false;
                try { startActivity(new Intent(Intent.ACTION_VIEW, u)); } catch (ActivityNotFoundException ignored) { }
                return true;
            }

            @Override
            public void onPageFinished(WebView v, String url) {
                ladeBild.setVisibility(View.GONE);
            }
        });
        web.setWebChromeClient(new WebChromeClient() {
            @Override
            public boolean onShowFileChooser(WebView v, ValueCallback<Uri[]> cb, FileChooserParams p) {
                return dateiWaehlen(cb, p);
            }
        });
        rahmen.addView(web, new FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        // Startbild, bis das Programm läuft
        LinearLayout lade = new LinearLayout(this);
        lade.setOrientation(LinearLayout.VERTICAL);
        lade.setGravity(Gravity.CENTER);
        lade.setBackgroundColor(Color.parseColor("#1E2228"));
        ImageView logo = new ImageView(this);
        logo.setImageResource(R.drawable.logo);
        int px = (int) (96 * getResources().getDisplayMetrics().density);
        lade.addView(logo, new LinearLayout.LayoutParams(px, px));
        ladeText = new TextView(this);
        ladeText.setText("Kundengeräteliste wird gestartet …");
        ladeText.setTextColor(Color.parseColor("#D3D7DE"));
        ladeText.setTextSize(16);
        ladeText.setGravity(Gravity.CENTER);
        ladeText.setPadding(px / 3, px / 3, px / 3, px / 6);
        lade.addView(ladeText);
        lade.addView(new ProgressBar(this));
        ladeBild = lade;
        rahmen.addView(lade, new FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        setContentView(rahmen);

        aktualisierung = new Aktualisierung(this);
        programmStarten();
        aktualisierung.pruefen(true);
    }

    private void programmStarten() {
        ladeBild.setVisibility(View.VISIBLE);
        ladeText.setText("Kundengeräteliste wird gestartet …");
        new Thread(() -> {
            try {
                String url = Dienst.starten(this);
                runOnUiThread(() -> { gestartet = true; web.loadUrl(url); });
            } catch (Exception e) {
                runOnUiThread(() -> {
                    ladeText.setText("Das Programm konnte nicht gestartet werden:\n" + e.getMessage());
                    new AlertDialog.Builder(this).setTitle("Start fehlgeschlagen").setMessage(String.valueOf(e.getMessage()))
                            .setPositiveButton("Nochmal", (d, w) -> programmStarten())
                            .setNegativeButton("Schließen", (d, w) -> finish()).show();
                });
            }
        }, "kgl-start").start();
    }

    @Override
    protected void onResume() {
        super.onResume();
        aktualisierung.fortsetzen();
        if (gestartet && !Dienst.laeuft()) {
            gestartet = false;
            programmStarten();
        } else if (gestartet) {
            web.evaluateJavascript("window.kglWieder && kglWieder()", null);
        }
    }

    @Override
    public void onBackPressed() {
        web.evaluateJavascript("window.kglZurueck ? kglZurueck() : false", (r) -> {
            if (!"true".equals(r)) moveTaskToBack(true);
        });
    }

    // ---------- Dateien und Kamera ----------
    private boolean dateiWaehlen(ValueCallback<Uri[]> cb, WebChromeClient.FileChooserParams p) {
        if (dateiRueckruf != null) dateiRueckruf.onReceiveValue(null);
        dateiRueckruf = cb;
        boolean bild = false;
        for (String t : p.getAcceptTypes()) if (t != null && t.startsWith("image/")) bild = true;
        Intent kamera = null;
        if (bild) {
            try {
                File ordner = new File(getCacheDir(), "fotos");
                ordner.mkdirs();
                File f = File.createTempFile("typenschild_", ".jpg", ordner);
                fotoUri = FileProvider.getUriForFile(this, getPackageName() + ".dateien", f);
                kamera = new Intent(MediaStore.ACTION_IMAGE_CAPTURE);
                kamera.putExtra(MediaStore.EXTRA_OUTPUT, fotoUri);
                kamera.addFlags(Intent.FLAG_GRANT_WRITE_URI_PERMISSION | Intent.FLAG_GRANT_READ_URI_PERMISSION);
                kamera.setClipData(ClipData.newRawUri("", fotoUri));
            } catch (Exception e) {
                kamera = null;
            }
        }
        Intent ziel;
        if (bild && p.isCaptureEnabled() && kamera != null) {
            ziel = kamera;
        } else {
            Intent waehlen = new Intent(Intent.ACTION_GET_CONTENT);
            waehlen.addCategory(Intent.CATEGORY_OPENABLE);
            waehlen.setType(bild ? "image/*" : "*/*");
            if (p.getMode() == WebChromeClient.FileChooserParams.MODE_OPEN_MULTIPLE) waehlen.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true);
            ziel = Intent.createChooser(waehlen, bild ? "Foto wählen" : "Datei wählen");
            if (kamera != null) ziel.putExtra(Intent.EXTRA_INITIAL_INTENTS, new Intent[]{kamera});
            else fotoUri = null;
        }
        try {
            startActivityForResult(ziel, WAHL);
        } catch (ActivityNotFoundException e) {
            dateiRueckruf = null;
            Toast.makeText(this, "Keine App zum Auswählen gefunden.", Toast.LENGTH_LONG).show();
            return false;
        }
        return true;
    }

    @Override
    protected void onActivityResult(int code, int ergebnis, Intent daten) {
        super.onActivityResult(code, ergebnis, daten);
        if (code != WAHL || dateiRueckruf == null) return;
        Uri[] r = null;
        if (ergebnis == RESULT_OK) {
            List<Uri> l = new ArrayList<>();
            if (daten != null && daten.getClipData() != null && daten.getData() == null && !istFoto(daten)) {
                ClipData c = daten.getClipData();
                for (int i = 0; i < c.getItemCount(); i++) l.add(c.getItemAt(i).getUri());
            } else if (daten != null && daten.getData() != null) {
                l.add(daten.getData());
            } else if (fotoUri != null) {
                l.add(fotoUri); // Kamera: Foto liegt in der vorbereiteten Datei
            }
            if (!l.isEmpty()) r = l.toArray(new Uri[0]);
        }
        dateiRueckruf.onReceiveValue(r);
        dateiRueckruf = null;
    }

    private boolean istFoto(Intent d) {
        ClipData c = d.getClipData();
        return fotoUri != null && c != null && c.getItemCount() == 1 && fotoUri.equals(c.getItemAt(0).getUri());
    }

    // ---------- Schnittstelle für die Oberfläche (window.KGLAndroid) ----------
    final class Bruecke {
        @JavascriptInterface
        public String version() { return BuildConfig.VERSION_NAME; }

        @JavascriptInterface
        public void updatePruefen() { runOnUiThread(() -> aktualisierung.pruefen(false)); }

        /** Datei vom Programm laden (z. B. Excel-Export) und über das Teilen-Menü weitergeben. */
        @JavascriptInterface
        public void teilen(String url) {
            if (url == null || !url.startsWith("http://127.0.0.1:")) return;
            new Thread(() -> {
                try {
                    HttpURLConnection c = (HttpURLConnection) new URL(url).openConnection();
                    c.setReadTimeout(60000);
                    if (c.getResponseCode() != 200) throw new Exception("Fehler " + c.getResponseCode());
                    String name = dateiName(c.getHeaderField("Content-Disposition"));
                    File ordner = new File(getCacheDir(), "teilen");
                    ordner.mkdirs();
                    File f = new File(ordner, name);
                    try (InputStream in = c.getInputStream(); OutputStream out = new FileOutputStream(f)) {
                        byte[] b = new byte[65536];
                        int n;
                        while ((n = in.read(b)) > 0) out.write(b, 0, n);
                    }
                    Uri u = FileProvider.getUriForFile(MainActivity.this, getPackageName() + ".dateien", f);
                    String typ = name.endsWith(".xlsm") ? "application/vnd.ms-excel.sheet.macroEnabled.12"
                            : "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet";
                    Intent i = new Intent(Intent.ACTION_SEND);
                    i.setType(typ);
                    i.putExtra(Intent.EXTRA_STREAM, u);
                    i.putExtra(Intent.EXTRA_SUBJECT, name);
                    i.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
                    i.setClipData(ClipData.newRawUri(name, u));
                    runOnUiThread(() -> startActivity(Intent.createChooser(i, "Excel-Datei teilen")));
                } catch (Exception e) {
                    runOnUiThread(() -> Toast.makeText(MainActivity.this, "Teilen nicht möglich: " + e.getMessage(), Toast.LENGTH_LONG).show());
                }
            }, "kgl-teilen").start();
        }
    }

    static String dateiName(String cd) {
        String name = "Geraeteliste.xlsx";
        if (cd != null) {
            Matcher m = Pattern.compile("filename\\*=UTF-8''([^;]+)", Pattern.CASE_INSENSITIVE).matcher(cd);
            Matcher m2 = Pattern.compile("filename=\"?([^\";]+)\"?", Pattern.CASE_INSENSITIVE).matcher(cd);
            try {
                if (m.find()) name = URLDecoder.decode(m.group(1), "UTF-8");
                else if (m2.find()) name = m2.group(1);
            } catch (Exception ignored) { }
        }
        return name.replaceAll("[\\\\/:*?\"<>|]", "_");
    }
}
