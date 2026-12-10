//go:build !js

package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func main() {
	portabel, warten := false, false
	for _, a := range os.Args[1:] {
		if a == "--portabel" || a == "--portable" {
			portabel = true
		}
		if a == "--nach-update" || a == "--warten" {
			warten = true
		}
	}
	handyVorbereiten()
	AltesUpdateAufraeumen()
	daten := DatenOrdner()
	os.MkdirAll(daten, 0o755)
	urlDatei := filepath.Join(daten, "fenster.url")

	if runtime.GOOS == "windows" && !portabel && os.Getenv("KGL_DATEN") == "" {
		if installieren() {
			return
		}
		SymbolAktualisieren()
	}

	einzel := EinzelInstanz()
	for i := 0; !einzel && warten && i < 30; i++ {
		time.Sleep(500 * time.Millisecond)
		einzel = EinzelInstanz()
	}
	if !einzel {
		// Programm laeuft schon: nur das Fenster wieder oeffnen
		if b, err := os.ReadFile(urlDatei); err == nil {
			_, _ = FensterOeffnen(strings.TrimSpace(string(b)), daten)
		}
		return
	}

	sp, err := SpeicherOeffnen(daten)
	if err != nil {
		Meldung("Kundengeräteliste", "Der Datenordner kann nicht geöffnet werden:\n"+err.Error(), false)
		return
	}
	app := NeueApp(sp)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		Meldung("Kundengeräteliste", "Das Programm konnte nicht gestartet werden:\n"+err.Error(), false)
		return
	}
	url := fmt.Sprintf("http://%s/#t=%s", ln.Addr().String(), app.token)
	os.WriteFile(urlDatei, []byte(url), 0o600)
	srv := &http.Server{Handler: app.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)

	go func() {
		if AufHandy() {
			return // Updates holt die Handy-App selbst
		}
		sp.mu.Lock()
		test := sp.Einst.Testversionen
		sp.mu.Unlock()
		UpdatePruefen(test)
		for {
			time.Sleep(4 * time.Hour)
			UpdatePruefen(test)
		}
	}()

	var fensterZu <-chan struct{}
	if os.Getenv("KGL_KEIN_FENSTER") == "" {
		fensterZu, _ = FensterOeffnen(url, daten)
	} else {
		fmt.Println(url)
	}
	go func() { app.StartPruefen(); app.OnlineHintergrund() }()
	app.Ueberwachen(fensterZu)
}

// Beim ersten Start: in den Benutzer-Programmordner kopieren und Verknuepfungen anlegen.
// true = installierte Version wurde gestartet, diese Instanz beendet sich.
func installieren() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	exe, _ = filepath.EvalSymlinks(exe)
	ziel := filepath.Join(InstallOrdner(), "Kundengeraeteliste.exe")
	if strings.EqualFold(filepath.Clean(exe), filepath.Clean(ziel)) {
		return false
	}
	versionDatei := filepath.Join(InstallOrdner(), "version.txt")
	if _, err := os.Stat(ziel); err == nil {
		alt, _ := os.ReadFile(versionDatei)
		if !neuer(Version, strings.TrimSpace(string(alt))) {
			// installierte Version ist gleich oder neuer: die starten
			return NeuStarten(ziel) == nil
		}
		// diese Datei ist neuer: installierte Version ersetzen
		os.Remove(ziel + ".alt")
		if err := os.Rename(ziel, ziel+".alt"); err != nil {
			return NeuStarten(ziel) == nil
		}
		if err := dateiKopieren(exe, ziel); err != nil {
			os.Rename(ziel+".alt", ziel)
			return NeuStarten(ziel) == nil
		}
		os.WriteFile(versionDatei, []byte(Version), 0o644)
		_ = Verknuepfungen(ziel)
		return NeuStarten(ziel, "--warten") == nil
	}
	if !Meldung("Kundengeräteliste", "Kundengeräteliste jetzt installieren?\n\nDas Programm wird für deinen Benutzer eingerichtet, mit Verknüpfung auf dem Desktop und im Startmenü. Updates kommen danach automatisch.\n\n(Nein = nur dieses Mal so starten)", true) {
		return false
	}
	if err := os.MkdirAll(InstallOrdner(), 0o755); err != nil {
		Meldung("Kundengeräteliste", "Installation nicht möglich:\n"+err.Error(), false)
		return false
	}
	if err := dateiKopieren(exe, ziel); err != nil {
		Meldung("Kundengeräteliste", "Installation nicht möglich:\n"+err.Error(), false)
		return false
	}
	os.WriteFile(versionDatei, []byte(Version), 0o644)
	_ = Verknuepfungen(ziel)
	return NeuStarten(ziel, "--warten") == nil
}

func dateiKopieren(von, nach string) error {
	in, err := os.Open(von)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(nach)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
