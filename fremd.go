package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Import fremder Excel-/CSV-Listen: Kopfzeile finden, Spalten zuordnen, in eine Geraeteliste umwandeln.

type FremdSpalte struct {
	Index     int      `json:"index"` // Spalte im Blatt (1-basiert)
	Name      string   `json:"name"`
	Beispiele []string `json:"beispiele"`
	Ziel      string   `json:"ziel"` // Spalte im Programm, "" = weglassen, "+" = als eigene Spalte uebernehmen
}

type FremdBlatt struct {
	Blatt     string        `json:"blatt"`
	Kopfzeile int           `json:"kopfzeile"`
	Geraete   int           `json:"geraete"`
	Aktiv     bool          `json:"aktiv"`
	Register  string        `json:"register"`
	Spalten   []FremdSpalte `json:"spalten"`
}

type FremdVorschlag struct {
	Token    string       `json:"token"`
	Datei    string       `json:"datei"`
	Titel    string       `json:"titel"`
	Blaetter []FremdBlatt `json:"blaetter"`
	Bekannt  bool         `json:"bekannt"` // Zuordnung von einer frueheren Liste gleichen Aufbaus uebernommen
}

// Ziele, die in der Auswahl angeboten werden (in dieser Reihenfolge in der neuen Liste)
var FremdZiele = []string{"Nummer", "Typ", "Seriennummer", "Hersteller", "Baujahr", "Kunde", "Bereich", "Anbaugerät", "Wartung", "Letzte UVV", "Nächste UVV", "Betriebsstunden", "Info durchgeführte Arbeiten", "Vermerk"}

var fremdSynonyme = map[string][]string{
	"Seriennummer":                {"seriennummer", "seriennr", "serien", "sn", "snr", "sno", "serialnumber", "serialno", "serial", "fabriknummer", "fabriknr", "fabrnr", "fgnr", "fahrgestellnummer", "fahrgestellnr", "maschinennummer", "maschinennr", "maschnr", "herstellernummer", "seriennrfabriknr"},
	"Nummer":                      {"nr", "nummer", "lfdnr", "lfd", "pos", "position", "internenr", "internenummer", "inventarnummer", "inventarnr", "invnr", "inventar", "geraetenr", "geraetenummer", "fahrzeugnr", "fahrzeugnummer", "fznr", "staplernr", "staplernummer", "kundennr", "kundennummer", "kennung", "kennzeichen", "id"},
	"Typ":                         {"typ", "type", "modell", "model", "geraetetyp", "fahrzeugtyp", "staplertyp", "baureihe", "bezeichnung", "geraet", "fahrzeug", "typbezeichnung"},
	"Hersteller":                  {"hersteller", "marke", "fabrikat", "make", "brand"},
	"Baujahr":                     {"baujahr", "bj", "bauj", "jahr", "year", "erstzulassung"},
	"Kunde":                       {"kunde", "kundenname", "firma", "customer"},
	"Bereich":                     {"bereich", "abteilung", "halle", "kostenstelle", "einsatzort", "standort", "ort", "lager"},
	"Anbaugerät":                  {"anbaugeraet", "anbaugeraete", "anbau", "zusatzgeraet"},
	"Wartung":                     {"wartung", "letztewartung", "wartungsdatum", "inspektion", "letzteinspektion", "service", "letzterservice"},
	"Letzte UVV":                  {"uvv", "letzteuvv", "uvvdatum", "uvvpruefung", "letzteuvvpruefung", "pruefung", "letztepruefung", "pruefdatum", "dguv", "dguvv68", "sachkundigenpruefung", "fem", "fem4004", "pruefungam", "geprueftam"},
	"Nächste UVV":                 {"naechsteuvv", "naechstepruefung", "faellig", "faelligam", "uvvfaellig", "naechstepruefungam", "pruefungfaellig"},
	"Betriebsstunden":             {"betriebsstunden", "bstd", "std", "stunden", "bh", "betriebsstd", "stundenstand", "zaehlerstand", "hours", "stundenzaehler", "betriebsstundenstand", "stdzaehler", "stdstand", "hzaehler", "betrstd"},
	"Info durchgeführte Arbeiten": {"info", "arbeiten", "durchgefuehrtearbeiten", "taetigkeit", "taetigkeiten", "infodurchgefuehrtearbeiten", "letztearbeiten"},
	"Vermerk":                     {"vermerk", "bemerkung", "bemerkungen", "notiz", "notizen", "hinweis", "hinweise", "kommentar", "anmerkung", "anmerkungen", "sonstiges"},
}

