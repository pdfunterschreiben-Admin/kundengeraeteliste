package main

// Kleiner QR-Code-Erzeuger (Byte-Modus, Fehlerkorrektur M, Version 1–10) ohne fremde Bibliotheken.
// Wird für den Download-Link der Handy-App gebraucht.

import (
	"errors"
	"fmt"
	"strings"
)

type qrVersion struct {
	ec          int   // Fehlerkorrektur-Codewörter je Block
	b1, d1      int   // Blöcke Gruppe 1, Datenwörter je Block
	b2, d2      int   // Blöcke Gruppe 2, Datenwörter je Block
	ausrichtung []int // Positionen der Ausrichtungsmuster
	restbits    int
}

var qrVersionen = []qrVersion{
	{}, // Index 0 unbenutzt
	{10, 1, 16, 0, 0, nil, 0},
	{16, 1, 28, 0, 0, []int{6, 18}, 7},
	{26, 1, 44, 0, 0, []int{6, 22}, 7},
	{18, 2, 32, 0, 0, []int{6, 26}, 7},
	{24, 2, 43, 0, 0, []int{6, 30}, 7},
	{16, 4, 27, 0, 0, []int{6, 34}, 7},
	{18, 4, 31, 0, 0, []int{6, 22, 38}, 0},
	{22, 2, 38, 2, 39, []int{6, 24, 42}, 0},
	{22, 3, 36, 2, 37, []int{6, 26, 46}, 0},
	{26, 4, 43, 1, 44, []int{6, 28, 50}, 0},
}

