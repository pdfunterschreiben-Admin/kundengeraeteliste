package de.schlueter.kundengeraeteliste;

import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.media.ExifInterface;
import android.util.Log;

import com.google.android.gms.tasks.Tasks;
import com.google.mlkit.common.MlKitException;
import com.google.mlkit.vision.common.InputImage;
import com.google.mlkit.vision.text.Text;
import com.google.mlkit.vision.text.TextRecognition;
import com.google.mlkit.vision.text.TextRecognizer;
import com.google.mlkit.vision.text.latin.TextRecognizerOptions;

import org.json.JSONObject;

import java.io.BufferedInputStream;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.security.SecureRandom;
import java.util.Locale;
import java.util.concurrent.TimeUnit;

/**
 * Kleine Texterkennungs-Stelle nur für das Programm auf diesem Handy (127.0.0.1):
 * Das Programm schickt das Foto vom Typenschild, zurück kommt der erkannte Text (Google ML Kit).
 */
final class OcrDienst {
    private static final String TAG = "KGL-OCR";
    private final Context ctx;
    private ServerSocket server;
    private String schluessel;
    private TextRecognizer erkenner;

    OcrDienst(Context ctx) { this.ctx = ctx; }

    void starten() throws Exception {
        byte[] z = new byte[16];
        new SecureRandom().nextBytes(z);
        StringBuilder sb = new StringBuilder();
        for (byte b : z) sb.append(String.format(Locale.ROOT, "%02x", b));
        schluessel = sb.toString();
        server = new ServerSocket(0, 10, InetAddress.getByName("127.0.0.1"));
        erkenner = TextRecognition.getClient(TextRecognizerOptions.DEFAULT_OPTIONS);
        Thread t = new Thread(() -> {
            while (!server.isClosed()) {
                try {
                    Socket s = server.accept();
                    Thread b = new Thread(() -> bearbeiten(s), "kgl-ocr-anfrage");
                    b.setDaemon(true);
                    b.start();
                } catch (Exception e) {
                    Log.w(TAG, "accept", e);
                }
            }
        }, "kgl-ocr");
        t.setDaemon(true);
        t.start();
    }

    String adresse() { return "http://127.0.0.1:" + server.getLocalPort() + "/ocr/" + schluessel; }

    private void bearbeiten(Socket s) {
        try (Socket sock = s) {
            sock.setSoTimeout(60000);
            InputStream in = new BufferedInputStream(sock.getInputStream());
            String anfrage = zeile(in);
            int laenge = -1;
            String k;
            while (!(k = zeile(in)).isEmpty()) {
                String kl = k.toLowerCase(Locale.ROOT);
                if (kl.startsWith("content-length:")) laenge = Integer.parseInt(k.substring(15).trim());
            }
            JSONObject antwort = new JSONObject();
            if (!anfrage.startsWith("POST /ocr/" + schluessel + " ")) {
                antwort.put("fehler", "Kein Zugriff.");
            } else if (laenge <= 0 || laenge > 40 * 1024 * 1024) {
                antwort.put("fehler", "Kein Foto übergeben.");
            } else {
                byte[] bild = new byte[laenge];
                int n = 0;
                while (n < laenge) {
                    int r = in.read(bild, n, laenge - n);
                    if (r < 0) break;
                    n += r;
                }
                try {
                    antwort.put("text", erkennen(bild));
                } catch (Exception e) {
                    Log.w(TAG, "Erkennung", e);
                    antwort.put("fehler", fehlerText(e));
                }
            }
            byte[] body = antwort.toString().getBytes(StandardCharsets.UTF_8);
            OutputStream out = sock.getOutputStream();
            out.write(("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: " + body.length + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.UTF_8));
            out.write(body);
            out.flush();
        } catch (Exception e) {
            Log.w(TAG, "Anfrage", e);
        }
    }

    private String erkennen(byte[] daten) throws Exception {
        // Drehung aus den Foto-Angaben (EXIF) und Größe begrenzen
        int drehung = 0;
        try {
            ExifInterface exif = new ExifInterface(new ByteArrayInputStream(daten));
            int o = exif.getAttributeInt(ExifInterface.TAG_ORIENTATION, ExifInterface.ORIENTATION_NORMAL);
            if (o == ExifInterface.ORIENTATION_ROTATE_90) drehung = 90;
            else if (o == ExifInterface.ORIENTATION_ROTATE_180) drehung = 180;
            else if (o == ExifInterface.ORIENTATION_ROTATE_270) drehung = 270;
        } catch (Exception ignored) { }
        BitmapFactory.Options nur = new BitmapFactory.Options();
        nur.inJustDecodeBounds = true;
        BitmapFactory.decodeByteArray(daten, 0, daten.length, nur);
        int stufe = 1;
        while (Math.max(nur.outWidth, nur.outHeight) / stufe > 3000) stufe *= 2;
        BitmapFactory.Options opt = new BitmapFactory.Options();
        opt.inSampleSize = stufe;
        Bitmap bmp = BitmapFactory.decodeByteArray(daten, 0, daten.length, opt);
        if (bmp == null) throw new IllegalArgumentException("Das Foto konnte nicht gelesen werden.");
        try {
            Text t = Tasks.await(erkenner.process(InputImage.fromBitmap(bmp, drehung)), 45, TimeUnit.SECONDS);
            return t.getText();
        } finally {
            bmp.recycle();
        }
    }

    private static String fehlerText(Exception e) {
        Throwable c = e.getCause() != null ? e.getCause() : e;
        if (c instanceof MlKitException && ((MlKitException) c).getErrorCode() == MlKitException.UNAVAILABLE) {
            return "Die Texterkennung wird von Google noch eingerichtet. Bitte mit Internet in ein, zwei Minuten noch einmal versuchen.";
        }
        String m = c.getMessage();
        return "Texterkennung fehlgeschlagen" + (m != null ? ": " + m : ".");
    }

    private static String zeile(InputStream in) throws Exception {
        ByteArrayOutputStream b = new ByteArrayOutputStream();
        int c;
        while ((c = in.read()) >= 0) {
            if (c == '\n') break;
            if (c != '\r') b.write(c);
            if (b.size() > 8192) break;
        }
        return b.toString("UTF-8");
    }
}
