package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Reports dürfen nur dem richtigen Gerät zugeordnet werden (Claas: doppelte Seriennummer, fremde Nummern im Inhalt)
func TestReportsRichtigesGeraet(t *testing.T) {
	d := t.TempDir()
	schreib := func(name, inhalt string) {
		if err := os.WriteFile(filepath.Join(d, name), []byte(inhalt), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// gleiche SN 10846 bei zwei Typen
	schreib("TruckReport_10846_9FB20T.txt", "TruckCom\n")
	// Report eines anderen Geräts, in dem zufällig 15319 vorkommt
	schreib("Report_2026-12-01.txt", "TruckCom Report\nSerial No.: 9FBE16T-10460\nHours: 15319\n")
	// Report von Gerät 014 (8FBMT50 / 15319)
	schreib("Report_2026-12-02.txt", "TruckCom Report\nSerial No.: 8FBMT50-15319\nHours: 812\n")
	// Gerät, das nicht in der Liste ist, nennt eine Nummer der Liste nur nebenbei
	schreib("Report_fremd.txt", "Serial No.: 9FBE20T-99999\nAkku 10842 getauscht\n")
	// alter Weg: nur die SN im Dateinamen, kein Typ, keine eigene Angabe
	schreib("Claas 10301.pdf.txt", "keine Angaben\n")

	zeile := func(id, nr, typ, sn string) *Zeile {
		return &Zeile{ID: id, Werte: []Wert{{T: "s", V: nr}, {T: "s", V: typ}, {T: "s", V: sn}}}
	}
	l := &Liste{Register: []*Register{{Name: "Geräteliste", Spalten: []string{"Nummer", "Typ", "Seriennummer"}, Zeilen: []*Zeile{
		zeile("a", "40100-85681", "9FBE20T", "10846"),
		zeile("b", "40100-85686", "9FB20T", "10846"),
		zeile("c", "014", "8FBMT50", "15319"),
		zeile("d", "40100-86874", "9FBE16T", "10460"),
		zeile("e", "40100-85682", "9FBE20T", "10842"),
		zeile("f", "40100-86151", "9FBE16T", "10301"),
	}}}}
	r, err := ReportsSuchen(l, d)
	if err != nil {
		t.Fatal(err)
	}
	zu := map[string][]string{}
	for _, x := range r {
		for _, g := range x.Geraete {
			zu[x.Name] = append(zu[x.Name], g.Nummer)
		}
	}
	erwartet := map[string]string{
		"TruckReport_10846_9FB20T.txt": "40100-85686",
		"Report_2026-12-01.txt":        "40100-86874",
		"Report_2026-12-02.txt":        "014",
		"Claas 10301.pdf.txt":          "40100-86151",
	}
	for name, nr := range erwartet {
		if len(zu[name]) != 1 || zu[name][0] != nr {
			t.Errorf("%s: %v, erwartet %s", name, zu[name], nr)
		}
	}
	if len(zu["Report_fremd.txt"]) != 0 {
		t.Errorf("fremder Report zugeordnet: %v", zu["Report_fremd.txt"])
	}
}
