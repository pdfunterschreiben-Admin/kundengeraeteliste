package main

import (
	"fmt"
	"strings"
	"time"
)

type AbgleichErgebnis struct {
	Geraete     int      `json:"geraete"` // aktualisierte Geraete
	Felder      int      `json:"felder"`
	Neu         int      `json:"neu"`
	Tabellen    int      `json:"tabellen"`
	Geloescht   int      `json:"geloescht,omitempty"`
	NeueSpalten []string `json:"neueSpalten,omitempty"` // beim Kollegen geloeschte Geraete, hier entfernt
	OhneSN      int      `json:"ohneSN,omitempty"`      // Geraete des Kollegen ohne Seriennummer (koennen nicht abgeglichen werden)
	Doppelt     int      `json:"doppelt,omitempty"`     // Geraete des Kollegen mit gleicher SN (+Typ) wie ein anderes seiner Geraete
	Probleme    []string `json:"probleme,omitempty"`    // z. B. fehlende Spalte, Register ohne Gegenstueck
}

func (e AbgleichErgebnis) Text() string {
	var t string
	if e.Geraete == 0 && e.Neu == 0 {
		t = "Empfangene Liste geprüft: keine Unterschiede zu deiner Liste."
	} else {
		t = fmt.Sprintf("Empfangene Liste übernommen: %d Gerät(e) aktualisiert (%d Feld(er) geändert), %d neue(s) Gerät(e) hinzugefügt. Details im Sync-Protokoll.", e.Geraete, e.Felder, e.Neu)
	}
	return t + e.Warnungen()
}

// Warnungen erklaert, warum Geraete des Kollegen nicht uebernommen werden konnten
func (e AbgleichErgebnis) Warnungen() string {
	t := ""
	if e.OhneSN > 0 {
		t += fmt.Sprintf("\n\nAchtung: %d Gerät(e) beim Kollegen haben keine Seriennummer und können nicht übertragen werden – bitte dort die Seriennummer eintragen.", e.OhneSN)
	}
	if e.Doppelt > 0 {
		t += fmt.Sprintf("\n\nAchtung: %d Gerät(e) beim Kollegen haben dieselbe Seriennummer und denselben Typ wie ein anderes seiner Geräte und wurden zusammengefasst – bitte dort die doppelten Einträge prüfen.", e.Doppelt)
	}
	for _, p := range e.Probleme {
		t += "\n\nAchtung: " + p
	}
	return t
}

func (e *AbgleichErgebnis) Add(o AbgleichErgebnis) {
	e.Geraete += o.Geraete
	e.Felder += o.Felder
	e.Neu += o.Neu
	e.Tabellen += o.Tabellen
	e.OhneSN += o.OhneSN
	e.Geloescht += o.Geloescht
	e.NeueSpalten = append(e.NeueSpalten, o.NeueSpalten...)
	e.Doppelt += o.Doppelt
	e.Probleme = append(e.Probleme, o.Probleme...)
}

// Eine einzelne Aenderung aus einer empfangenen Liste (fuer die Vorschau)
type Aenderung struct {
	ID          string `json:"id"`
	Von         string `json:"von"`
	Register    string `json:"register,omitempty"`
	Nummer      string `json:"nummer"`
	Typ         string `json:"typ"`
	SN          string `json:"sn"`
	Spalte      string `json:"spalte"`
	Alt         string `json:"alt"`
	Neu         string `json:"neu"`
	NeuesGeraet bool   `json:"neuesGeraet,omitempty"`
}

// Optionen fuer Vorschau und Auswahl beim Abgleich
type AbgleichOpt struct {
	Praefix   string          // macht die IDs je empfangener Liste eindeutig
	Abgelehnt map[string]bool // diese Aenderungen nicht uebernehmen
	Liste     []Aenderung     // Ausgabe: alle Aenderungen, die uebernommen wuerden
	// RegisterAnlegen: Register des Kollegen, die es hier nicht gibt, werden angelegt (Online-Abgleich)
	RegisterAnlegen bool
}

func (o *AbgleichOpt) id(tabelle, key, spalte string) string {
	return o.Praefix + tabelle + "|" + key + "|" + strings.ToUpper(spalte)
}

