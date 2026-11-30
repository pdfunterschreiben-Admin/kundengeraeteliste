//go:build !windows

package main

import (
	"strings"
	"testing"
	"time"
)

func TestWeitergabe(t *testing.T) {
	testPostfach = make([]struct {
		Mail
		daten map[string][]byte
	}, 0)
	defer func() { testPostfach = nil }()

	ich, _ := SpeicherOeffnen(t.TempDir())
	a := NeueApp(ich)
	l := claas(t)
	l.ID = "claas1"
	ich.mu.Lock()
	ich.Speichern(l)
	ich.mu.Unlock()
	if _, err := a.Weitergeben("claas1", "j.kollege@schlueter-gabelstapler.de", "Bitte übernehmen", true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ich.Holen("claas1").Empfaenger, "j.kollege@") {
		t.Errorf("Adresse nicht gemerkt: %q", ich.Holen("claas1").Empfaenger)
	}

	kol, _ := SpeicherOeffnen(t.TempDir())
	b := NeueApp(kol)
	ang, err := b.Weitergaben()
	if err != nil || len(ang) != 1 {
		t.Fatalf("%v %d", err, len(ang))
	}
	if ang[0].Geraete != anzahlGeraete(l) || ang[0].Vorhanden != "" {
		t.Errorf("%+v", ang[0])
	}
	if _, err := b.AngebotAnnehmen(ang[0].Schluessel); err != nil {
		t.Fatal(err)
	}
	alle := kol.Alle()
	if len(alle) != 1 || anzahlGeraete(alle[0]) != anzahlGeraete(l) || alle[0].ListenID != l.ListenID || alle[0].BetreffText() != l.BetreffText() {
		t.Fatalf("übernommen: %d Listen", len(alle))
	}
	if !strings.Contains(alle[0].Empfaenger, "t.kollege@") {
		t.Errorf("Absender nicht als Abgleich-Partner: %q", alle[0].Empfaenger)
	}
	// erledigt: wird nicht erneut angeboten
	if ang2, _ := b.Weitergaben(); len(ang2) != 0 {
		t.Errorf("erneut angeboten")
	}
	// zweite Weitergabe derselben Liste: wird als vorhanden erkannt und abgeglichen
	time.Sleep(50 * time.Millisecond)
	a.Weitergeben("claas1", "j.kollege@schlueter-gabelstapler.de", "", false)
	ang3, _ := b.Weitergaben()
	if len(ang3) != 1 || ang3[0].Vorhanden != alle[0].ID {
		t.Fatalf("%+v", ang3)
	}
	if _, err := b.AngebotAnnehmen(ang3[0].Schluessel); err != nil || len(kol.Alle()) != 1 {
		t.Fatalf("%v %d", err, len(kol.Alle()))
	}
}
