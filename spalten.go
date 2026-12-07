package main

import (
	"errors"
	"strings"
)

// Spalten, an denen Programmlogik haengt: nicht umbenennen/loeschen
var festeSpalten = []string{spNummer, "Typ", spSN, spWartung, spLetzteUVV, spNaechste, spStunden}

func istFesteSpalte(s string) bool {
	for _, f := range festeSpalten {
		if gleich(f, s) {
			return true
		}
	}
	return false
}

// SpalteEinfuegen fuegt eine leere Spalte hinter 'nach' ein (leer = vor „Vermerk“ bzw. am Ende).
func (r *Register) SpalteEinfuegen(name, nach string) {
	if r.Spalte(name) >= 0 {
		return
	}
	pos := len(r.Spalten)
	if nach != "" {
		if i := r.Spalte(nach); i >= 0 {
			pos = i + 1
		}
	} else if i := r.Spalte("Vermerk"); i >= 0 {
		pos = i
	}
	r.Spalten = append(r.Spalten[:pos], append([]string{name}, r.Spalten[pos:]...)...)
	for _, z := range r.Zeilen {
		for len(z.Werte) < pos {
			z.Werte = append(z.Werte, Wert{})
		}
		z.Werte = append(z.Werte[:pos], append([]Wert{{}}, z.Werte[pos:]...)...)
	}
}

func (l *Liste) SpalteUmbenennen(r *Register, alt, neu string) error {
	i := r.Spalte(alt)
	if i < 0 {
		return errors.New("Spalte nicht gefunden")
	}
	if istFesteSpalte(alt) {
		return errors.New("„" + alt + "“ wird vom Programm gebraucht und kann nicht umbenannt werden.")
	}
	if r.Spalte(neu) >= 0 {
		return errors.New("Eine Spalte „" + neu + "“ gibt es schon.")
	}
	r.Spalten[i] = neu
	// Zeitstempel und Kommentare mitnehmen
	suffix := "|" + strings.ToUpper(alt)
	for k, t := range l.Zeit {
		if strings.HasPrefix(k, r.Praefix()) && strings.HasSuffix(k, suffix) {
			delete(l.Zeit, k)
			l.Zeit[strings.TrimSuffix(k, suffix)+"|"+strings.ToUpper(neu)] = t
		}
	}
	for _, z := range r.Zeilen {
		if n, ok := z.Notizen[alt]; ok {
			delete(z.Notizen, alt)
			z.Notizen[neu] = n
		}
	}
	return nil
}

func (l *Liste) SpalteLoeschen(r *Register, name string) error {
	i := r.Spalte(name)
	if i < 0 {
		return errors.New("Spalte nicht gefunden")
	}
	if istFesteSpalte(name) {
		return errors.New("„" + name + "“ wird vom Programm gebraucht und kann nicht gelöscht werden.")
	}
	r.Spalten = append(r.Spalten[:i], r.Spalten[i+1:]...)
	for _, z := range r.Zeilen {
		if i < len(z.Werte) {
			z.Werte = append(z.Werte[:i], z.Werte[i+1:]...)
		}
		delete(z.Notizen, name)
	}
	suffix := "|" + strings.ToUpper(name)
	for k := range l.Zeit {
		if strings.HasPrefix(k, r.Praefix()) && strings.HasSuffix(k, suffix) {
			delete(l.Zeit, k)
		}
	}
	return nil
}
