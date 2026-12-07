package main

import (
	"os"
	"testing"
)

func TestFremdXlsx(t *testing.T) {
	b, err := os.ReadFile("testdata/fremd_muster.xlsx")
	if err != nil {
		t.Skip("keine Testdatei")
	}
	m, err := MappeLesen(b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ListeAusMappe(m); err == nil {
		t.Fatal("fremde Liste wurde als Geraeteliste erkannt")
	}
	v := FremdAnalysieren(m, "fremd_muster.xlsx")
	if len(v.Blaetter) != 2 || v.Titel != "Staplerübersicht Muster GmbH" {
		t.Fatalf("Blätter %d, Titel %q", len(v.Blaetter), v.Titel)
	}
	b1 := v.Blaetter[0]
	if b1.Kopfzeile != 4 || b1.Geraete != 3 || !b1.Aktiv {
		t.Fatalf("%+v", b1)
	}
	want := map[string]string{"Lfd. Nr.": "Nummer", "Hersteller": "Hersteller", "Modell": "Typ", "Fabrik-Nr.": "Seriennummer", "Baujahr": "Baujahr",
		"letzte UVV-Prüfung": "Letzte UVV", "Std.-Zähler": "Betriebsstunden", "Bemerkung": "Vermerk", "Kostenstelle": "Bereich"}
	for _, s := range b1.Spalten {
		if want[s.Name] != s.Ziel {
			t.Errorf("%q -> %q, erwartet %q", s.Name, s.Ziel, want[s.Name])
		}
	}
	l, err := FremdUmwandeln(m, v)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Register) != 2 || anzahlGeraete(l) != 4 {
		t.Fatalf("%d Register, %d Geräte", len(l.Register), anzahlGeraete(l))
	}
	r := l.Register[0]
	chk := func(z int, sp, v string) {
		if g := r.Wert(r.Zeilen[z], sp); g.V != v {
			t.Errorf("Zeile %d %s = %+v, erwartet %s", z, sp, g, v)
		}
	}
	chk(0, "Letzte UVV", "2026-03-14")
	chk(1, "Letzte UVV", "2025-05-01")
	chk(2, "Letzte UVV", "2026-06-01")
	chk(0, "Betriebsstunden", "12345")
	chk(1, "Seriennummer", "6905790")
	chk(0, "Typ", "H25D")
	// gemerkte Zuordnung
	v2 := FremdAnalysieren(m, "x.xlsx")
	v2.Blaetter[0].Spalten[0].Ziel = ""
	vor := map[string]map[string]string{fremdSignatur(v.Blaetter[0]): {normKopf("Lfd. Nr."): "+"}}
	v2.VorlagenAnwenden(vor)
	if v2.Blaetter[0].Spalten[0].Ziel != "+" || !v2.Bekannt {
		t.Error("Vorlage nicht angewendet")
	}
}

func TestFremdCSV(t *testing.T) {
	b, err := os.ReadFile("testdata/fremd.csv")
	if err != nil {
		t.Skip()
	}
	m, err := CSVLesen(b, "fremd.csv")
	if err != nil {
		t.Fatal(err)
	}
	v := FremdAnalysieren(m, "fremd.csv")
	if len(v.Blaetter) != 1 {
		t.Fatal("kein Blatt")
	}
	for _, s := range v.Blaetter[0].Spalten {
		t.Logf("%s -> %s %v", s.Name, s.Ziel, s.Beispiele)
	}
	l, err := FremdUmwandeln(m, v)
	if err != nil {
		t.Fatal(err)
	}
	r := l.Register[0]
	if anzahlGeraete(l) != 2 || r.Wert(r.Zeilen[0], "Letzte UVV").V != "2026-03-01" || r.Wert(r.Zeilen[1], "Letzte UVV").V != "2025-08-15" || r.Wert(r.Zeilen[0], "Nummer").V != "12" {
		t.Errorf("%+v", r.Zeilen[0].Werte)
	}
}

func TestFremdExportRundlauf(t *testing.T) {
	b, err := os.ReadFile("testdata/fremd_muster.xlsx")
	if err != nil {
		t.Skip()
	}
	m, _ := MappeLesen(b)
	l, err := FremdUmwandeln(m, FremdAnalysieren(m, "fremd_muster.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	x, err := ListeAlsXlsx(l, true)
	if err != nil {
		t.Fatal(err)
	}
	m2, err := MappeLesen(x)
	if err != nil {
		t.Fatal(err)
	}
	l2, err := ListeAusMappe(m2)
	if err != nil {
		t.Fatal(err)
	}
	if anzahlGeraete(l2) != anzahlGeraete(l) || len(l2.Register) != 2 || l2.Register[0].Spalte("Baujahr") < 0 {
		t.Errorf("Rundlauf: %d Geräte, %d Register, Spalten %v", anzahlGeraete(l2), len(l2.Register), l2.Register[0].Spalten)
	}
}
