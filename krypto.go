package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Ende-zu-Ende-Verschluesselung fuer den Online-Abgleich:
// Jeder Rechner hat ein Schluesselpaar (X25519). Jede Online-Liste hat einen eigenen Listen-Schluessel (AES-256),
// der fuer jedes Mitglied mit dessen oeffentlichem Schluessel verpackt auf dem Server liegt.
// Der Server (Google) sieht nur verschluesselte Daten.

var (
	paarMu sync.Mutex
	paar   *ecdh.PrivateKey
)

func schluesselDatei() string {
	if d := os.Getenv("KGL_SCHLUESSEL"); d != "" {
		return d
	}
	return filepath.Join(DatenOrdner(), "schluessel.json")
}

// eigenesPaar laedt (oder erzeugt) das Schluesselpaar dieses Rechners.
func eigenesPaar() (*ecdh.PrivateKey, error) {
	paarMu.Lock()
	defer paarMu.Unlock()
	if paar != nil {
		return paar, nil
	}
	var s struct {
		Privat string `json:"privat"`
	}
	if b, err := os.ReadFile(schluesselDatei()); err == nil && json.Unmarshal(b, &s) == nil {
		if raw, err := base64.StdEncoding.DecodeString(s.Privat); err == nil {
			if k, err := ecdh.X25519().NewPrivateKey(raw); err == nil {
				paar = k
				return paar, nil
			}
		}
	}
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	s.Privat = base64.StdEncoding.EncodeToString(k.Bytes())
	b, _ := json.Marshal(s)
	_ = os.MkdirAll(filepath.Dir(schluesselDatei()), 0o700)
	if err := dateiSchreiben(schluesselDatei(), b); err != nil {
		return nil, err
	}
	paar = k
	return paar, nil
}

func eigenerPub() string {
	k, err := eigenesPaar()
	if err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(k.PublicKey().Bytes())
}

func gcm(key []byte) (cipher.AEAD, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

func kek(geteilt, ephPub, empfPub []byte) []byte {
	h := sha256.New()
	h.Write([]byte("kgl-verpacken-v1"))
	h.Write(geteilt)
	h.Write(ephPub)
	h.Write(empfPub)
	return h.Sum(nil)
}

// verpacken: Listen-Schluessel fuer einen oeffentlichen Schluessel verschluesseln
func verpacken(listenKey []byte, pubB64 string) (string, error) {
	pubRaw, err := base64.StdEncoding.DecodeString(pubB64)
	if err != nil {
		return "", err
	}
	pub, err := ecdh.X25519().NewPublicKey(pubRaw)
	if err != nil {
		return "", err
	}
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	ss, err := eph.ECDH(pub)
	if err != nil {
		return "", err
	}
	a, _ := gcm(kek(ss, eph.PublicKey().Bytes(), pubRaw))
	nonce := make([]byte, a.NonceSize())
	rand.Read(nonce)
	out := append(append(eph.PublicKey().Bytes(), nonce...), a.Seal(nil, nonce, listenKey, nil)...)
	return base64.StdEncoding.EncodeToString(out), nil
}

// auspacken: mit dem eigenen privaten Schluessel
func auspacken(b64 string) ([]byte, error) {
	k, err := eigenesPaar()
	if err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(raw) < 32+12+16 {
		return nil, errors.New("Schlüssel beschädigt")
	}
	ephPub, err := ecdh.X25519().NewPublicKey(raw[:32])
	if err != nil {
		return nil, err
	}
	ss, err := k.ECDH(ephPub)
	if err != nil {
		return nil, err
	}
	a, _ := gcm(kek(ss, raw[:32], k.PublicKey().Bytes()))
	return a.Open(nil, raw[32:32+a.NonceSize()], raw[32+a.NonceSize():], nil)
}

func neuerListenKey() []byte {
	k := make([]byte, 32)
	rand.Read(k)
	return k
}

func verschluesseln(key, daten []byte) string {
	a, _ := gcm(key)
	nonce := make([]byte, a.NonceSize())
	rand.Read(nonce)
	return "v1:" + base64.StdEncoding.EncodeToString(append(nonce, a.Seal(nil, nonce, daten, nil)...))
}

func entschluesseln(key []byte, s string) ([]byte, error) {
	if len(s) < 3 || s[:3] != "v1:" {
		return nil, errors.New("Daten sind nicht verschlüsselt")
	}
	raw, err := base64.StdEncoding.DecodeString(s[3:])
	if err != nil {
		return nil, err
	}
	a, err := gcm(key)
	if err != nil {
		return nil, err
	}
	if len(raw) < a.NonceSize()+16 {
		return nil, errors.New("Daten beschädigt")
	}
	b, err := a.Open(nil, raw[:a.NonceSize()], raw[a.NonceSize():], nil)
	if err != nil {
		return nil, errors.New("Daten konnten nicht entschlüsselt werden (falscher Schlüssel)")
	}
	return b, nil
}
