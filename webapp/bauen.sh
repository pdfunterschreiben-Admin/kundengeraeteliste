#!/bin/bash
# Baut die Web-Version (iPhone) nach _site/  –  Aufruf: webapp/bauen.sh <Version>
set -euo pipefail
cd "$(dirname "$0")/.."
V="${1:-$(tr -d ' \r\n' < VERSION)}"
rm -rf _site && mkdir -p _site
GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w -X main.Version=$V" -o _site/kgl.wasm .
WE="$(go env GOROOT)/lib/wasm/wasm_exec.js"; [ -f "$WE" ] || WE="$(go env GOROOT)/misc/wasm/wasm_exec.js"
cp "$WE" _site/wasm_exec.js
cp web/app.js web/app.css web/icon.svg web/icon.png web/wasserzeichen.png _site/
cp webapp/handy.html webapp/kgl-web.js webapp/manifest.webmanifest webapp/apple-touch-icon.png webapp/icon-192.png webapp/icon-512.png _site/
sed "s/__VERSION__/$V/" webapp/sw.js > _site/sw.js
python3 - "$V" <<'P'
import sys
v=sys.argv[1]
h=open('web/index.html',encoding='utf-8').read()
kopf='''<meta name="theme-color" content="#1E2228">
<meta name="apple-mobile-web-app-capable" content="yes">
<meta name="mobile-web-app-capable" content="yes">
<meta name="apple-mobile-web-app-status-bar-style" content="black">
<meta name="apple-mobile-web-app-title" content="Geräteliste">
<link rel="apple-touch-icon" href="apple-touch-icon.png">
<link rel="manifest" href="manifest.webmanifest">
'''
h=h.replace('<meta name="viewport" content="width=device-width, initial-scale=1">','<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">\n'+kopf,1)
laden='''<div id="web-laden" style="position:fixed;inset:0;z-index:999;background:#1E2228;color:#D3D7DE;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:16px;font:16px system-ui,sans-serif;text-align:center;padding:24px">
  <img src="icon.svg" width="88" height="88" alt=""><p>Kundengeräteliste wird gestartet …</p></div>
<script src="wasm_exec.js"></script>
<script src="kgl-web.js?v=%s"></script>
<script src="app.js?v=%s"></script>''' % (v, v)
assert '<script src="app.js"></script>' in h
h=h.replace('<script src="app.js"></script>',laden,1)
h=h.replace('href="app.css"','href="app.css?v=%s"'%v,1)
open('_site/index.html','w',encoding='utf-8').write(h)
P
touch _site/.nojekyll
ls -la _site
