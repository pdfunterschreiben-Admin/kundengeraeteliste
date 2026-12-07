package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Adresse des Servers fuer den Online-Abgleich (Google Apps Script, Projekt „Kundengeräteliste Server“).
// Kann beim Bauen per -ldflags oder zum Testen ueber KGL_SERVER gesetzt werden.
var OnlineURL = "https://script.google.com/macros/s/AKfycbyYaq9hHjZZevT-XsAlyV1HU6DAHnqThDho04-g2cifUGBxykjWyhQEOwJVcF14W1IS/exec"

func onlineURL() string {
	if u := os.Getenv("KGL_SERVER"); u != "" {
		return u
	}
	return OnlineURL
}

// Besitzer und Freigaben einer Liste laut Server
type OnlineListe struct {
	LID       string   `json:"lid"`
	Titel     string   `json:"titel"`
	Besitzer  string   `json:"besitzer"`
	Freigaben []string `json:"freigaben"`
	Version   int      `json:"version"`
	Geaendert string   `json:"geaendert"`
	Von       string   `json:"von"`
	Geraete   int      `json:"geraete"`
	// nur in Antworten des Servers (werden nicht gespeichert)
	MeinSchluessel string   `json:"meinSchluessel,omitempty"`
	Bedarf         []Bedarf `json:"bedarf,omitempty"`
}

// Bedarf: Mitglied, fuer das der Listen-Schluessel noch verpackt werden muss
type Bedarf struct {
	Mail string `json:"mail"`
	Pub  string `json:"pub"`
}

func (o OnlineListe) ohneSchluessel() *OnlineListe {
	o.MeinSchluessel, o.Bedarf = "", nil
	return &o
}

type OnlineNutzer struct {
	ID   string `json:"-"`
	Name string `json:"name"`
	Mail string `json:"mail"`
}

// Anmeldung der Service-Mappe auf diesem Rechner
func onlineAnmeldung() (OnlineNutzer, error) {
	if p := os.Getenv("KGL_ANMELDUNG"); p != "" { // nur fuer Tests: "id|mail|name"
		t := strings.SplitN(p, "|", 3)
		for len(t) < 3 {
			t = append(t, "")
		}
		return OnlineNutzer{ID: t[0], Mail: t[1], Name: t[2]}, nil
	}
	var s struct {
		User *struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Email string `json:"email"`
		} `json:"user"`
	}
	b, err := os.ReadFile(filepath.Join(os.Getenv("APPDATA"), "PDF Unterschreiben", "einstellungen.json"))
	if err != nil || json.Unmarshal(b, &s) != nil || s.User == nil || s.User.ID == "" || s.User.Email == "" {
		return OnlineNutzer{}, errors.New("Für den Online-Abgleich musst du auf diesem Rechner in der Service-Mappe angemeldet sein.")
	}
	return OnlineNutzer{ID: s.User.ID, Name: s.User.Name, Mail: strings.ToLower(strings.TrimSpace(s.User.Email))}, nil
}

type onlineAntwort struct {
	OK           bool           `json:"ok"`
	Error        string         `json:"error"`
	Name         string         `json:"name"`
	Mail         string         `json:"mail"`
	Fehlt        bool           `json:"fehlt"`
	Unveraendert bool           `json:"unveraendert"`
	KeinZugriff  bool           `json:"keinZugriff"`
	Konflikt     bool           `json:"konflikt"`
	Daten        string         `json:"daten"`
	Version      int            `json:"version"`
	Listen       []OnlineListe  `json:"listen"`
	Liste        *OnlineListe   `json:"liste"`
	Nutzer       []OnlineNutzer `json:"nutzer"`
	Geloescht    bool           `json:"geloescht"`
	OnlineListe
}

var onlineClient = &http.Client{Timeout: 60 * time.Second}