func normKopf(s string) string {
	r := strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "Ä", "ae", "Ö", "oe", "Ü", "ue")
	s = strings.ToLower(r.Replace(s))
	var b strings.Builder
	for _, c := range s {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// zielFuer: passende Programm-Spalte zu einer Ueberschrift ("" wenn unbekannt)
func zielFuer(kopf string) (string, int) {
	n := normKopf(kopf)
	if n == "" {
		return "", 0
	}
	bestZiel, best := "", 0
	for ziel, syn := range fremdSynonyme {
		for _, s := range syn {
			p := 0
			switch {
			case n == s:
				p = 100
			case len(s) >= 4 && strings.HasPrefix(n, s):
				p = 60
			case len(s) >= 5 && strings.Contains(n, s):
				p = 40
			}
			if p > best {
				bestZiel, best = ziel, p
			}
		}
	}
	return bestZiel, best
}

func zellText(c *xZelle) string {
	w := c.Wert
	switch w.T {
	case "":
		return ""
	case "d":
		if t, err := time.Parse("2006-01-02", w.V); err == nil {
			return t.Format("02.01.2006")
		}
	}
	return strings.TrimSpace(w.V)
}

func maxSpalte(b *xBlatt) int {
	m := 0
	for k := range b.Zellen {
		if k[1] > m {
			m = k[1]
		}
	}
	if m > 80 {
		m = 80
	}
	return m
}

// FremdAnalysieren findet in jedem Blatt die Kopfzeile und schlaegt eine Zuordnung vor.
func FremdAnalysieren(m *xMappe, datei string) *FremdVorschlag {
	v := &FremdVorschlag{Datei: datei, Titel: titelAusDatei(datei)}
	for _, b := range m.Blaetter {
		if b.Versteckt {
			continue
		}
		mc := maxSpalte(b)
		if mc == 0 {
			continue
		}
		besteZeile, besteWertung := 0, 0
		for r := 1; r <= b.MaxZeile && r <= 40; r++ {
			texte, treffer := 0, 0
			for c := 1; c <= mc; c++ {
				z := b.Zelle(r, c)
				if z.Wert.T != "s" || strings.TrimSpace(z.Wert.V) == "" || len(z.Wert.V) > 60 {
					continue
				}
				texte++
				if _, p := zielFuer(z.Wert.V); p >= 60 {
					treffer++
				}
			}
			wertung := treffer*10 + texte
			if texte >= 2 && (treffer >= 1 || texte >= 3) && wertung > besteWertung {
				besteZeile, besteWertung = r, wertung
			}
		}
		if besteZeile == 0 {
			continue
		}
		fb := FremdBlatt{Blatt: b.Name, Kopfzeile: besteZeile, Register: b.Name}
		// Datenzeilen zaehlen (Ende nach 10 leeren Zeilen)
		leer := 0
		for r := besteZeile + 1; r <= b.MaxZeile && leer < 10; r++ {
			hat := false
			for c := 1; c <= mc; c++ {
				if zellText(b.Zelle(r, c)) != "" {
					hat = true
					break
				}
			}
			if hat {
				fb.Geraete++
				leer = 0
			} else {
				leer++
			}
		}
		vergeben := map[string]int{} // Ziel -> Punkte
		for c := 1; c <= mc; c++ {
			kopf := zellText(b.Zelle(besteZeile, c))
			bsp := []string{}
			for r := besteZeile + 1; r <= b.MaxZeile && len(bsp) < 3 && r <= besteZeile+200; r++ {
				if t := zellText(b.Zelle(r, c)); t != "" {
					bsp = append(bsp, t)
				}
			}
			if kopf == "" && len(bsp) == 0 {
				continue
			}
			if kopf == "" {
				kopf = "Spalte " + spaltenBuchstabe(c)
			}
			fs := FremdSpalte{Index: c, Name: kopf, Beispiele: bsp}
			if z, p := zielFuer(kopf); p >= 40 && p > vergeben[z] {
				// besser passende Spalte gewinnt das Ziel
				for i := range fb.Spalten {
					if fb.Spalten[i].Ziel == z {
						fb.Spalten[i].Ziel = "+"
					}
				}
				fs.Ziel, vergeben[z] = z, p
			} else {
				fs.Ziel = "+"
			}
			fb.Spalten = append(fb.Spalten, fs)
		}
		hatSN := false
		for _, s := range fb.Spalten {
			if s.Ziel == "Seriennummer" {
				hatSN = true
			}
		}
		fb.Aktiv = fb.Geraete > 0 && (hatSN || len(v.Blaetter) == 0)
		v.Blaetter = append(v.Blaetter, fb)
	}
	// Titel: Text ueber der Kopfzeile des ersten Blatts, sonst Dateiname
	if len(v.Blaetter) > 0 {
		for _, b := range m.Blaetter {
			if b.Name != v.Blaetter[0].Blatt {
				continue
			}
			for r := 1; r < v.Blaetter[0].Kopfzeile; r++ {
				for c := 1; c <= 6; c++ {
					if t := zellText(b.Zelle(r, c)); len(t) >= 4 && len(t) <= 80 && b.Zelle(r, c).Wert.T == "s" {
						v.Titel = t
						r, c = 1<<30, 99
					}
				}
			}
		}
	}
	return v
}

func titelAusDatei(datei string) string {
	t := strings.TrimSuffix(filepath.Base(datei), filepath.Ext(datei))
	t = strings.NewReplacer("_", " ", "-", " ").Replace(t)
	return strings.TrimSpace(t)
}

func spaltenBuchstabe(c int) string {
	s := ""
	for c > 0 {
		c--
		s = string(rune('A'+c%26)) + s
		c /= 26
	}
	return s
}

// Signatur des Aufbaus (fuer gemerkte Zuordnungen)
func fremdSignatur(fb FremdBlatt) string {
	var k []string
	for _, s := range fb.Spalten {
		k = append(k, normKopf(s.Name))
	}
	return strings.Join(k, "|")
}

// Anwenden gemerkter Zuordnungen
func (v *FremdVorschlag) VorlagenAnwenden(vorlagen map[string]map[string]string) {
	for i := range v.Blaetter {
		zu := vorlagen[fremdSignatur(v.Blaetter[i])]
		if zu == nil {
			continue
		}
		for j := range v.Blaetter[i].Spalten {
			if z, ok := zu[normKopf(v.Blaetter[i].Spalten[j].Name)]; ok {
				v.Blaetter[i].Spalten[j].Ziel = z
			}
		}
		v.Bekannt = true
	}
}

var reJahrZahl = regexp.MustCompile(`^(19|20)\d\d$`)

// Wert fuer eine Ziel-Spalte umwandeln
func fremdWert(ziel string, w Wert) Wert {
	if w.Leer() {
		return Wert{}
	}
	if IstDatumSpalte(ziel) {
		switch w.T {
		case "d":
			return w
		case "n":
			if f, err := strconv.ParseFloat(w.V, 64); err == nil && f > 20000 && f < 80000 {
				return Wert{T: "d", V: VonSerial(math.Floor(f)).Format("2006-01-02")}
			}
			if reJahrZahl.MatchString(w.V) {
				y, _ := strconv.Atoi(w.V)
				return Wert{T: "d", V: fmt.Sprintf("%04d-01-01", y)}
			}
		case "s":
			if d, ok := DatumDeuten(w.V); ok {
				return d
			}
			if d, ok := monatTextDeuten(w.V); ok {
				return d
			}
		}
		return Wert{T: "s", V: strings.TrimSpace(w.V)}
	}
	if w.T == "d" {
		if t, err := time.Parse("2006-01-02", w.V); err == nil {
			return Wert{T: "s", V: t.Format("02.01.2006")}
		}
	}
	if w.T == "s" {
		return EingabeDeuten(ziel, w.V)
	}
	return w
}

var monate = map[string]int{"jan": 1, "feb": 2, "mär": 3, "mrz": 3, "mar": 3, "apr": 4, "mai": 5, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "okt": 10, "oct": 10, "nov": 11, "dez": 12, "dec": 12}
var reMonatText = regexp.MustCompile(`(?i)^([a-zäöü]{3})[a-zäöü]*\.?\s*[/\-.]?\s*(\d{2}|\d{4})$`)

func monatTextDeuten(s string) (Wert, bool) {
	m := reMonatText.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return Wert{}, false
	}
	mo, ok := monate[strings.ToLower(m[1])]
	if !ok {
		return Wert{}, false
	}
	return datumWert(jahr(m[2]), mo, 1)
}

