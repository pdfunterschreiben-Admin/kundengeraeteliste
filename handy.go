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
		server = append(server, "8.8.8.8:53", "1.1.1.1:53")
		net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			var letzter error
			for _, s := range server {
				c, err := d.DialContext(ctx, network, s)
				if err == nil {
					return c, nil
				}
				letzter = err
			}
			return nil, letzter
		}}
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