func onlineAnfrage(aktion string, daten map[string]any) (*onlineAntwort, error) {
	u := onlineURL()
	if u == "" {
		return nil, errors.New("Der Online-Abgleich ist in dieser Version noch nicht eingerichtet.")
	}
	n, err := onlineAnmeldung()
	if err != nil {
		return nil, err
	}
	if daten == nil {
		daten = map[string]any{}
	}
	daten["aktion"], daten["id"], daten["email"], daten["version_programm"] = aktion, n.ID, n.Mail, Version
	if p := eigenerPub(); p != "" {
		daten["pub"] = p
	}
	b, _ := json.Marshal(daten)
	var resp *http.Response
	for versuch := 0; versuch < 3; versuch++ {
		if versuch > 0 {
			time.Sleep(time.Duration(versuch*2) * time.Second)
		}
		resp, err = onlineClient.Post(u, "application/json", bytes.NewReader(b))
		if err == nil && resp.StatusCode == 200 {
			break
		}
		if err == nil {
			resp.Body.Close()
			err = fmt.Errorf("Server antwortet mit %d", resp.StatusCode)
		}
	}
	if err != nil {
		return nil, errors.New("Keine Verbindung zum Server (" + err.Error() + ")")
	}
	defer resp.Body.Close()
	var a onlineAntwort
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(&a); err != nil {
		return nil, errors.New("Ungültige Antwort vom Server")
	}
	if !a.OK && !a.Konflikt {
		if a.Error == "" {
			a.Error = "Server hat die Anfrage abgelehnt"
		}
		return &a, errors.New(a.Error)
	}
	return &a, nil
}

// Inhalt, der auf dem Server liegt (ohne lokale Einstellungen und Protokoll)
type onlineInhalt struct {
	ListenID   string             `json:"listenId"`
	Titel      string             `json:"titel"`
	Untertitel string             `json:"untertitel,omitempty"`
	Betreff    string             `json:"betreff,omitempty"`
	Register   []*Register        `json:"register"`
	Zeit       map[string]float64 `json:"zeit"`
	Geloescht  map[string]float64 `json:"geloescht,omitempty"`
}

func onlineDaten(l *Liste) ([]byte, string) {
	b, _ := json.Marshal(onlineInhalt{l.ListenID, l.Titel, l.Untertitel, l.Betreff, l.Register, l.Zeit, l.Geloescht})
	h := sha256.Sum256(b)
	return b, hex.EncodeToString(h[:8])
}

// listenKey: Schluessel der Liste – lokal gespeichert oder aus dem verpackten Schluessel vom Server
func listenKey(l *Liste, meinSchluessel string) []byte {
	if l.OnlineKey != "" {
		if k, err := base64.StdEncoding.DecodeString(l.OnlineKey); err == nil && len(k) == 32 {
			return k
		}
	}
	if meinSchluessel != "" {
		if k, err := auspacken(meinSchluessel); err == nil && len(k) == 32 {
			l.OnlineKey = base64.StdEncoding.EncodeToString(k)
			return k
		}
	}
	return nil
}

// schluesselVerteilen: Listen-Schluessel fuer Mitglieder verpacken, die ihn noch nicht haben
func schluesselVerteilen(lid string, key []byte, bedarf []Bedarf) error {
	if len(bedarf) == 0 || key == nil {
		return nil
	}
	sk := map[string]any{}
	for _, b := range bedarf {
		if w, err := verpacken(key, b.Pub); err == nil {
			sk[b.Mail] = map[string]string{"pub": b.Pub, "k": w}
		}
	}
	if len(sk) == 0 {
		return nil
	}
	_, err := onlineAnfrage("schluessel", map[string]any{"lid": lid, "schluessel": sk})
	return err
}

var errKeinSchluessel = errors.New("Der Schlüssel für diese Liste fehlt noch. Er kommt automatisch, sobald ein Kollege mit Zugriff die Kundengeräteliste geöffnet hat.")

var onlineSperren sync.Map

func onlineSperre(id string) *sync.Mutex {
	m, _ := onlineSperren.LoadOrStore("o"+id, &sync.Mutex{})
	return m.(*sync.Mutex)
}

// OnlineAbgleich gleicht eine Liste mit dem Server ab: erst den Stand der Kollegen holen und einarbeiten,
// dann eigene Aenderungen hochladen. Bei gleichzeitigen Aenderungen wird wiederholt.
func (a *App) OnlineAbgleich(id string) (AbgleichErgebnis, error) {
	var ges AbgleichErgebnis
	sp := onlineSperre(id)
	sp.Lock()
	defer sp.Unlock()
	err := a.onlineAbgleich(id, &ges)
	a.sp.mu.Lock()
	if l := a.sp.Holen(id); l != nil {
		if err != nil {
			l.OnlineFehler = err.Error()
		} else {
			l.OnlineFehler = ""
			l.OnlineStand = time.Now().Format(time.RFC3339)
		}
		_ = a.sp.Speichern(l)
	}
	a.sp.mu.Unlock()
	return ges, err
}

