// Kundengeräteliste – Web-Version (iPhone, iPad, jeder Browser)
// Startet das Programm als WebAssembly im Browser, gibt ihm ein Dateisystem (gespeichert in IndexedDB)
// und leitet die /api/…-Aufrufe der Oberfläche an das Programm weiter.
"use strict";

window.KGL_WEB = true;
try { sessionStorage.setItem("kgl-token", "web"); } catch (e) { /* privat */ }

(function () {
  // ---------------- Dateisystem im Speicher, dauerhaft in IndexedDB ----------------
  const DB_NAME = "kundengeraeteliste", STORE = "dateien";
  const dateien = new Map(); // pfad -> { dir: true } | { data: Uint8Array, mtime }
  const offen = new Map(); // fd -> { pfad, pos, flags, dir }
  let naechsterFd = 10;
  const geaendert = new Set();
  let db = null, speicherTimer = null;

  const C = { O_RDONLY: 0, O_WRONLY: 1, O_RDWR: 2, O_CREAT: 64, O_EXCL: 128, O_TRUNC: 512, O_APPEND: 1024, O_DIRECTORY: 65536 };

  function fehler(code) { const e = new Error(code); e.code = code; return e; }
  function norm(p) {
    const teile = [];
    for (const t of String(p).split("/")) {
      if (!t || t === ".") continue;
      if (t === "..") teile.pop(); else teile.push(t);
    }
    return "/" + teile.join("/");
  }
  function elternVon(p) { const i = p.lastIndexOf("/"); return i <= 0 ? "/" : p.slice(0, i); }
  function istOrdner(p) { return p === "/" || (dateien.get(p) || {}).dir === true; }
  function merken(p) {
    geaendert.add(p);
    clearTimeout(speicherTimer);
    speicherTimer = setTimeout(speichern, 300);
  }
  function speichern() {
    if (!db || !geaendert.size) return Promise.resolve();
    const liste = [...geaendert]; geaendert.clear();
    return new Promise((ok) => {
      const tx = db.transaction(STORE, "readwrite"), st = tx.objectStore(STORE);
      for (const p of liste) {
        const e = dateien.get(p);
        if (e) st.put(e.dir ? { dir: true } : { data: e.data, mtime: e.mtime }, p); else st.delete(p);
      }
      tx.oncomplete = ok; tx.onerror = ok; tx.onabort = ok;
    });
  }
  window.kglSpeichern = speichern;
  document.addEventListener("visibilitychange", () => { if (document.visibilityState === "hidden") speichern(); });
  addEventListener("pagehide", speichern);

  function laden() {
    return new Promise((ok) => {
      let req;
      try { req = indexedDB.open(DB_NAME, 1); } catch (e) { return ok(); }
      req.onupgradeneeded = () => req.result.createObjectStore(STORE);
      req.onerror = () => ok();
      req.onsuccess = () => {
        db = req.result;
        const tx = db.transaction(STORE, "readonly"), st = tx.objectStore(STORE);
        const c = st.openCursor();
        c.onsuccess = () => {
          const cur = c.result;
          if (!cur) return ok();
          const v = cur.value;
          dateien.set(cur.key, v.dir ? { dir: true } : { data: v.data instanceof Uint8Array ? v.data : new Uint8Array(v.data), mtime: v.mtime || Date.now() });
          cur.continue();
        };
        c.onerror = () => ok();
      };
    });
  }
  // Browser soll die Daten nicht von selbst löschen
  try { navigator.storage && navigator.storage.persist && navigator.storage.persist(); } catch (e) { }

  function statVon(p) {
    const e = p === "/" ? { dir: true } : dateien.get(p);
    if (!e) throw fehler("ENOENT");
    const groesse = e.dir ? 0 : e.data.length, mt = e.mtime || Date.now();
    return {
      dev: 1, ino: 1, mode: e.dir ? 0o40755 : 0o100644, nlink: 1, uid: 0, gid: 0, rdev: 0, size: groesse,
      blksize: 4096, blocks: Math.ceil(groesse / 512), atimeMs: mt, mtimeMs: mt, ctimeMs: mt,
      isDirectory: () => !!e.dir,
    };
  }
  const ausgabe = { 1: "", 2: "" };
  const dec = new TextDecoder("utf-8");
  function konsole(fd, buf) {
    ausgabe[fd] += dec.decode(buf);
    const nl = ausgabe[fd].lastIndexOf("\n");
    if (nl >= 0) { console.log(ausgabe[fd].slice(0, nl)); ausgabe[fd] = ausgabe[fd].slice(nl + 1); }
  }
  function sicher(cb, f) {
    try { const r = f(); cb(null, r); } catch (e) { cb(e.code ? e : fehler("EIO")); }
  }

  globalThis.fs = {
    constants: C,
    writeSync(fd, buf) { if (fd === 1 || fd === 2) { konsole(fd, buf); return buf.length; } throw fehler("EBADF"); },
    write(fd, buf, off, len, pos, cb) {
      if (fd === 1 || fd === 2) { konsole(fd, buf.subarray(off, off + len)); return cb(null, len); }
      sicher(cb, () => {
        const o = offen.get(fd); if (!o) throw fehler("EBADF");
        const e = dateien.get(o.pfad); if (!e || e.dir) throw fehler("EBADF");
        const p = pos != null ? pos : (o.flags & C.O_APPEND ? e.data.length : o.pos);
        const ende = p + len;
        if (!e._puffer) e._puffer = e.data;
        if (ende > e._puffer.length) {
          const neu = new Uint8Array(Math.max(ende, e._puffer.length * 2, 4096));
          neu.set(e.data); e._puffer = neu;
        }
        if (ende > e.data.length) e.data = e._puffer.subarray(0, ende);
        e.data.set(buf.subarray(off, off + len), p);
        if (pos == null) o.pos = ende;
        e.mtime = Date.now(); o.schreibt = true;
        return len;
      });
    },
    read(fd, buf, off, len, pos, cb) {
      sicher(cb, () => {
        const o = offen.get(fd); if (!o) throw fehler("EBADF");
        const e = dateien.get(o.pfad); if (!e || e.dir) throw fehler("EISDIR");
        const p = pos != null ? pos : o.pos;
        const n = Math.max(0, Math.min(len, e.data.length - p));
        buf.set(e.data.subarray(p, p + n), off);
        if (pos == null) o.pos = p + n;
        return n;
      });
    },
    open(pfad, flags, mode, cb) {
      sicher(cb, () => {
        const p = norm(pfad);
        let e = p === "/" ? { dir: true } : dateien.get(p);
        if (e && (flags & C.O_CREAT) && (flags & C.O_EXCL)) throw fehler("EEXIST");
        if (!e) {
          if (!(flags & C.O_CREAT)) throw fehler("ENOENT");
          if (!istOrdner(elternVon(p))) throw fehler("ENOENT");
          e = { data: new Uint8Array(0), mtime: Date.now() };
          dateien.set(p, e); merken(p);
        } else if (!e.dir && (flags & C.O_TRUNC)) {
          e.data = new Uint8Array(0); e._puffer = null; e.mtime = Date.now(); merken(p);
        }
        if (!e.dir && (flags & C.O_DIRECTORY)) throw fehler("ENOTDIR");
        const fd = naechsterFd++;
        offen.set(fd, { pfad: p, pos: 0, flags, dir: !!e.dir });
        return fd;
      });
    },
    close(fd, cb) {
      sicher(cb, () => {
        const o = offen.get(fd);
        if (o && o.schreibt) {
          const e = dateien.get(o.pfad);
          if (e && e._puffer) { e.data = e.data.slice(); e._puffer = null; }
          merken(o.pfad);
        }
        offen.delete(fd);
        return null;
      });
    },
    fsync(fd, cb) { cb(null); },
    fstat(fd, cb) { sicher(cb, () => { const o = offen.get(fd); if (!o) throw fehler("EBADF"); return statVon(o.pfad); }); },
    stat(p, cb) { sicher(cb, () => statVon(norm(p))); },
    lstat(p, cb) { sicher(cb, () => statVon(norm(p))); },
    mkdir(pfad, perm, cb) {
      sicher(cb, () => {
        const p = norm(pfad);
        if (p === "/" || dateien.has(p)) throw fehler("EEXIST");
        if (!istOrdner(elternVon(p))) throw fehler("ENOENT");
        dateien.set(p, { dir: true }); merken(p); return null;
      });
    },
    readdir(pfad, cb) {
      sicher(cb, () => {
        const p = norm(pfad);
        if (!istOrdner(p)) throw fehler("ENOTDIR");
        const vor = p === "/" ? "/" : p + "/", namen = [];
        for (const k of dateien.keys()) if (k.startsWith(vor) && k.length > vor.length && !k.slice(vor.length).includes("/")) namen.push(k.slice(vor.length));
        return namen;
      });
    },
    rename(von, nach, cb) {
      sicher(cb, () => {
        const a = norm(von), b = norm(nach);
        const e = dateien.get(a); if (!e) throw fehler("ENOENT");
        if (!istOrdner(elternVon(b))) throw fehler("ENOENT");
        if (e.dir) {
          const vor = a + "/";
          for (const k of [...dateien.keys()]) if (k.startsWith(vor)) { const n = b + k.slice(a.length); dateien.set(n, dateien.get(k)); dateien.delete(k); merken(k); merken(n); }
        }
        dateien.set(b, e); dateien.delete(a); merken(a); merken(b); return null;
      });
    },
    unlink(pfad, cb) {
      sicher(cb, () => {
        const p = norm(pfad), e = dateien.get(p);
        if (!e) throw fehler("ENOENT");
        if (e.dir) throw fehler("EISDIR");
        dateien.delete(p); merken(p); return null;
      });
    },
    rmdir(pfad, cb) {
      sicher(cb, () => {
        const p = norm(pfad);
        if (!istOrdner(p)) throw fehler("ENOTDIR");
        for (const k of dateien.keys()) if (k.startsWith(p + "/")) throw fehler("ENOTEMPTY");
        dateien.delete(p); merken(p); return null;
      });
    },
    ftruncate(fd, len, cb) {
      sicher(cb, () => {
        const o = offen.get(fd); const e = o && dateien.get(o.pfad); if (!e || e.dir) throw fehler("EBADF");
        const n = new Uint8Array(len); n.set(e.data.subarray(0, Math.min(len, e.data.length))); e.data = n; e._puffer = null; merken(o.pfad); return null;
      });
    },
    truncate(p, len, cb) { sicher(cb, () => { const e = dateien.get(norm(p)); if (!e || e.dir) throw fehler("ENOENT"); const n = new Uint8Array(len); n.set(e.data.subarray(0, Math.min(len, e.data.length))); e.data = n; merken(norm(p)); return null; }); },
    chmod(p, m, cb) { cb(null); }, fchmod(fd, m, cb) { cb(null); },
    chown(p, u, g, cb) { cb(null); }, fchown(fd, u, g, cb) { cb(null); }, lchown(p, u, g, cb) { cb(null); },
    utimes(p, a, m, cb) { const e = dateien.get(norm(p)); if (e) e.mtime = m * 1000; cb(null); },
    readlink(p, cb) { cb(fehler("EINVAL")); }, link(a, b, cb) { cb(fehler("ENOSYS")); }, symlink(a, b, cb) { cb(fehler("ENOSYS")); },
  };
  globalThis.process = {
    getuid() { return -1; }, getgid() { return -1; }, geteuid() { return -1; }, getegid() { return -1; },
    getgroups() { throw fehler("ENOSYS"); }, pid: -1, ppid: -1, umask() { throw fehler("ENOSYS"); },
    cwd() { return "/"; }, chdir() { throw fehler("ENOSYS"); },
  };

  // ---------------- /api/… an das Programm weiterleiten ----------------
  let bereitOk, bereitFehler;
  const bereit = new Promise((ok, f) => { bereitOk = ok; bereitFehler = f; });
  window.kglBereit = () => bereitOk();
  window.kglStartFehler = (t) => bereitFehler(new Error(t));

  const echtesFetch = window.fetch.bind(window);
  window.fetch = async function (eingabe, init) {
    const req = new Request(eingabe, init);
    const u = new URL(req.url);
    const i = u.pathname.indexOf("/api/");
    if (u.origin !== location.origin || i < 0) return echtesFetch(eingabe, init);
    await bereit;
    const kopf = {};
    req.headers.forEach((v, k) => { kopf[k] = v; });
    const body = req.method === "GET" || req.method === "HEAD" ? undefined : new Uint8Array(await req.arrayBuffer());
    const a = await window.kglAnfrage(req.method, u.pathname.slice(i) + u.search, kopf, body);
    speichern();
    return new Response(a.status === 204 ? null : a.body, { status: a.status, headers: a.kopf });
  };
  const echtBeacon = navigator.sendBeacon ? navigator.sendBeacon.bind(navigator) : null;
  navigator.sendBeacon = (url, d) => (String(url).includes("/api/") ? true : echtBeacon ? echtBeacon(url, d) : false);

  // Datei vom Programm holen und teilen (iPhone: Teilen-Menü) oder herunterladen
  window.kglTeilen = async function (url) {
    const r = await fetch(url);
    if (!r.ok) throw new Error("Datei konnte nicht erstellt werden.");
    const cd = r.headers.get("Content-Disposition") || "";
    let name = "Geraeteliste.xlsx";
    const m = cd.match(/filename\*=UTF-8''([^;]+)/i) || cd.match(/filename="?([^";]+)"?/i);
    if (m) { try { name = decodeURIComponent(m[1]); } catch (e) { name = m[1]; } }
    const blob = await r.blob();
    const datei = new File([blob], name, { type: blob.type || "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" });
    if (navigator.canShare && navigator.canShare({ files: [datei] })) {
      try { await navigator.share({ files: [datei], title: name }); return; } catch (e) { if (e.name === "AbortError") return; }
    }
    const a = document.createElement("a");
    a.href = URL.createObjectURL(datei); a.download = name; document.body.append(a); a.click();
    setTimeout(() => { URL.revokeObjectURL(a.href); a.remove(); }, 4000);
  };

  // ---------------- Start ----------------
  window.kglStart = (async () => {
    await laden();
    for (const d of ["/daten", "/tmp"]) if (!dateien.has(d)) { dateien.set(d, { dir: true }); merken(d); }
    const go = new Go();
    const quelle = await echtesFetch("kgl.wasm");
    if (!quelle.ok) throw new Error("Programmdatei konnte nicht geladen werden (" + quelle.status + ").");
    let inst;
    if (WebAssembly.instantiateStreaming && (quelle.headers.get("content-type") || "").includes("wasm")) {
      inst = await WebAssembly.instantiateStreaming(quelle, go.importObject);
    } else {
      inst = await WebAssembly.instantiate(await quelle.arrayBuffer(), go.importObject);
    }
    go.run(inst.instance);
    await bereit;
    const l = document.getElementById("web-laden"); if (l) l.remove();
  })().catch((e) => {
    const l = document.getElementById("web-laden");
    if (l) l.querySelector("p").textContent = "Start fehlgeschlagen: " + e.message + " – bitte Seite neu laden.";
  });

  // Offline und schneller Start: Dateien zwischenspeichern
  if ("serviceWorker" in navigator) addEventListener("load", () => navigator.serviceWorker.register("sw.js").catch(() => { }));
})();