// FremdUmwandeln baut aus der Mappe und der (bestaetigten) Zuordnung eine Geraeteliste.
func FremdUmwandeln(m *xMappe, v *FremdVorschlag) (*Liste, error) {
	l := &Liste{Titel: strings.TrimSpace(v.Titel), Zeit: map[string]float64{}, Quelle: v.Datei}
	if l.Titel == "" {
		l.Titel = titelAusDatei(v.Datei)
	}
	blaetter := map[string]*xBlatt{}
	for _, b := range m.Blaetter {
		blaetter[b.Name] = b
	}
	namen := map[string]bool{}
	for _, fb := range v.Blaetter {
		if !fb.Aktiv {
			continue
		}
		b := blaetter[fb.Blatt]
		if b == nil {
			continue
		}
		// Spalten der neuen Liste: Standard + zugeordnete Zusatzspalten + eigene Spalten
		genutzt := map[string]bool{}
		for _, s := range fb.Spalten {
			genutzt[s.Ziel] = true
		}
		var spalten []string
		for _, z := range FremdZiele {
			if contains(SpaltenStandard, z) || genutzt[z] {
				spalten = append(spalten, z)
			}
		}
		for _, s := range fb.Spalten {
			if s.Ziel == "+" {
				n, i := s.Name, 2
				for containsFold(spalten, n) {
					n = fmt.Sprintf("%s (%d)", s.Name, i)
					i++
				}
				spalten = append(spalten, n)
			}
		}
		name := strings.TrimSpace(fb.Register)
		if name == "" {
			name = fb.Blatt
		}
		for i := 2; namen[strings.ToLower(name)]; i++ {
			name = fmt.Sprintf("%s (%d)", strings.TrimSpace(fb.Register), i)
		}
		namen[strings.ToLower(name)] = true
		reg := &Register{Name: name, Spalten: spalten}
		eigeneIdx := map[int]int{}
		{
			k := 0
			for _, s := range fb.Spalten {
				if s.Ziel == "+" {
					eigeneIdx[s.Index] = len(spalten) - countPlus(fb.Spalten) + k
					k++
				}
			}
		}
		leer := 0
		for r := fb.Kopfzeile + 1; r <= b.MaxZeile && leer < 10; r++ {
			z := &Zeile{ID: NeueID() + strconv.Itoa(r), Werte: make([]Wert, len(spalten))}
			hat := false
			var naechste Wert
			for _, s := range fb.Spalten {
				c := b.Zelle(r, s.Index)
				if c.Wert.Leer() && c.Kommentar == "" {
					continue
				}
				idx := -1
				switch s.Ziel {
				case "":
					continue
				case "+":
					idx = eigeneIdx[s.Index]
					w := c.Wert
					if w.T == "d" {
						if t, err := time.Parse("2006-01-02", w.V); err == nil {
							w = Wert{T: "s", V: t.Format("02.01.2006")}
						}
					}
					z.Werte[idx] = w
				case "Nächste UVV":
					naechste = fremdWert(s.Ziel, c.Wert)
					hat = true
					continue
				default:
					idx = reg.Spalte(s.Ziel)
					if idx < 0 {
						continue
					}
					z.Werte[idx] = fremdWert(s.Ziel, c.Wert)
				}
				if c.Kommentar != "" {
					if z.Notizen == nil {
						z.Notizen = map[string]string{}
					}
					z.Notizen[reg.Spalten[idx]] = c.Kommentar
				}
				hat = hat || !c.Wert.Leer()
			}
			if !hat {
				leer++
				continue
			}
			leer = 0
			// nur "naechste UVV" vorhanden: letzte UVV = 12 Monate vorher
			if i := reg.Spalte(spLetzteUVV); i >= 0 && z.Werte[i].Leer() && naechste.T == "d" {
				if t, err := time.Parse("2006-01-02", naechste.V); err == nil {
					z.Werte[i] = Wert{T: "d", V: t.AddDate(-1, 0, 0).Format("2006-01-02")}
				}
			}
			reg.Zeilen = append(reg.Zeilen, z)
		}
		l.Register = append(l.Register, reg)
	}
	if len(l.Register) == 0 {
		return nil, errors.New("Bitte mindestens ein Blatt mit Geräten auswählen.")
	}
	TabellenPruefen(l)
	return l, nil
}

