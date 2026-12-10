//go:build js

package main

// Web-Version (iPhone/iPad und jeder Browser): Das Programm läuft als WebAssembly im Browser.
// Die Oberfläche ruft dieselben /api/…-Adressen auf; kgl-web.js leitet sie hierher um.
// Daten liegen im Browser (IndexedDB, über das Dateisystem in kgl-web.js).

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"syscall/js"
)

func main() {
	os.Setenv("KGL_DATEN", "/daten")
	os.Setenv("KGL_HANDY", "1")
	os.Setenv("KGL_WEB", "1")
	if js.Global().Get("KGL_OHNE_ANMELDUNG").Truthy() { // nur für Tests
		os.Setenv("KGL_OHNE_ANMELDUNG", "1")
	}
	os.MkdirAll("/daten", 0o755)
	os.MkdirAll("/tmp", 0o755)

	sp, err := SpeicherOeffnen("/daten")
	if err != nil {
		js.Global().Call("kglStartFehler", err.Error())
		select {}
	}
	app := NeueApp(sp)
	app.token = "web"
	h := app.Handler()

	// kglAnfrage(methode, url, kopfzeilen{}, body Uint8Array) -> Promise<{status, kopf{}, body Uint8Array}>
	js.Global().Set("kglAnfrage", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		methode, url, kopf, body := args[0].String(), args[1].String(), args[2], args[3]
		var daten []byte
		if !body.IsUndefined() && !body.IsNull() {
			daten = make([]byte, body.Get("length").Int())
			js.CopyBytesToGo(daten, body)
		}
		promise := js.Global().Get("Promise")
		return promise.New(js.FuncOf(func(_ js.Value, pa []js.Value) interface{} {
			erfuellen := pa[0]
			go func() {
				req := httptest.NewRequest(methode, url, bytes.NewReader(daten))
				schluessel := js.Global().Get("Object").Call("keys", kopf)
				for i := 0; i < schluessel.Length(); i++ {
					k := schluessel.Index(i).String()
					req.Header.Set(k, kopf.Get(k).String())
				}
				req.Header.Set("X-Token", "web")
				rec := httptest.NewRecorder()
				func() {
					defer func() {
						if r := recover(); r != nil {
							rec.WriteHeader(http.StatusInternalServerError)
						}
					}()
					h.ServeHTTP(rec, req)
				}()
				antwort := js.Global().Get("Object").New()
				antwort.Set("status", rec.Code)
				k := js.Global().Get("Object").New()
				for name, w := range rec.Header() {
					if len(w) > 0 {
						k.Set(name, w[0])
					}
				}
				antwort.Set("kopf", k)
				b := rec.Body.Bytes()
				arr := js.Global().Get("Uint8Array").New(len(b))
				js.CopyBytesToJS(arr, b)
				antwort.Set("body", arr)
				erfuellen.Invoke(antwort)
			}()
			return nil
		}))
	}))
	js.Global().Call("kglBereit")

	go func() { app.StartPruefen(); app.OnlineHintergrund() }()
	select {}
}