func (a *App) onlineAbgleich(id string, ges *AbgleichErgebnis) error {
	for versuch := 0; versuch < 4; versuch++ {
		a.sp.mu.Lock()
		l := a.sp.Holen(id)
		if l == nil {
			a.sp.mu.Unlock()
			return errors.New("Liste nicht gefunden")
		}
		if l.ListenID == "" {
			l.ListenID = NeueID()
		}
		lid, ver := l.ListenID, l.OnlineVersion
		a.sp.mu.Unlock()

		h, err := onlineAnfrage("holen", map[string]any{"lid": lid, "version": ver})
		if err != nil {
			return err
		}
		a.sp.mu.Lock()
		l = a.sp.Holen(id)
		if l == nil {
			a.sp.mu.Unlock()
			return errors.New("Liste nicht gefunden")
		}
		_, vorher := onlineDaten(l)
		eigeneAenderungen := vorher != l.OnlineHash || h.Fehlt
		var key []byte
		if h.Fehlt {
			l.OnlineVersion = 0
			if key = listenKey(l, ""); key == nil {
				key = neuerListenKey()
				l.OnlineKey = base64.StdEncoding.EncodeToString(key)
			}
		} else {
			l.OnlineInfo = h.OnlineListe.ohneSchluessel()
			if key = listenKey(l, h.MeinSchluessel); key == nil {
				_ = a.sp.Speichern(l)
				a.sp.mu.Unlock()
				return errKeinSchluessel
			}
		}
		bedarf := h.Bedarf
		if !h.Fehlt && !h.Unveraendert && h.Daten != "" {
			klar, err := entschluesseln(key, h.Daten)
			if err != nil {
				a.sp.mu.Unlock()
				return err
			}
			var srv Liste
			if err := json.Unmarshal(klar, &srv); err != nil {
				a.sp.mu.Unlock()
				return errors.New("Liste auf dem Server ist beschädigt")
			}
			if t, err := entschluesseln(key, srv.Titel); err == nil {
				srv.Titel = string(t)
			}
			_, srvHash := onlineDaten(&srv)
			if len(l.Register) == 0 {
				l.Titel, l.Untertitel, l.Betreff = srv.Titel, srv.Untertitel, srv.Betreff
			}
			if srvHash != vorher {
				if len(l.Register) > 0 {
					a.sp.SicherungAnlegen(l, "vor dem Online-Abgleich")
				}
				von := h.Von
				if von == "" {
					von = "Server"
				}
				ges.Add(Abgleichen(l, &srv, von+" (online)", &AbgleichOpt{RegisterAnlegen: true}))
			}
			l.OnlineVersion = h.Version
		}
		daten, nachher := onlineDaten(l)
		if !eigeneAenderungen {
			// nichts eigenes geaendert: der eingearbeitete Stand gilt als abgeglichen
			l.OnlineHash = nachher
			_ = a.sp.Speichern(l)
			a.sp.mu.Unlock()
			return schluesselVerteilen(lid, key, bedarf)
		}
		basis, titel, geraete := l.OnlineVersion, l.Titel, anzahlGeraete(l)
		_ = a.sp.Speichern(l)
		a.sp.mu.Unlock()

		// Inhalt und Titel verschluesselt hochladen (der Titel steckt im Inhalt nochmals verschluesselt)
		var inhalt onlineInhalt
		_ = json.Unmarshal(daten, &inhalt)
		inhalt.Titel = verschluesseln(key, []byte(titel))
		klar, _ := json.Marshal(inhalt)
		anfrage := map[string]any{"lid": lid, "basis": basis, "titel": verschluesseln(key, []byte(titel)), "geraete": geraete,
			"daten": verschluesseln(key, klar)}
		if h.Fehlt {
			if n, err := onlineAnmeldung(); err == nil {
				if w, err := verpacken(key, eigenerPub()); err == nil {
					anfrage["schluessel"] = map[string]any{n.Mail: map[string]string{"pub": eigenerPub(), "k": w}}
				}
			}
		}
		s, err := onlineAnfrage("speichern", anfrage)
		if err != nil {
			return err
		}
		if s.Konflikt {
			continue // inzwischen geaendert: neu holen und einarbeiten
		}
		a.sp.mu.Lock()
		if l = a.sp.Holen(id); l != nil {
			l.OnlineVersion = s.Version
			if _, jetzt := onlineDaten(l); jetzt == nachher {
				l.OnlineHash = nachher
			} // sonst wurde waehrenddessen lokal geaendert: beim naechsten Mal hochladen
			l.Online = true
			_ = a.sp.Speichern(l)
		}
		a.sp.mu.Unlock()
		return schluesselVerteilen(lid, key, bedarf)
	}
	return errors.New("Die Liste wird gerade von mehreren Kollegen gleichzeitig geändert – bitte gleich noch einmal versuchen.")
}

