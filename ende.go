package main

import (
	"os"
	"strings"
	"time"
)

// Das Programm endet, wenn das Programmfenster geschlossen wird.
// Ersatz (z. B. wenn das Fenster im normalen Browser laeuft): 5 Minuten ohne Lebenszeichen.
func (a *App) Ueberwachen(fensterZu <-chan struct{}) {
	frist := 5 * time.Minute
	if os.Getenv("KGL_KEIN_FENSTER") != "" {
		frist = 365 * 24 * time.Hour
	}
	start := time.Now()
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-fensterZu:
			if time.Since(start) > 15*time.Second {
				// Fenster wurde geschlossen: kurz warten, ob die Oberflaeche woanders noch offen ist
				time.Sleep(4 * time.Second)
				a.pingMu.Lock()
				letzter := a.letzterPing
				a.pingMu.Unlock()
				if time.Since(letzter) > 12*time.Second {
					a.Beenden(false)
					return
				}
			}
			fensterZu = nil // Edge hat an ein laufendes Fenster uebergeben: nur noch Lebenszeichen pruefen
		case <-tick.C:
			a.pingMu.Lock()
			letzter := a.letzterPing
			a.pingMu.Unlock()
			if letzter.IsZero() {
				if time.Since(start) > 3*time.Minute {
					a.Beenden(false)
					return
				}
				continue
			}
			if time.Since(letzter) > frist {
				a.Beenden(false)
				return
			}
		}
	}
}

// Beim Schliessen: geaenderte Listen automatisch an den Kollegen senden (wie in Excel)
func (a *App) Beenden(neustart bool) {
	a.ende.Do(func() {
		a.sp.mu.Lock()
		var offen []string
		if a.sp.Einst.AutoSyncAn() {
			for _, l := range a.sp.Alle() {
				if l.SyncOffen && strings.Contains(l.Empfaenger, "@") && !l.Online {
					offen = append(offen, l.ID)
				}
			}
		}
		a.sp.mu.Unlock()
		var fehlerText []string
		for _, f := range a.OnlineAlleAbgleichen() {
			fehlerText = append(fehlerText, "Online-Abgleich: "+f)
		}
		for _, id := range offen {
			var txt string
			var err error
			if a.vorschauAn() {
				// ohne Rueckfrage nichts uebernehmen: nur die eigene Liste senden
				txt, err = a.Senden(id, "")
			} else {
				txt, _, err = a.Synchronisieren(id, "", false)
			}
			a.sp.mu.Lock()
			titel := ""
			if l := a.sp.Holen(id); l != nil {
				titel = l.Titel
			}
			a.sp.mu.Unlock()
			if err != nil {
				fehlerText = append(fehlerText, titel+": "+err.Error())
			} else if strings.Contains(txt, "übernommen:") {
				Meldung("Kundengeräteliste – "+titel, txt, false)
			}
		}
		if len(fehlerText) > 0 {
			Meldung("Kundengeräteliste", "Beim Senden der Änderungen an die Kollegen gab es ein Problem:\n\n"+strings.Join(fehlerText, "\n\n")+
				"\n\nDie Änderungen sind gespeichert und werden beim nächsten Synchronisieren gesendet.", false)
		}
		if neustart {
			if exe, err := os.Executable(); err == nil {
				NeuStarten(exe, "--nach-update")
			}
		}
		os.Exit(0)
	})
}