func countPlus(s []FremdSpalte) int {
	n := 0
	for _, x := range s {
		if x.Ziel == "+" {
			n++
		}
	}
	return n
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func containsFold(l []string, s string) bool {
	for _, x := range l {
		if gleich(x, s) {
			return true
		}
	}
	return false
}

// CSV (Semikolon, Komma oder Tab) als Mappe mit einem Blatt lesen
func CSVLesen(b []byte, name string) (*xMappe, error) {
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	text := string(b)
	if !utf8Gueltig(b) {
		text = latin1(b)
	}
	erste := strings.SplitN(text, "\n", 2)[0]
	trenn := ';'
	if strings.Count(erste, "\t") > strings.Count(erste, ";") {
		trenn = '\t'
	} else if strings.Count(erste, ",") > strings.Count(erste, ";") {
		trenn = ','
	}
	rd := csv.NewReader(strings.NewReader(text))
	rd.Comma, rd.FieldsPerRecord, rd.LazyQuotes = trenn, -1, true
	zeilen, err := rd.ReadAll()
	if err != nil {
		return nil, errors.New("CSV-Datei konnte nicht gelesen werden: " + err.Error())
	}
	bl := &xBlatt{Name: titelAusDatei(name), Zellen: map[[2]int]*xZelle{}}
	for r, z := range zeilen {
		for c, t := range z {
			t = strings.TrimSpace(t)
			if t == "" {
				continue
			}
			w := Wert{T: "s", V: t}
			if regexp.MustCompile(`^-?\d+([.,]\d+)?$`).MatchString(t) && !strings.HasPrefix(t, "0") {
				w = Wert{T: "n", V: strings.Replace(t, ",", ".", 1)}
			}
			bl.Zellen[[2]int{r + 1, c + 1}] = &xZelle{Wert: w}
		}
		bl.MaxZeile = r + 1
	}
	return &xMappe{Blaetter: []*xBlatt{bl}}, nil
}

func utf8Gueltig(b []byte) bool { return strings.ToValidUTF8(string(b), "�") == string(b) }

func latin1(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

var _ = sort.Strings