// QRCode erzeugt die Modul-Matrix (true = dunkel)
func QRCode(text string) ([][]bool, error) {
	daten := []byte(text)
	ver := 0
	for v := 1; v < len(qrVersionen); v++ {
		q := qrVersionen[v]
		laengeBits := 8
		if v >= 10 {
			laengeBits = 16
		}
		if 4+laengeBits+8*len(daten) <= 8*(q.b1*q.d1+q.b2*q.d2) {
			ver = v
			break
		}
	}
	if ver == 0 {
		return nil, errors.New("Text zu lang für den QR-Code")
	}
	q := qrVersionen[ver]
	kapazitaet := q.b1*q.d1 + q.b2*q.d2

	// Bitstrom
	var bits []bool
	schreib := func(w, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, (w>>uint(i))&1 == 1)
		}
	}
	schreib(4, 4)
	if ver >= 10 {
		schreib(len(daten), 16)
	} else {
		schreib(len(daten), 8)
	}
	for _, b := range daten {
		schreib(int(b), 8)
	}
	for i := 0; i < 4 && len(bits) < kapazitaet*8; i++ {
		bits = append(bits, false)
	}
	for len(bits)%8 != 0 {
		bits = append(bits, false)
	}
	cw := make([]byte, 0, kapazitaet)
	for i := 0; i < len(bits); i += 8 {
		var b byte
		for j := 0; j < 8; j++ {
			if bits[i+j] {
				b |= 1 << uint(7-j)
			}
		}
		cw = append(cw, b)
	}
	for f := 0; len(cw) < kapazitaet; f++ {
		if f%2 == 0 {
			cw = append(cw, 0xEC)
		} else {
			cw = append(cw, 0x11)
		}
	}

	// Blöcke + Reed-Solomon, dann verschränken
	var bloecke, ecBloecke [][]byte
	pos := 0
	for i := 0; i < q.b1+q.b2; i++ {
		n := q.d1
		if i >= q.b1 {
			n = q.d2
		}
		bl := cw[pos : pos+n]
		pos += n
		bloecke = append(bloecke, bl)
		ecBloecke = append(ecBloecke, rsRest(bl, q.ec))
	}
	var alle []byte
	for i := 0; i < q.d2 || i < q.d1; i++ {
		for _, bl := range bloecke {
			if i < len(bl) {
				alle = append(alle, bl[i])
			}
		}
	}
	for i := 0; i < q.ec; i++ {
		for _, bl := range ecBloecke {
			alle = append(alle, bl[i])
		}
	}

	groesse := 17 + 4*ver
	m := make([][]bool, groesse)
	fest := make([][]bool, groesse) // Funktionsmuster (nicht maskieren)
	for i := range m {
		m[i] = make([]bool, groesse)
		fest[i] = make([]bool, groesse)
	}
	setze := func(x, y int, d bool) { m[y][x] = d; fest[y][x] = true }

	// Suchmuster mit Trennlinien
	sucher := func(cx, cy int) {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				x, y := cx+dx, cy+dy
				if x < 0 || y < 0 || x >= groesse || y >= groesse {
					continue
				}
				d := max(abs(dx), abs(dy))
				setze(x, y, d != 2 && d != 4)
			}
		}
	}
	sucher(3, 3)
	sucher(groesse-4, 3)
	sucher(3, groesse-4)
	// Taktmuster
	for i := 8; i < groesse-8; i++ {
		setze(6, i, i%2 == 0)
		setze(i, 6, i%2 == 0)
	}
	// Ausrichtungsmuster
	for _, ay := range q.ausrichtung {
		for _, ax := range q.ausrichtung {
			if (ax == 6 && ay == 6) || (ax == 6 && ay == groesse-7) || (ax == groesse-7 && ay == 6) {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					setze(ax+dx, ay+dy, max(abs(dx), abs(dy)) != 1)
				}
			}
		}
	}
	// Plätze für Formatinfo reservieren + dunkles Modul
	for i := 0; i < 9; i++ {
		fest[8][i], fest[i][8] = true, true
	}
	for i := 0; i < 8; i++ {
		fest[8][groesse-1-i] = true
		fest[groesse-1-i][8] = true
	}
	setze(8, groesse-8, true)
	// Versionsinfo (ab Version 7)
	if ver >= 7 {
		vi := bchVersion(ver)
		for i := 0; i < 18; i++ {
			d := (vi>>uint(i))&1 == 1
			a, b := groesse-11+i%3, i/3
			setze(a, b, d)
			setze(b, a, d)
		}
	}

	// Daten im Zickzack einsetzen
	bitNr := 0
	gesamt := len(alle) * 8
	for rechts := groesse - 1; rechts >= 1; rechts -= 2 {
		if rechts == 6 {
			rechts = 5
		}
		for v := 0; v < groesse; v++ {
			for j := 0; j < 2; j++ {
				x := rechts - j
				hoch := ((rechts + 1) & 2) == 0
				y := v
				if hoch {
					y = groesse - 1 - v
				}
				if fest[y][x] {
					continue
				}
				if bitNr < gesamt {
					m[y][x] = (alle[bitNr>>3]>>uint(7-bitNr&7))&1 == 1
				}
				bitNr++
			}
		}
	}

	// beste Maske wählen
	beste, besteWert := -1, 0
	var ergebnis [][]bool
	for maske := 0; maske < 8; maske++ {
		k := qrKopie(m)
		maskieren(k, fest, maske)
		formatSetzen(k, maske)
		if w := strafpunkte(k); beste < 0 || w < besteWert {
			beste, besteWert, ergebnis = maske, w, k
		}
	}
	return ergebnis, nil
}

