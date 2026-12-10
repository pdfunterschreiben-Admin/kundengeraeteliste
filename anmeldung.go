package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Anmeldung der Kundengeraeteliste: Name + E-Mail, bestaetigt per Code aus der E-Mail.
type Anmeldung struct {
	ID         string `json:"id"` // Rechner-ID (zufaellig, bleibt)
	Name       string `json:"name"`
	Mail       string `json:"mail"`
	Bestaetigt bool   `json:"bestaetigt"`
	Gesperrt   bool   `json:"gesperrt,omitempty"`
	CodeAn     string `json:"codeAn,omitempty"` // Code wurde an diese Adresse gesendet
}

var anmMu sync.Mutex

func anmeldungDatei() string { return filepath.Join(DatenOrdner(), "anmeldung.json") }

func anmeldungLesen() Anmeldung {
	anmMu.Lock()
	defer anmMu.Unlock()
	var a Anmeldung
	if b, err := os.ReadFile(anmeldungDatei()); err == nil {
		_ = json.Unmarshal(b, &a)
	}
	if a.ID == "" {
		b := make([]byte, 16)
		rand.Read(b)
		a.ID = "kgl-" + hex.EncodeToString(b)
		if j, err := json.Marshal(a); err == nil {
			_ = dateiSchreiben(anmeldungDatei(), j)
		}
	}
	return a
}

func anmeldungSchreiben(a Anmeldung) error {
	anmMu.Lock()
	defer anmMu.Unlock()
	j, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return dateiSchreiben(anmeldungDatei(), j)
}

// AnmeldungNoetig: Programm erst nach bestaetigter Anmeldung nutzbar (in Tests abschaltbar)
func AnmeldungNoetig() bool {
	if os.Getenv("KGL_ANMELDUNG") != "" || os.Getenv("KGL_OHNE_ANMELDUNG") != "" || onlineURL() == "" {
		return false
	}
	a := anmeldungLesen()
	return !a.Bestaetigt || a.Gesperrt
}

// direkte Anfrage ohne Anmeldung (registrieren, bestaetigen, start)
func serverAnfrage(daten map[string]any) (map[string]any, error) {
	u := onlineURL()
	if u == "" {
		return nil, errors.New("Server nicht eingerichtet")
	}
	daten["version"] = Version
	b, _ := json.Marshal(daten)
	resp, err := onlineClient.Post(u, "text/plain;charset=utf-8", strings.NewReader(string(b)))
	if err != nil {
		return nil, errors.New("Keine Verbindung zum Server. Bitte Internetverbindung prüfen (ggf. Firewall/Virenscanner für die Kundengeräteliste freigeben).")
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, errors.New("Ungültige Antwort vom Server")
	}
	if ok, _ := out["ok"].(bool); !ok {
		e, _ := out["error"].(string)
		if e == "" {
			e = "Vom Server abgelehnt"
		}
		return out, errors.New(e)
	}
	return out, nil
}

func (a *App) Registrieren(name, mail string) error {
	name, mail = strings.TrimSpace(name), strings.ToLower(strings.TrimSpace(mail))
	if len(name) < 3 || !strings.Contains(name, " ") {
		return errors.New("Bitte Vor- und Nachnamen eintragen.")
	}
	if err := adresseOK(mail); err != nil {
		return err
	}
	an := anmeldungLesen()
	if _, err := serverAnfrage(map[string]any{"aktion": "registrieren", "id": an.ID, "name": name, "email": mail}); err != nil {
		return err
	}
	an.Name, an.Mail, an.CodeAn, an.Bestaetigt = name, mail, mail, false
	return anmeldungSchreiben(an)
}

func (a *App) Bestaetigen(code string) error {
	an := anmeldungLesen()
	if an.CodeAn == "" {
		return errors.New("Bitte zuerst Namen und E-Mail eintragen.")
	}
	r, err := serverAnfrage(map[string]any{"aktion": "bestaetigen", "id": an.ID, "email": an.CodeAn, "code": strings.TrimSpace(code)})
	if err != nil {
		return err
	}
	an.Bestaetigt, an.CodeAn = true, ""
	an.Gesperrt, _ = r["gesperrt"].(bool)
	if err := anmeldungSchreiben(an); err != nil {
		return err
	}
	go a.OnlineHintergrund()
	return nil
}

// StartPruefen: beim Start fragen, ob die Anmeldung noch gilt (gesperrt?). Ohne Verbindung bleibt alles, wie es ist.
func (a *App) StartPruefen() {
	an := anmeldungLesen()
	if !an.Bestaetigt || onlineURL() == "" {
		return
	}
	r, err := serverAnfrage(map[string]any{"aktion": "start", "id": an.ID, "email": an.Mail})
	if err != nil {
		return
	}
	if bekannt, _ := r["bekannt"].(bool); !bekannt {
		an.Bestaetigt = false // auf dem Server unbekannt (z. B. geloescht): neu anmelden
	} else {
		an.Gesperrt, _ = r["gesperrt"].(bool)
		if b, ok := r["bestaetigt"].(bool); ok {
			an.Bestaetigt = b
		}
	}
	_ = anmeldungSchreiben(an)
}