func protokollWert(spalte string, w Wert) string {
	if w.T == "d" {
		if t, err := time.Parse("2006-01-02", w.V); err == nil {
			return t.Format("02.01.2006")
		}
	}
	return Anzeige(spalte, w)
}

// Abgleich wie in den Excel-Makros:
//   - Geraete werden ueber die Seriennummer erkannt
//   - ein Feld wird nur uebernommen, wenn die empfangene Aenderung neuer ist;
//     ohne Zeitangabe wird nur ein leeres Feld gefuellt, nie etwas ueberschrieben
//   - neue Geraete werden unten angehaengt, geloeschte nicht uebertragen
func Abgleichen(l *Liste, ein *Liste, herkunft string, opts ...*AbgleichOpt) AbgleichErgebnis {
	var opt *AbgleichOpt
	if len(opts) > 0 {
		opt = opts[0]
	}
	var ges AbgleichErgebnis
	if l.Zeit == nil {
		l.Zeit = map[string]float64{}
	}
	paare := map[*Register]*Register{}
	for _, r := range l.Register {
		for _, q := range ein.Register {
			if q.Tabelle == r.Tabelle {
				paare[r] = q
			}
		}
	}
	if opt != nil && opt.RegisterAnlegen {
		for _, q := range ein.Register {
			da := false
			for _, x := range paare {
				if x == q {
					da = true
				}
			}
			if !da {
				for _, r := range l.Register {
					if paare[r] == nil && strings.EqualFold(r.Name, q.Name) {
						paare[r], da = q, true
						break
					}
				}
			}
			if !da {
				nr := &Register{Name: q.Name, Tabelle: q.Tabelle, Spalten: append([]string{}, q.Spalten...), Notiz: q.Notiz}
				l.Register = append(l.Register, nr)
				paare[nr] = q
			}
		}
	}
	if len(paare) == 0 && len(l.Register) > 0 && len(ein.Register) > 0 {
		paare[l.Register[0]] = ein.Register[0]
	}
	for _, r := range l.Register {
		q := paare[r]
		if q == nil {
			continue
		}
		ges.Add(tabelleAbgleichen(l, r, q, ein, herkunft, opt))
	}
	// Loeschmarken weitergeben (fuer Dritte)
	if len(ein.Geloescht) > 0 {
		if l.Geloescht == nil {
			l.Geloescht = map[string]float64{}
		}
		for k, t := range ein.Geloescht {
			if t > l.Geloescht[k] {
				l.Geloescht[k] = t
			}
		}
	}
	for _, q := range ein.Register {
		benutzt := false
		for _, x := range paare {
			if x == q {
				benutzt = true
			}
		}
		if !benutzt && anzahlZeilenMitSN(q) > 0 {
			ges.Probleme = append(ges.Probleme, fmt.Sprintf("Das Register „%s“ des Kollegen (%d Geräte) gibt es in deiner Liste nicht – diese Geräte wurden nicht übernommen. Lege das Register mit gleichem Namen an und synchronisiere erneut.", q.Name, anzahlZeilenMitSN(q)))
		}
	}
	return ges
}

