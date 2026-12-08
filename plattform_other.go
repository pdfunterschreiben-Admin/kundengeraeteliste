//go:build !windows

package main

// Ersatz fuer Linux/Mac: nur zum Entwickeln und Testen der Oberflaeche.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Anhang struct {
	Name string
	Pfad string
}

type Mail struct {
	Absender  string
	Adresse   string // E-Mail-Adresse des Absenders
	Betreff   string
	Empfangen float64
	Anhaenge  []Anhang
}

var errNurWindows = errors.New("Outlook gibt es nur unter Windows")

func Meldung(titel, text string, frage bool) bool { fmt.Println(titel+":", text); return false }
func EinzelInstanz() bool                         { return true }
func FensterOeffnen(url, daten string) (<-chan struct{}, error) {
	fmt.Println("Oberfläche:", url)
	return nil, nil
}
func Oeffnen(p string) error      { return exec.Command("xdg-open", p).Start() }
func OrdnerZeigen(p string) error { return exec.Command("xdg-open", filepath.Dir(p)).Start() }
func OrdnerWaehlen(t string) (string, error) {
	if d := os.Getenv("KGL_TEST_ORDNER"); d != "" {
		return d, nil
	}
	return "", errors.New("Ordnerauswahl gibt es nur unter Windows – bitte Pfad eintippen")
}
func DateienInZwischenablage(p []string) error { return errNurWindows }
func WhatsAppOeffnen() error                   { return errNurWindows }

// Testpostfach (nur fuer Tests ausserhalb von Windows): gesendete Mails landen hier
var testPostfach []struct {
	Mail
	daten map[string][]byte
}

func OutlookAbrufen(betreff string, nach float64, tmp string, warten bool) ([]Mail, error) {
	if testPostfach == nil {
		return nil, errNurWindows
	}
	var out []Mail
	for i, m := range testPostfach {
		if !strings.HasPrefix(m.Betreff, betreff) || m.Empfangen <= nach {
			continue
		}
		k := Mail{Absender: m.Absender, Adresse: m.Adresse, Betreff: m.Betreff, Empfangen: m.Empfangen}
		for n, b := range m.daten {
			p := filepath.Join(tmp, fmt.Sprintf("%d_%s", i, n))
			_ = os.WriteFile(p, b, 0o644)
			k.Anhaenge = append(k.Anhaenge, Anhang{n, p})
		}
		out = append(out, k)
	}
	return out, nil
}

func OutlookSenden(an, betreff, text string, anh []string) error {
	if testPostfach == nil {
		return errNurWindows
	}
	m := struct {
		Mail
		daten map[string][]byte
	}{Mail{Absender: "Test Kollege", Adresse: "t.kollege@schlueter-gabelstapler.de", Betreff: betreff, Empfangen: Jetzt()}, map[string][]byte{}}
	for _, p := range anh {
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		m.daten[filepath.Base(p)] = b
	}
	testPostfach = append(testPostfach, m)
	return nil
}
func OutlookEntwurf(an, betreff, text string, anh []string) error { return errNurWindows }
func InstallOrdner() string                                       { h, _ := os.UserHomeDir(); return filepath.Join(h, ".local", "kgl") }
func Verknuepfungen(exe string) error                             { return nil }
func NeuStarten(exe string, args ...string) error                 { return exec.Command(exe, args...).Start() }

func SymbolAktualisieren() {}
func TextErkennen(bild string) (string, error) {
	if u := os.Getenv("KGL_OCR"); u != "" {
		ocrQuelle = "Google ML Kit"
		return textErkennenDienst(u, bild)
	}
	return "", errors.New("Texterkennung gibt es nur unter Windows und in der Handy-App")
}
