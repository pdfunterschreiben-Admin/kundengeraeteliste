package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAnmeldung(t *testing.T) {
	var code, gesperrt = "123456", false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var d map[string]any
		json.NewDecoder(r.Body).Decode(&d)
		switch d["aktion"] {
		case "registrieren":
			if d["email"] != "m.muster@schlueter-gabelstapler.de" {
				json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "Nur E-Mail-Adressen von schlueter-gabelstapler.de sind erlaubt."})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"ok": true})
		case "bestaetigen":
			if d["code"] != code {
				json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "Der Code stimmt nicht."})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "bestaetigt": true})
		case "start":
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "bekannt": true, "bestaetigt": true, "gesperrt": gesperrt})
		}
	}))
	defer srv.Close()
	t.Setenv("KGL_SERVER", srv.URL)
	t.Setenv("KGL_DATEN", t.TempDir())
	sp, _ := SpeicherOeffnen(t.TempDir())
	a := NeueApp(sp)
	if !AnmeldungNoetig() {
		t.Fatal("Anmeldung sollte nötig sein")
	}
	if err := a.Registrieren("Max", "m.muster@schlueter-gabelstapler.de"); err == nil {
		t.Error("Name ohne Nachname akzeptiert")
	}
	if err := a.Registrieren("Max Muster", "m.müster@schlueter-gabelstapler.de"); err == nil {
		t.Error("Umlaut akzeptiert")
	}
	if err := a.Registrieren("Max Muster", "m.muster@schlueter-gabelstapler.de"); err != nil {
		t.Fatal(err)
	}
	if err := a.Bestaetigen("000000"); err == nil {
		t.Error("falscher Code akzeptiert")
	}
	if err := a.Bestaetigen("123456"); err != nil {
		t.Fatal(err)
	}
	if AnmeldungNoetig() {
		t.Error("nach Bestätigung noch nötig")
	}
	n, err := onlineAnmeldung()
	if err != nil || n.Mail != "m.muster@schlueter-gabelstapler.de" || n.Name != "Max Muster" || len(n.ID) < 16 {
		t.Errorf("%+v %v", n, err)
	}
	gesperrt = true
	a.StartPruefen()
	if !AnmeldungNoetig() {
		t.Error("gesperrt, aber Programm frei")
	}
}
