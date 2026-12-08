package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Nachbau des Apps-Script-Servers (server/Code.gs) fuer Tests
type testServer struct {
	mu     sync.Mutex
	listen map[string]*OnlineListe
	daten  map[string]string
	pubs   map[string][]string             // mail -> Schluessel aller Geraete (Rechner, Handy)
	sk     map[string]map[string][2]string // lid -> "mail|pub" -> {pub, k}
}

func (ts *testServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	var d map[string]any
	json.NewDecoder(r.Body).Decode(&d)
	mail, _ := d["email"].(string)
	lid, _ := d["lid"].(string)
	num := func(k string) int { f, _ := d[k].(float64); return int(f) }
	aus := func(o any) { json.NewEncoder(w).Encode(o) }
	darf := func(e *OnlineListe) bool {
		if e.Besitzer == mail {
			return true
		}
		for _, f := range e.Freigaben {
			if f == mail {
				return true
			}
		}
		return false
	}
	meinPub, _ := d["pub"].(string)
	if meinPub != "" {
		neu := true
		for _, p := range ts.pubs[mail] {
			if p == meinPub {
				neu = false
			}
		}
		if neu {
			ts.pubs[mail] = append(ts.pubs[mail], meinPub)
		}
	}
	e := ts.listen[lid]
	mit := func(e *OnlineListe) map[string]any {
		o := map[string]any{"lid": e.LID, "titel": e.Titel, "besitzer": e.Besitzer, "freigaben": e.Freigaben, "version": e.Version, "von": e.Von}
		if k, ok := ts.sk[e.LID][mail+"|"+meinPub]; ok {
			o["meinSchluessel"] = k[1]
		}
		var bed []map[string]string
		for _, m := range append([]string{e.Besitzer}, e.Freigaben...) {
			for _, p := range ts.pubs[m] {
				if _, ok := ts.sk[e.LID][m+"|"+p]; !ok {
					bed = append(bed, map[string]string{"mail": m, "pub": p})
				}
			}
		}
		o["bedarf"] = bed
		return o
	}
	nimmSK := func(lid string) {
		x, _ := d["schluessel"].(map[string]any)
		if ts.sk[lid] == nil {
			ts.sk[lid] = map[string][2]string{}
		}
		for m, v := range x {
			vv := v.(map[string]any)
			ts.sk[lid][m+"|"+vv["pub"].(string)] = [2]string{vv["pub"].(string), vv["k"].(string)}
		}
	}
	switch d["aktion"] {
	case "schluessel":
		nimmSK(lid)
		aus(map[string]any{"ok": true})
	case "listen":
		var l []map[string]any
		for _, x := range ts.listen {
			if darf(x) {
				l = append(l, mit(x))
			}
		}
		aus(map[string]any{"ok": true, "listen": l})
	case "holen":
		if e == nil {
			aus(map[string]any{"ok": true, "fehlt": true})
			return
		}
		if !darf(e) {
			aus(map[string]any{"ok": false, "keinZugriff": true, "error": "kein Zugriff"})
			return
		}
		o := mit(e)
		o["ok"] = true
		if num("version") == e.Version {
			o["unveraendert"] = true
		} else {
			o["daten"] = ts.daten[lid]
		}
		aus(o)
	case "speichern":
		if e == nil {
			ts.listen[lid] = &OnlineListe{LID: lid, Titel: d["titel"].(string), Besitzer: mail, Version: 1, Von: mail}
			ts.daten[lid] = d["daten"].(string)
			nimmSK(lid)
			aus(map[string]any{"ok": true, "version": 1})
			return
		}
		if !darf(e) {
			aus(map[string]any{"ok": false, "error": "kein Zugriff"})
			return
		}
		if num("basis") != e.Version {
			aus(map[string]any{"ok": false, "konflikt": true, "version": e.Version})
			return
		}
		e.Version++
		e.Von = mail
		ts.daten[lid] = d["daten"].(string)
		aus(map[string]any{"ok": true, "version": e.Version})
	case "freigeben":
		for _, m := range d["mails"].([]any) {
			e.Freigaben = append(e.Freigaben, m.(string))
		}
		aus(map[string]any{"ok": true, "liste": mit(e)})
	default:
		aus(map[string]any{"ok": false, "error": "?"})
	}
}