func tabelleAbgleichen(l *Liste, lo *Register, src *Register, ein *Liste, herkunft string, opt *AbgleichOpt) AbgleichErgebnis {
	zIn := ein.Zeit
	var e AbgleichErgebnis
	e.Tabellen = 1
	if src.Spalte(spSN) >= 0 && lo.Spalte(spSN) >= 0 {
		// Spalten, die der Kollege zusaetzlich hat (z. B. „Softwareversion“), hier ergaenzen
		for _, sp := range src.Spalten {
			if strings.TrimSpace(sp) != "" && lo.Spalte(sp) < 0 && !IstFormelSpalte(sp) {
				lo.SpalteEinfuegen(sp, "")
				e.NeueSpalten = append(e.NeueSpalten, sp)
			}
		}
	}
	ziel := make([]int, len(src.Spalten))
	for j, s := range src.Spalten {
		ziel[j] = lo.Spalte(s)
	}
	if src.Spalte(spSN) < 0 || lo.Spalte(spSN) < 0 {
		e.Probleme = append(e.Probleme, fmt.Sprintf("Im Register „%s“ fehlt die Spalte „Seriennummer“ (bei dir oder beim Kollegen) – dieses Register konnte nicht abgeglichen werden.", lo.Name))
		return e
	}
	// doppelte Seriennummern (eigene oder empfangene Liste): dann zusaetzlich ueber den Typ erkennen
	doppelt := lo.DoppelteSN()
	for k := range src.DoppelteSN() {
		doppelt[k] = true
	}
	idx := map[string]*Zeile{}
	for _, z := range lo.Zeilen {
		k := lo.GeraeteSchluessel(z, doppelt)
		if k != "|" && idx[k] == nil {
			idx[k] = z
		}
	}
	pf := lo.Praefix()
	spText := func(s string) string {
		if lo.Tabelle == "Geraete" || lo.Tabelle == "" {
			return s
		}
		return lo.Name + ": " + s
	}
	jetzt := time.Now().Format("02.01.2006 15:04")
	// juengste Feldzeit je Geraet (lokal und beim Kollegen)
	maxZeit := func(zm map[string]float64) map[string]float64 {
		m := map[string]float64{}
		for k, t := range zm {
			if !strings.HasPrefix(k, pf) {
				continue
			}
			i := strings.LastIndex(k, "|")
			if i <= len(pf) {
				continue
			}
			b := k[len(pf):i]
			if t > m[b] {
				m[b] = t
			}
		}
		return m
	}
	lokMax, einMax := maxZeit(l.Zeit), maxZeit(zIn)
	// beim Kollegen geloeschte Geraete hier entfernen, wenn hier seitdem nichts daran geaendert wurde
	for gk, gt := range ein.Geloescht {
		if !strings.HasPrefix(gk, pf) || (pf == "" && strings.Contains(gk, ":")) {
			continue
		}
		key := gk[len(pf):]
		z := idx[key]
		if z == nil || gt <= lokMax[key] {
			continue
		}
		if opt != nil {
			id := opt.id(lo.Tabelle, key, "-")
			if opt.Abgelehnt[id] {
				continue
			}
			opt.Liste = append(opt.Liste, Aenderung{ID: id, Von: herkunft, Register: lo.Name, Nummer: lo.Wert(z, spNummer).Text(),
				Typ: lo.Wert(z, "Typ").Text(), SN: lo.Wert(z, spSN).Text(), Spalte: "(Gerät gelöscht)"})
		}
		for i, x := range lo.Zeilen {
			if x == z {
				lo.Zeilen = append(lo.Zeilen[:i], lo.Zeilen[i+1:]...)
				break
			}
		}
		delete(idx, key)
		l.Protokoll = append(l.Protokoll, ProtokollEintrag{Zeit: jetzt, Von: herkunft, Nummer: lo.Wert(z, spNummer).Text(),
			SN: lo.Wert(z, spSN).Text(), Typ: lo.Wert(z, "Typ").Text(), Spalte: spText("(Gerät gelöscht)")})
		e.Geloescht++
	}
	gesehen := map[string]bool{}
	for _, sz := range src.Zeilen {
		key := src.GeraeteSchluessel(sz, doppelt)
		if key == "|" {
			if !zeileLeer(src, sz) {
				e.OhneSN++
			}
			continue
		}
		if gesehen[key] {
			e.Doppelt++
		}
		gesehen[key] = true
		if z := idx[key]; z != nil {
			geaendert := false
			for j, k := range ziel {
				if k < 0 || IstFormelSpalte(lo.Spalten[k]) || j >= len(sz.Werte) {
					continue
				}
				for len(z.Werte) < len(lo.Spalten) {
					z.Werte = append(z.Werte, Wert{})
				}
				v := sz.Werte[j]
				alt := z.Werte[k]
				kc := pf + key + "|" + strings.ToUpper(lo.Spalten[k])
				tLoc := l.Zeit[kc]
				tIn := zIn[kc]
				if alt.Text() != v.Text() {
					if (tIn > 0 && tIn > tLoc) || (tIn == 0 && strings.TrimSpace(alt.Text()) == "" && strings.TrimSpace(v.Text()) != "") {
						if opt != nil {
							id := opt.id(lo.Tabelle, key, lo.Spalten[k])
							if opt.Abgelehnt[id] {
								// abgelehnt: eigener Wert bleibt und gilt ab jetzt als der neuere
								if tIn > 0 {
									l.Zeit[kc] = tIn + 1.0/1440
								}
								continue
							}
							opt.Liste = append(opt.Liste, Aenderung{ID: id, Von: herkunft, Register: lo.Name,
								Nummer: lo.Wert(z, spNummer).Text(), Typ: lo.Wert(z, "Typ").Text(), SN: lo.Wert(z, spSN).Text(),
								Spalte: lo.Spalten[k], Alt: protokollWert(lo.Spalten[k], alt), Neu: protokollWert(lo.Spalten[k], v)})
						}
						z.Werte[k] = v
						if tIn > 0 {
							l.Zeit[kc] = tIn
						}
						l.Protokoll = append(l.Protokoll, ProtokollEintrag{Zeit: jetzt, Von: herkunft,
							Nummer: lo.Wert(z, spNummer).Text(), SN: lo.Wert(z, spSN).Text(), Typ: lo.Wert(z, "Typ").Text(), Spalte: spText(lo.Spalten[k]),
							Alt: protokollWert(lo.Spalten[k], alt), Neu: protokollWert(lo.Spalten[k], v)})
						e.Felder++
						geaendert = true
					}
				} else if tIn > tLoc {
					l.Zeit[kc] = tIn
				}
			}
			// Kommentare vom Kollegen ergaenzen (eigene bleiben)
			for sp, txt := range sz.Notizen {
				if lo.Spalte(sp) >= 0 && (z.Notizen == nil || z.Notizen[sp] == "") {
					if z.Notizen == nil {
						z.Notizen = map[string]string{}
					}
					z.Notizen[sp] = txt
				}
			}
			if geaendert {
				e.Geraete++
			}
		} else {
			if gt, ok := l.Geloescht[pf+key]; ok && gt >= einMax[key] {
				continue // hier geloescht, beim Kollegen seitdem nicht geaendert
			}
			var nid string
			if opt != nil {
				nid = opt.id(lo.Tabelle, key, "*")
				if opt.Abgelehnt[nid] {
					continue
				}
			}
			z := &Zeile{ID: NeueID() + key, Werte: make([]Wert, len(lo.Spalten))}
			for j, k := range ziel {
				if k < 0 || IstFormelSpalte(lo.Spalten[k]) || j >= len(sz.Werte) {
					continue
				}
				z.Werte[k] = sz.Werte[j]
				kc := pf + key + "|" + strings.ToUpper(lo.Spalten[k])
				if t, ok := zIn[kc]; ok {
					l.Zeit[kc] = t
				}
			}
			for sp, txt := range sz.Notizen {
				if lo.Spalte(sp) >= 0 {
					if z.Notizen == nil {
						z.Notizen = map[string]string{}
					}
					z.Notizen[sp] = txt
				}
			}
			lo.Zeilen = append(lo.Zeilen, z)
			idx[key] = z
			if opt != nil {
				opt.Liste = append(opt.Liste, Aenderung{ID: nid, Von: herkunft, Register: lo.Name, NeuesGeraet: true,
					Nummer: lo.Wert(z, spNummer).Text(), Typ: lo.Wert(z, "Typ").Text(), SN: lo.Wert(z, spSN).Text(), Spalte: "(neues Gerät)"})
			}
			l.Protokoll = append(l.Protokoll, ProtokollEintrag{Zeit: jetzt, Von: herkunft,
				Nummer: lo.Wert(z, spNummer).Text(), SN: lo.Wert(z, spSN).Text(), Typ: lo.Wert(z, "Typ").Text(), Spalte: spText("(neues Gerät)")})
			e.Neu++
		}
	}
	return e
}

func zeileLeer(r *Register, z *Zeile) bool {
	for i, w := range z.Werte {
		if i < len(r.Spalten) && !IstFormelSpalte(r.Spalten[i]) && strings.TrimSpace(w.Text()) != "" {
			return false
		}
	}
	return true
}

func anzahlZeilenMitSN(r *Register) int {
	n := 0
	for _, z := range r.Zeilen {
		if !r.Wert(z, spSN).Leer() {
			n++
		}
	}
	return n
}
