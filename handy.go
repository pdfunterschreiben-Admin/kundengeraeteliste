package main

// Betrieb in der Android-App: Das Programm läuft dort als Hintergrunddienst der App,
// die Oberfläche zeigt die App in einem WebView an.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
)

// AufHandy: läuft in der Android-App
func AufHandy() bool { return runtime.GOOS == "android" || os.Getenv("KGL_HANDY") != "" }

// handyVorbereiten: DNS (Android hat keine /etc/resolv.conf) und Ende mit der App
func handyVorbereiten() {
	if !AufHandy() {
		return
	}
	if _, err := os.Stat("/etc/resolv.conf"); err != nil {
		var server []string
		for _, s := range strings.Split(os.Getenv("KGL_DNS"), ",") {
			if s = strings.TrimSpace(s); s != "" {
				if strings.Contains(s, ":") && !strings.HasPrefix(s, "[") {
					s = "[" + s + "]"
				}
				server = append(server, s+":53")
			}
		}
		server = append(server, "8.8.8.8:53", "1.1.1.1:53", "[2001:4860:4860::8888]:53")
		net.DefaultResolver = dnsMitAusweich(server)
	}
	// Wird die App beendet, endet auch dieses Programm
	if os.Getenv("KGL_ELTERN") != "" {
		eltern := os.Getppid()
		go func() {
			for {
				time.Sleep(3 * time.Second)
				if os.Getppid() != eltern {
					os.Exit(0)
				}
			}
		}()
	}
}

// Texterkennung über die App (Google ML Kit auf dem Handy)
var ocrQuelle = "Windows"

func textErkennenDienst(u, bild string) (string, error) {
	b, err := os.ReadFile(bild)
	if err != nil {
		return "", err
	}
	c := &http.Client{Timeout: 60 * time.Second}
	r, err := c.Post(u, "application/octet-stream", bytes.NewReader(b))
	if err != nil {
		return "", errors.New("Texterkennung der App nicht erreichbar: " + err.Error())
	}
	defer r.Body.Close()
	var j struct {
		Text   string `json:"text"`
		Fehler string `json:"fehler"`
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err := json.Unmarshal(body, &j); err != nil {
		return "", fmt.Errorf("Texterkennung: unerwartete Antwort (%d)", r.StatusCode)
	}
	if j.Fehler != "" {
		return "", errors.New(j.Fehler)
	}
	return j.Text, nil
}

// dnsMitAusweich: DNS über eine Liste von Servern. Antwortet einer nicht (z. B. der DNS
// eines Hotspots oder Firmen-WLANs), nimmt der nächste Versuch den nächsten Server;
// ein Server, der geantwortet hat, wird danach bevorzugt.
func dnsMitAusweich(server []string) *net.Resolver {
	var mu sync.Mutex
	bevorzugt, versuche := 0, 0
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		var letzter error
		for k := 0; k < len(server); k++ {
			mu.Lock()
			i := (bevorzugt + versuche) % len(server)
			versuche++
			mu.Unlock()
			c, err := d.DialContext(ctx, network, server[i])
			if err != nil {
				letzter = err
				continue
			}
			ok := func() {
				mu.Lock()
				bevorzugt, versuche = i, 0
				mu.Unlock()
			}
			if u, ja := c.(*net.UDPConn); ja {
				// muss ein PacketConn bleiben, sonst spricht Go DNS wie über TCP
				return &dnsPaket{UDPConn: u, ok: ok}, nil
			}
			return &dnsVerbindung{Conn: c, ok: ok}, nil
		}
		return nil, letzter
	}}
}

type dnsVerbindung struct {
	net.Conn
	ok   func()
	once sync.Once
}

func (c *dnsVerbindung) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	if err == nil && n > 0 {
		c.once.Do(c.ok)
	}
	return n, err
}

// nicht 5 Sekunden auf einen stummen Server warten
func (c *dnsVerbindung) SetDeadline(t time.Time) error {
	if k := time.Now().Add(2500 * time.Millisecond); t.IsZero() || t.After(k) {
		t = k
	}
	return c.Conn.SetDeadline(t)
}

type dnsPaket struct {
	*net.UDPConn
	ok   func()
	once sync.Once
}

func (c *dnsPaket) Read(b []byte) (int, error) {
	n, err := c.UDPConn.Read(b)
	if err == nil && n > 0 {
		c.once.Do(c.ok)
	}
	return n, err
}

func (c *dnsPaket) SetDeadline(t time.Time) error {
	if k := time.Now().Add(2500 * time.Millisecond); t.IsZero() || t.After(k) {
		t = k
	}
	return c.UDPConn.SetDeadline(t)
}