func TestOnlineAbgleich(t *testing.T) {
	ts := &testServer{listen: map[string]*OnlineListe{}, daten: map[string]string{}, pubs: map[string][]string{}, sk: map[string]map[string][2]string{}}
	schl := t.TempDir()
	srv := httptest.NewServer(ts)
	defer srv.Close()
	t.Setenv("KGL_SERVER", srv.URL)

	als := func(mail string) {
		geraet := ""
		if i := strings.Index(mail, "#"); i > 0 { // zweites Geraet desselben Nutzers, z. B. "mail#handy"
			mail, geraet = mail[:i], mail[i+1:]
		}
		t.Setenv("KGL_ANMELDUNG", "id-"+mail+geraet+"|"+mail+"|"+mail)
		t.Setenv("KGL_SCHLUESSEL", schl+"/"+mail+geraet+".json")
		paarMu.Lock()
		paar = nil
		paarMu.Unlock()
	}

	// Benjamin: Claas-Liste online stellen und Johannes freigeben
	ichSp, _ := SpeicherOeffnen(t.TempDir())
	ich := NeueApp(ichSp)
	l := claas(t)
	l.ID = "c1"
	ichSp.mu.Lock()
	ichSp.Speichern(l)
	ichSp.mu.Unlock()
	n0 := anzahlGeraete(l)
	als("b.stockey@schlueter-gabelstapler.de")
	if _, err := ich.OnlineFreigeben("c1", []string{"j.jaeger@schlueter-gabelstapler.de"}); err != nil {
		t.Fatal(err)
	}

	for lid, d := range ts.daten {
		if !strings.HasPrefix(d, "v1:") || strings.Contains(d, "10846") || strings.Contains(ts.listen[lid].Titel, "Claas") {
			t.Fatalf("Daten auf dem Server nicht verschlüsselt")
		}
	}
	// Johannes hat schon eine eigene Claas-Liste (aus Excel) mit 2 Geraeten mehr – wird verbunden
	jSp, _ := SpeicherOeffnen(t.TempDir())
	jo := NeueApp(jSp)
	jl := claas(t)
	jl.ID, jl.ListenID = "j1", "andere-id"
	r := jl.Register[0]
	for i, sn := range []string{"99001", "99002"} {
		z := &Zeile{ID: sn, Werte: make([]Wert, len(r.Spalten))}
		z.Werte[r.Spalte(spSN)] = Wert{T: "s", V: sn}
		z.Werte[r.Spalte("Typ")] = Wert{T: "s", V: "8FBE15T"}
		r.Zeilen = append(r.Zeilen, z)
		jl.ZeitSetzen(r, z, spSN, Jetzt()+float64(i)/1e6)
	}
	jSp.mu.Lock()
	jSp.Speichern(jl)
	jSp.mu.Unlock()
	als("j.jaeger@schlueter-gabelstapler.de")
	if m, _ := jo.OnlineNeue(); len(m) != 0 { // noch kein Schluessel: erst melden
		t.Fatalf("ohne Schlüssel schon verbunden: %v", m)
	}
	als("b.stockey@schlueter-gabelstapler.de")
	if _, err := ich.OnlineAbgleich("c1"); err != nil { // verteilt den Schluessel an Johannes
		t.Fatal(err)
	}
	als("j.jaeger@schlueter-gabelstapler.de")
	m, err := jo.OnlineNeue()
	if err != nil || len(m) != 1 {
		t.Fatalf("%v %v", err, m)
	}
	if len(jSp.Alle()) != 1 || anzahlGeraete(jSp.Holen("j1")) != n0+2 {
		t.Fatalf("Johannes: %d Listen, %d Geräte", len(jSp.Alle()), anzahlGeraete(jSp.Holen("j1")))
	}

	// Benjamin holt sich die 2 Geraete
	als("b.stockey@schlueter-gabelstapler.de")
	if _, err := ich.OnlineAbgleich("c1"); err != nil {
		t.Fatal(err)
	}
	if anzahlGeraete(ichSp.Holen("c1")) != n0+2 {
		t.Fatalf("Benjamin hat %d statt %d", anzahlGeraete(ichSp.Holen("c1")), n0+2)
	}

	// Benjamin loescht ein Geraet und aendert eins – Johannes bekommt beides
	ichSp.mu.Lock()
	b := ichSp.Holen("c1")
	rb := b.Register[0]
	var weg *Zeile
	for i, z := range rb.Zeilen {
		if rb.Wert(z, spSN).Text() == "99001" {
			weg = z
			b.GeraetGeloescht(rb, z)
			rb.Zeilen = append(rb.Zeilen[:i], rb.Zeilen[i+1:]...)
			break
		}
	}
	z0 := rb.Zeilen[0]
	z0.Werte[rb.Spalte(spStunden)] = Wert{T: "s", V: "4711h"}
	b.ZeitSetzen(rb, z0, spStunden, Jetzt()+0.001)
	ichSp.Speichern(b)
	ichSp.mu.Unlock()
	if weg == nil {
		t.Fatal("99001 nicht gefunden")
	}
	if _, err := ich.OnlineAbgleich("c1"); err != nil {
		t.Fatal(err)
	}
	als("j.jaeger@schlueter-gabelstapler.de")
	erg, err := jo.OnlineAbgleich("j1")
	if err != nil {
		t.Fatal(err)
	}
	jl = jSp.Holen("j1")
	if anzahlGeraete(jl) != n0+1 || erg.Geloescht != 1 {
		t.Fatalf("Johannes nach Löschen: %d Geräte, %+v", anzahlGeraete(jl), erg)
	}
	gefunden := false
	for _, z := range jl.Register[0].Zeilen {
		if strings.Contains(jl.Register[0].Wert(z, spStunden).Text(), "4711") {
			gefunden = true
		}
	}
	if !gefunden {
		t.Error("Änderung nicht angekommen")
	}
	// Geloeschtes kommt bei Benjamin nicht zurueck
	als("b.stockey@schlueter-gabelstapler.de")
	ich.OnlineAbgleich("c1")
	if anzahlGeraete(ichSp.Holen("c1")) != n0+1 {
		t.Errorf("gelöschtes Gerät ist zurück: %d", anzahlGeraete(ichSp.Holen("c1")))
	}
	// gleichzeitige Aenderung (Konflikt) wird zusammengefuehrt
	ichSp.mu.Lock()
	b = ichSp.Holen("c1")
	b.Register[0].Zeilen[1].Werte[b.Register[0].Spalte(spStunden)] = Wert{T: "s", V: "111h"}
	b.ZeitSetzen(b.Register[0], b.Register[0].Zeilen[1], spStunden, Jetzt()+0.002)
	ichSp.mu.Unlock()
	als("j.jaeger@schlueter-gabelstapler.de")
	jSp.mu.Lock()
	jl = jSp.Holen("j1")
	jl.Register[0].Zeilen[2].Werte[jl.Register[0].Spalte(spStunden)] = Wert{T: "s", V: "222h"}
	jl.ZeitSetzen(jl.Register[0], jl.Register[0].Zeilen[2], spStunden, Jetzt()+0.002)
	jSp.mu.Unlock()
	jo.OnlineAbgleich("j1")
	als("b.stockey@schlueter-gabelstapler.de")
	ich.OnlineAbgleich("c1")
	als("j.jaeger@schlueter-gabelstapler.de")
	jo.OnlineAbgleich("j1")
	cnt := func(l *Liste) string {
		s := ""
		for _, z := range l.Register[0].Zeilen {
			v := l.Register[0].Wert(z, spStunden).Text()
			if v == "111h" || v == "222h" {
				s += v
			}
		}
		return s
	}
	if c1, c2 := cnt(ichSp.Holen("c1")), cnt(jSp.Holen("j1")); len(c1) != 8 || len(c2) != 8 {
		t.Errorf("Zusammenführen: %q / %q", c1, c2)
	}
	// neuer Kollege ohne eigene Liste bekommt sie komplett
	als("b.stockey@schlueter-gabelstapler.de")
	ich.OnlineFreigeben("c1", []string{"k.neu@schlueter-gabelstapler.de"})
	kSp, _ := SpeicherOeffnen(t.TempDir())
	k := NeueApp(kSp)
	als("k.neu@schlueter-gabelstapler.de")
	k.OnlineNeue()
	als("j.jaeger@schlueter-gabelstapler.de") // ein Mitglied (nicht der Besitzer) verteilt den Schluessel
	jo.OnlineAbgleich("j1")
	als("k.neu@schlueter-gabelstapler.de")
	if m, err := k.OnlineNeue(); err != nil || len(m) != 1 || len(kSp.Alle()) != 1 {
		t.Fatalf("%v %v", err, m)
	}
	kl := kSp.Alle()[0]
	if anzahlGeraete(kl) != anzahlGeraete(ichSp.Holen("c1")) || kl.Titel != l.Titel || len(kl.Register[0].Spalten) != len(l.Register[0].Spalten) {
		t.Errorf("neuer Kollege: %d Geräte, Titel %q", anzahlGeraete(kl), kl.Titel)
	}
	// Benjamins Handy (gleiche E-Mail, eigener Schluessel) bekommt die Liste, sobald der Rechner den Schluessel verpackt hat
	hSp, _ := SpeicherOeffnen(t.TempDir())
	h := NeueApp(hSp)
	als("b.stockey@schlueter-gabelstapler.de#handy")
	if m, _ := h.OnlineNeue(); len(m) != 0 {
		t.Fatalf("Handy ohne Schlüssel schon verbunden: %v", m)
	}
	als("b.stockey@schlueter-gabelstapler.de")
	if _, err := ich.OnlineAbgleich("c1"); err != nil {
		t.Fatal(err)
	}
	als("b.stockey@schlueter-gabelstapler.de#handy")
	if m, err := h.OnlineNeue(); err != nil || len(m) != 1 || anzahlGeraete(hSp.Alle()[0]) != anzahlGeraete(ichSp.Holen("c1")) {
		t.Fatalf("Handy: %v %v", err, m)
	}
	// Aenderung am Handy kommt am Rechner an, und der Rechner kann weiter entschluesseln
	hSp.mu.Lock()
	hl := hSp.Alle()[0]
	hz := hl.Register[0].Zeilen[0]
	hz.Werte[hl.Register[0].Spalte(spStunden)] = Wert{T: "s", V: "5555h"}
	hl.ZeitSetzen(hl.Register[0], hz, spStunden, Jetzt()+0.01)
	hSp.Speichern(hl)
	hSp.mu.Unlock()
	if _, err := h.OnlineAbgleich(hl.ID); err != nil {
		t.Fatal(err)
	}
	als("b.stockey@schlueter-gabelstapler.de")
	if _, err := ich.OnlineAbgleich("c1"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fmt.Sprint(ichSp.Holen("c1").Register[0].Wert(ichSp.Holen("c1").Register[0].Zeilen[0], spStunden)), "5555") {
		t.Error("Änderung vom Handy nicht am Rechner angekommen")
	}
	// fremder Kollege ohne Freigabe sieht nichts
	als("x.fremd@schlueter-gabelstapler.de")
	xSp, _ := SpeicherOeffnen(t.TempDir())
	if m, _ := NeueApp(xSp).OnlineNeue(); len(m) != 0 {
		t.Error("fremder sieht Liste")
	}
}