// QRSVG liefert den QR-Code als SVG (mit Ruhezone)
func QRSVG(text string) (string, error) {
	m, err := QRCode(text)
	if err != nil {
		return "", err
	}
	n := len(m) + 8
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n, n, n, n)
	for y, z := range m {
		for x, d := range z {
			if d {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+4, y+4)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

func qrKopie(m [][]bool) [][]bool {
	k := make([][]bool, len(m))
	for i := range m {
		k[i] = append([]bool(nil), m[i]...)
	}
	return k
}

func maskieren(m, fest [][]bool, maske int) {
	for y := range m {
		for x := range m[y] {
			if fest[y][x] {
				continue
			}
			var w bool
			switch maske {
			case 0:
				w = (x+y)%2 == 0
			case 1:
				w = y%2 == 0
			case 2:
				w = x%3 == 0
			case 3:
				w = (x+y)%3 == 0
			case 4:
				w = (y/2+x/3)%2 == 0
			case 5:
				w = (x*y)%2+(x*y)%3 == 0
			case 6:
				w = ((x*y)%2+(x*y)%3)%2 == 0
			case 7:
				w = ((x+y)%2+(x*y)%3)%2 == 0
			}
			if w {
				m[y][x] = !m[y][x]
			}
		}
	}
}

// Formatinfo: Fehlerkorrektur M (00) + Maske, BCH-geschützt
func formatSetzen(m [][]bool, maske int) {
	n := len(m)
	daten := maske // M = 00
	rest := daten << 10
	for i := 14; i >= 10; i-- {
		if rest&(1<<uint(i)) != 0 {
			rest ^= 0x537 << uint(i-10)
		}
	}
	f := ((daten << 10) | rest) ^ 0x5412
	bit := func(i int) bool { return (f>>uint(i))&1 == 1 }
	// erste Kopie (um das obere linke Suchmuster)
	for i := 0; i <= 5; i++ {
		m[i][8] = bit(i)
	}
	m[7][8] = bit(6)
	m[8][8] = bit(7)
	m[8][7] = bit(8)
	for i := 9; i < 15; i++ {
		m[8][14-i] = bit(i)
	}
	// zweite Kopie
	for i := 0; i < 8; i++ {
		m[8][n-1-i] = bit(i)
	}
	for i := 8; i < 15; i++ {
		m[n-15+i][8] = bit(i)
	}
	m[n-8][8] = true
}

func bchVersion(v int) int {
	rest := v << 12
	for i := 17; i >= 12; i-- {
		if rest&(1<<uint(i)) != 0 {
			rest ^= 0x1F25 << uint(i-12)
		}
	}
	return v<<12 | rest
}

// Reed-Solomon über GF(256), Polynom 0x11D
func rsRest(daten []byte, n int) []byte {
	var exp [512]byte
	var lg [256]int
	x := 1
	for i := 0; i < 255; i++ {
		exp[i] = byte(x)
		lg[x] = i
		x <<= 1
		if x&0x100 != 0 {
			x ^= 0x11D
		}
	}
	for i := 255; i < 512; i++ {
		exp[i] = exp[i-255]
	}
	mul := func(a, b byte) byte {
		if a == 0 || b == 0 {
			return 0
		}
		return exp[lg[a]+lg[b]]
	}
	// Generatorpolynom
	gen := []byte{1}
	for i := 0; i < n; i++ {
		ng := make([]byte, len(gen)+1)
		for j, g := range gen {
			ng[j] ^= g
			ng[j+1] ^= mul(g, exp[i])
		}
		gen = ng
	}
	rest := make([]byte, n)
	for _, d := range daten {
		f := d ^ rest[0]
		copy(rest, rest[1:])
		rest[n-1] = 0
		for j := 0; j < n; j++ {
			rest[j] ^= mul(gen[j+1], f)
		}
	}
	return rest
}

func strafpunkte(m [][]bool) int {
	n := len(m)
	p := 0
	at := func(x, y int, quer bool) bool {
		if quer {
			return m[y][x]
		}
		return m[x][y]
	}
	for _, quer := range []bool{true, false} {
		for y := 0; y < n; y++ {
			lauf := 1
			for x := 1; x < n; x++ {
				if at(x, y, quer) == at(x-1, y, quer) {
					lauf++
					if lauf == 5 {
						p += 3
					} else if lauf > 5 {
						p++
					}
				} else {
					lauf = 1
				}
			}
			// 1:1:3:1:1-Muster
			for x := 0; x+10 < n; x++ {
				muster := []bool{true, false, true, true, true, false, true, false, false, false, false}
				vor, nach := true, true
				for k := 0; k < 11; k++ {
					if at(x+k, y, quer) != muster[k] {
						vor = false
					}
					if at(x+k, y, quer) != muster[10-k] {
						nach = false
					}
				}
				if vor {
					p += 40
				}
				if nach {
					p += 40
				}
			}
		}
	}
	dunkel := 0
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if m[y][x] {
				dunkel++
			}
			if x+1 < n && y+1 < n && m[y][x] == m[y][x+1] && m[y][x] == m[y+1][x] && m[y][x] == m[y+1][x+1] {
				p += 3
			}
		}
	}
	anteil := dunkel * 100 / (n * n)
	p += abs(anteil-50) / 5 * 10
	return p
}

// Download-Link der Handy-App (immer das neueste Release)
const AppLink = "https://github.com/pdfunterschreiben-Admin/kundengeraeteliste/releases/latest/download/Kundengeraeteliste.apk"

// Web-Version für iPhone/iPad (GitHub Pages)
const WebLink = "https://pdfunterschreiben-admin.github.io/kundengeraeteliste/"

// Eine Seite für alle Handys: dort Android (App) oder iPhone (Web-Version) wählen
const HandyLink = WebLink + "handy.html"