// OnlineFreigeben stellt die Liste online (falls noch nicht) und gibt sie den Kollegen frei.
func (a *App) OnlineFreigeben(id string, mails []string) (*OnlineListe, error) {
	for _, m := range mails {
		if err := adresseOK(m); err != nil {
			return nil, err
		}
	}
	a.sp.mu.Lock()
	l := a.sp.Holen(id)
	if l == nil {
		a.sp.mu.Unlock()
		return nil, errors.New("Liste nicht gefunden")
	}
	if l.ListenID == "" {
		l.ListenID = NeueID()
	}
	l.Online = true
	_ = a.sp.Speichern(l)
	lid := l.ListenID
	a.sp.mu.Unlock()
	if _, err := a.OnlineAbgleich(id); err != nil {
		return nil, err
	}
	r, err := onlineAnfrage("freigeben", map[string]any{"lid": lid, "mails": mails})
	if err != nil {
		return nil, err
	}
	var key []byte
	a.sp.mu.Lock()
	if l := a.sp.Holen(id); l != nil && r.Liste != nil {
		key = listenKey(l, "")
		l.OnlineInfo = r.Liste.ohneSchluessel()
		_ = a.sp.Speichern(l)
	}
	a.sp.mu.Unlock()
	if r.Liste != nil {
		_ = schluesselVerteilen(lid, key, r.Liste.Bedarf)
		return r.Liste.ohneSchluessel(), nil
	}
	return nil, nil
}

// OnlineBeenden: Liste nicht mehr online abgleichen. Besitzer nimmt sie vom Server, Mitglieder verlassen sie.
func (a *App) OnlineBeenden(id string) error {
	a.sp.mu.Lock()
	l := a.sp.Holen(id)
	if l == nil {
		a.sp.mu.Unlock()
		return errors.New("Liste nicht gefunden")
	}
	lid := l.ListenID
	a.sp.mu.Unlock()
	if _, err := onlineAnfrage("verlassen", map[string]any{"lid": lid}); err != nil {
		return err
	}
	a.sp.mu.Lock()
	defer a.sp.mu.Unlock()
	if l = a.sp.Holen(id); l != nil {
		l.Online, l.OnlineVersion, l.OnlineHash, l.OnlineInfo, l.OnlineFehler = false, 0, "", nil, ""
		return a.sp.Speichern(l)
	}
	return nil
}

