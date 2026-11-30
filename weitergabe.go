package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Betreff, an dem das Programm eine weitergegebene Liste erkennt
const WeitergabeBetreff = "Kundengeraeteliste weitergegeben: "

// Angebot: eine von einem Kollegen weitergegebene Liste, die noch nicht übernommen wurde
type Angebot struct {
	Schluessel string `json:"schluessel"`
	Von        string `json:"von"`
	Adresse    string `json:"adresse"`
	Titel      string `json:"titel"`
	Geraete    int    `json:"geraete"`
	Register   int    `json:"register"`
	Zeit       string `json:"zeit"`
	Vorhanden  string `json:"vorhanden,omitempty"` // ID, falls es die Liste schon gibt
	datei      []byte
	name       string
}

// Weitergeben schickt die Liste (mit Abgleich-Daten) an Kollegen, die das Programm auch nutzen.
func (a *App) Weitergeben(id, an, text string, merken bool) (string, error) {
	adr := Adressen(an)
	for _, x := range adr {
		if !strings.Contains(x, "@") || strings.ContainsAny(x, " <>") {
			return "", errors.New("Ungültige E-Mail-Adresse: " + x)
		}
	}
	if len(adr) == 0 {
		return "", errors.New("Bitte mindestens eine E-Mail-Adresse angeben.")
	}
	a.sp.mu.Lock()
	l := a.sp.Holen(id)
	if l == nil {
		a.sp.mu.Unlock()
		return "", errors.New("Liste nicht gefunden")
	}
	daten, err := ListeAlsXlsx(l, true)
	titel, dateiname := l.Titel, l.DateiName()
	a.sp.mu.Unlock()
	if err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp("", "kgl-weitergabe")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	pfad := filepath.Join(tmp, dateiname+".xlsx")
	if err := os.WriteFile(pfad, daten, 0o644); err != nil {
		return "", err
	}
	body := "Hallo,\r\n\r\nich gebe dir die Geräteliste „" + titel + "“.\r\n"
	if strings.TrimSpace(text) != "" {
		body += "\r\n" + strings.TrimSpace(text) + "\r\n"
	}
	body += "\r\nWenn du die Kundengeräteliste nutzt, bietet sie dir die Liste beim nächsten Start zum Übernehmen an " +
		"(oder unter „Excel-Listen importieren → Von Kollegen weitergegebene Listen“). Danach gleicht ihr die Liste wie gewohnt über „Synchronisieren“ ab.\r\n" +
		"Ohne das Programm kannst du die angehängte Excel-Datei öffnen.\r\n\r\n(Gesendet aus der Kundengeräteliste)"
	if err := OutlookSenden(strings.Join(adr, "; "), WeitergabeBetreff+titel, body, []string{pfad}); err != nil {
		return "", err
	}
	if merken {
		a.sp.mu.Lock()
		if l = a.sp.Holen(id); l != nil {
			l.Empfaenger = strings.Join(Adressen(l.Empfaenger+";"+strings.Join(adr, ";")), "; ")
			_ = a.sp.Speichern(l)
		}
		a.sp.mu.Unlock()
	}
	return "„" + titel + "“ wurde an " + strings.Join(adr, ", ") + " gesendet.", nil
}

// Weitergaben sucht im Posteingang nach Listen, die Kollegen weitergegeben haben (letzte 60 Tage).
func (a *App) Weitergaben() ([]Angebot, error) {
	tmp, err := os.MkdirTemp("", "kgl-angebote")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	mails, err := OutlookAbrufen(WeitergabeBetreff, Jetzt()-60, tmp, false)
	if err != nil {
		return nil, err
	}
	a.sp.mu.Lock()
	erledigt := map[string]bool{}
	for _, k := range a.sp.Einst.Weitergaben {
		erledigt[k] = true
	}
	a.sp.mu.Unlock()
	var out []Angebot
	for _, m := range mails {
		for _, an := range m.Anhaenge {
			key := fmt.Sprintf("%.8f|%s|%s", m.Empfangen, strings.ToLower(m.Adresse), an.Name)
			if erledigt[key] {
				continue
			}
			b, err := os.ReadFile(an.Pfad)
			if err != nil {
				continue
			}
			mp, err := MappeLesen(b)
			if err != nil {
				continue
			}
			l, err := ListeAusMappe(mp)
			if err != nil {
				continue
			}
			ang := Angebot{Schluessel: key, Von: m.Absender, Adresse: m.Adresse, Titel: l.Titel, Geraete: anzahlGeraete(l),
				Register: len(l.Register), Zeit: VonSerial(m.Empfangen).Format("02.01.2006 15:04"), datei: b, name: an.Name}
			a.sp.mu.Lock()
			for _, x := range a.sp.Alle() {
				if l.ListenID != "" && x.ListenID == l.ListenID {
					ang.Vorhanden = x.ID
				}
			}
			a.sp.mu.Unlock()
			out = append(out, ang)
		}
	}
	a.sp.mu.Lock()
	a.angebote = map[string]Angebot{}
	for _, x := range out {
		a.angebote[x.Schluessel] = x
	}
	a.sp.mu.Unlock()
	return out, nil
}

func (a *App) weitergabeErledigt(key string) {
	a.sp.mu.Lock()
	defer a.sp.mu.Unlock()
	a.sp.Einst.Weitergaben = append(a.sp.Einst.Weitergaben, key)
	if n := len(a.sp.Einst.Weitergaben); n > 200 {
		a.sp.Einst.Weitergaben = a.sp.Einst.Weitergaben[n-200:]
	}
	_ = a.sp.EinstSpeichern()
	delete(a.angebote, key)
}

// AngebotAnnehmen übernimmt die Liste (oder gleicht sie mit der vorhandenen ab) und trägt den Kollegen als Abgleich-Partner ein.
func (a *App) AngebotAnnehmen(key string) (interface{}, error) {
	a.sp.mu.Lock()
	ang, ok := a.angebote[key]
	a.sp.mu.Unlock()
	if !ok {
		return nil, errors.New("Diese Liste ist nicht mehr verfügbar. Bitte erneut suchen.")
	}
	modus := ""
	if ang.Vorhanden != "" {
		modus = "abgleichen"
	}
	erg, err := a.importieren(map[string][]byte{ang.name: ang.datei}, []string{ang.name}, map[string]string{ang.name: "von " + ang.Von}, modus, ang.Vorhanden)
	if err != nil {
		return nil, err
	}
	if liste, ok := erg.([]ImportErgebnis); ok && len(liste) == 1 {
		if liste[0].Status == "vorhanden" {
			// gleicher Titel, andere Liste: als eigene Liste übernehmen
			erg, err = a.importieren(map[string][]byte{ang.name: ang.datei}, []string{ang.name}, map[string]string{ang.name: "von " + ang.Von}, "neu", "")
			if err != nil {
				return nil, err
			}
			liste, _ = erg.([]ImportErgebnis)
		}
		if len(liste) == 1 && liste[0].ID != "" && ang.Adresse != "" {
			a.sp.mu.Lock()
			if l := a.sp.Holen(liste[0].ID); l != nil {
				l.Empfaenger = strings.Join(Adressen(l.Empfaenger+";"+ang.Adresse), "; ")
				_ = a.sp.Speichern(l)
			}
			a.sp.mu.Unlock()
		}
	}
	a.weitergabeErledigt(key)
	return erg, nil
}