// OnlineNeue sucht auf dem Server nach Listen, die mir freigegeben wurden, und legt sie an
// (oder verbindet sie mit einer vorhandenen Liste gleicher Herkunft bzw. gleichen Titels).
func (a *App) OnlineNeue() ([]string, error) {
	r, err := onlineAnfrage("listen", nil)
	if err != nil {
		return nil, err
	}
	var meldungen []string
	for _, ol := range r.Listen {
		a.sp.mu.Lock()
		var lok *Liste
		for _, x := range a.sp.Alle() {
			if x.ListenID == ol.LID {
				lok = x
			}
		}
		// Titel entschluesseln (ohne Schluessel: spaeter noch einmal versuchen)
		tmp := &Liste{}
		if lok != nil {
			tmp.OnlineKey = lok.OnlineKey
		}
		key := listenKey(tmp, ol.MeinSchluessel)
		if key == nil {
			a.sp.mu.Unlock()
			continue
		}
		if t, err := entschluesseln(key, ol.Titel); err == nil {
			ol.Titel = string(t)
		}
		if lok == nil {
			for _, x := range a.sp.Alle() {
				if !x.Online && strings.EqualFold(strings.TrimSpace(x.Titel), strings.TrimSpace(ol.Titel)) {
					lok = x
				}
			}
			if lok != nil {
				a.sp.SicherungAnlegen(lok, "vor dem Verbinden mit der Online-Liste")
				lok.ListenID, lok.OnlineVersion, lok.OnlineHash = ol.LID, 0, "x"
			}
		}
		neu := lok == nil
		if neu {
			lok = &Liste{ID: NeueID(), Titel: ol.Titel, ListenID: ol.LID, Zeit: map[string]float64{}, Quelle: "online von " + ol.Von}
		}
		war := lok.Online
		lok.Online, lok.OnlineInfo = true, ol.ohneSchluessel()
		lok.OnlineKey = base64.StdEncoding.EncodeToString(key)
		_ = a.sp.Speichern(lok)
		id := lok.ID
		a.sp.mu.Unlock()
		if neu || !war {
			if _, err := a.OnlineAbgleich(id); err != nil {
				meldungen = append(meldungen, "„"+ol.Titel+"“: "+err.Error())
				continue
			}
			if neu {
				meldungen = append(meldungen, ol.Besitzer+" hat dir die Liste „"+ol.Titel+"“ freigegeben – sie ist jetzt da.")
			} else {
				meldungen = append(meldungen, "Deine Liste „"+ol.Titel+"“ wird jetzt online mit den Kollegen abgeglichen.")
			}
		}
	}
	return meldungen, nil
}

// OnlineHintergrund: alle Online-Listen regelmaessig abgleichen; geaenderte schneller.
func (a *App) OnlineHintergrund() {
	if onlineURL() == "" {
		return
	}
	if _, err := onlineAnmeldung(); err != nil {
		return
	}
	_, _ = onlineAnfrage("hallo", nil) // oeffentlichen Schluessel dieses Rechners melden
	letzteSuche := time.Time{}
	letzterAbgleich := map[string]time.Time{}
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		if time.Since(letzteSuche) > 3*time.Minute {
			letzteSuche = time.Now()
			if m, err := a.OnlineNeue(); err == nil && len(m) > 0 {
				a.onlineMeldungen(m...)
			}
		}
		a.sp.mu.Lock()
		var ids []string
		for _, l := range a.sp.Alle() {
			if !l.Online {
				continue
			}
			_, h := onlineDaten(l)
			if h != l.OnlineHash || time.Since(letzterAbgleich[l.ID]) > 2*time.Minute {
				ids = append(ids, l.ID)
			}
		}
		a.sp.mu.Unlock()
		for _, id := range ids {
			letzterAbgleich[id] = time.Now()
			if erg, err := a.OnlineAbgleich(id); err == nil && (erg.Geraete > 0 || erg.Neu > 0 || erg.Geloescht > 0) {
				a.sp.mu.Lock()
				titel := ""
				if l := a.sp.Holen(id); l != nil {
					titel = l.Titel
				}
				a.sp.mu.Unlock()
				a.onlineMeldungen(fmt.Sprintf("„%s“: Änderungen der Kollegen übernommen (%d Gerät(e) aktualisiert, %d neu, %d gelöscht).", titel, erg.Geraete, erg.Neu, erg.Geloescht))
			}
		}
		select {
		case <-a.beenden:
			return
		case <-t.C:
		}
	}
}

func (a *App) onlineMeldungen(m ...string) {
	a.pingMu.Lock()
	a.meldungen = append(a.meldungen, m...)
	a.stand++
	a.pingMu.Unlock()
}

// OnlineAlleAbgleichen: vor dem Beenden noch ausstehende Aenderungen hochladen
func (a *App) OnlineAlleAbgleichen() []string {
	if onlineURL() == "" {
		return nil
	}
	a.sp.mu.Lock()
	var ids []string
	for _, l := range a.sp.Alle() {
		if _, h := onlineDaten(l); l.Online && h != l.OnlineHash {
			ids = append(ids, l.ID)
		}
	}
	a.sp.mu.Unlock()
	var fehler []string
	for _, id := range ids {
		if _, err := a.OnlineAbgleich(id); err != nil {
			fehler = append(fehler, err.Error())
		}
	}
	return fehler
}
