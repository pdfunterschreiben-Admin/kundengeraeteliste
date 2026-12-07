// Kundengeräteliste – Server für den Online-Abgleich
// Eigenes Apps-Script-Projekt (getrennt vom Server der Service-Mappe).
// Anmeldung: die Service-Mappe-Anmeldung des Rechners (Rechner-ID + E-Mail) wird in deren Tabelle „Nutzer“ geprüft
// (nur lesen). Listen liegen VERSCHLÜSSELT im Drive-Ordner „Kundengeräteliste Server“; die Übersicht im Blatt „Listen“.
// Verschlüsselung: Jede Liste hat einen eigenen Schlüssel, den nur die Programme der freigegebenen Kollegen kennen.
// Er liegt hier nur „verpackt“ mit dem öffentlichen Schlüssel jedes Rechners – der Server kann weder Inhalt noch Titel lesen.
//
// Bereitstellen: Bereitstellen → Neue Bereitstellung → Web-App, Ausführen als: Ich, Zugriff: Jeder.
// Vorher einmal einrichten() im Editor ausführen (Berechtigungen für Tabelle und Drive).

const SM_TABELLE = '1i7jifCaffYGLXdDVSidWPqHbZTkaWhAF6_wVwN3H0NA';  // Tabelle der Service-Mappe (Blatt „Nutzer“)
const DOMAIN = 'schlueter-gabelstapler.de';
const ADMIN_MAILS = ['b.stockey@hotmail.de'];
const ORDNER = 'Kundengeräteliste Server';
const MAX_DATEN = 20 * 1024 * 1024;

function doPost(e) {
  let d;
  try { d = JSON.parse(e.postData.contents); } catch (x) { return out({ ok: false, error: 'Ungültige Anfrage.' }); }
  try {
    const nutzer = anmelden(d);
    if (d.pub) pubMerken(nutzer, d.pub);
    switch (String(d.aktion || '')) {
      case 'hallo': return out({ ok: true, name: nutzer.name, mail: nutzer.mail });
      case 'listen': return out({ ok: true, listen: meineListen(nutzer) });
      case 'holen': return out(holen(nutzer, d));
      case 'speichern': return out(speichern(nutzer, d));
      case 'freigeben': return out(freigeben(nutzer, d));
      case 'verlassen': return out(verlassen(nutzer, d));
      case 'nutzer': return out({ ok: true, nutzer: alleNutzer() });
      case 'schluessel': return out(schluesselAblegen(nutzer, d));
    }
    return out({ ok: false, error: 'Unbekannte Aktion.' });
  } catch (x) {
    return out({ ok: false, error: String(x && x.message || x) });
  }
}

function doGet() { return out({ ok: true, dienst: 'Kundengeräteliste' }); }

function out(o) { return ContentService.createTextOutput(JSON.stringify(o)).setMimeType(ContentService.MimeType.JSON); }

function clean(v, max) { return String(v == null ? '' : v).slice(0, max).trim(); }

// ---------- Anmeldung über die Service-Mappe ----------
function anmelden(d) {
  const id = clean(d.id, 64), mail = clean(d.email, 150).toLowerCase();
  if (!id || !mail) throw new Error('Bitte zuerst in der Service-Mappe anmelden.');
  const cache = CacheService.getScriptCache(), ck = 'n_' + Utilities.base64EncodeWebSafe(Utilities.computeDigest(Utilities.DigestAlgorithm.SHA_256, id + '|' + mail));
  const c = cache.get(ck);
  if (c) return JSON.parse(c);
  const s = SpreadsheetApp.openById(SM_TABELLE).getSheetByName('Nutzer');
  const n = s.getLastRow() - 1;
  if (n < 1) throw new Error('Bitte zuerst in der Service-Mappe anmelden.');
  const v = s.getRange(2, 1, n, 8).getValues();
  for (let i = 0; i < v.length; i++) {
    if (String(v[i][2]) !== id) continue;
    if (String(v[i][1]).trim().toLowerCase() !== mail) break;
    if (String(v[i][7]).trim().toLowerCase() === 'ja') throw new Error('Dein Zugang ist gesperrt.');
    if (String(v[i][6]).trim().toLowerCase() !== 'ja') throw new Error('Deine Anmeldung in der Service-Mappe ist noch nicht freigeschaltet.');
    const nu = { name: String(v[i][0]).trim() || mail, mail: mail };
    cache.put(ck, JSON.stringify(nu), 600);
    return nu;
  }
  throw new Error('Bitte in der Service-Mappe neu anmelden.');
}

function alleNutzer() {
  const s = SpreadsheetApp.openById(SM_TABELLE).getSheetByName('Nutzer');
  const n = s.getLastRow() - 1, seen = {}, outL = [], pubs = allePubs();
  if (n < 1) return outL;
  s.getRange(2, 1, n, 8).getValues().forEach(function (r) {
    const m = String(r[1]).trim().toLowerCase();
    if (!m || seen[m] || String(r[6]).trim().toLowerCase() !== 'ja' || String(r[7]).trim().toLowerCase() === 'ja') return;
    if (!m.endsWith('@' + DOMAIN) && ADMIN_MAILS.indexOf(m) < 0) return;
    seen[m] = true;
    outL.push({ name: String(r[0]).trim(), mail: m, pub: pubs[m] || '' });
  });
  outL.sort(function (a, b) { return a.name.localeCompare(b.name); });
  return outL;
}

// ---------- Öffentliche Schlüssel der Rechner (Blatt „Schlüssel“: E-Mail | Schlüssel | Aktualisiert) ----------
function pubBlatt() {
  const ss = blatt().getParent();
  let s = ss.getSheetByName('Schlüssel');
  if (!s) { s = ss.insertSheet('Schlüssel'); s.appendRow(['E-Mail', 'Öffentlicher Schlüssel', 'Aktualisiert']); s.setFrozenRows(1); }
  return s;
}

function allePubs() {
  const c = CacheService.getScriptCache().get('pubs');
  if (c) return JSON.parse(c);
  const s = pubBlatt(), n = s.getLastRow() - 1, m = {};
  if (n > 0) s.getRange(2, 1, n, 2).getValues().forEach(function (r) { if (r[0]) m[String(r[0]).toLowerCase()] = String(r[1]); });
  CacheService.getScriptCache().put('pubs', JSON.stringify(m), 300);
  return m;
}

function pubMerken(nutzer, pub) {
  pub = clean(pub, 100);
  if (!/^[A-Za-z0-9+\/=]{40,60}$/.test(pub) || allePubs()[nutzer.mail] === pub) return;
  const s = pubBlatt(), n = s.getLastRow() - 1;
  const v = n > 0 ? s.getRange(2, 1, n, 1).getValues() : [];
  for (let i = 0; i < v.length; i++) {
    if (String(v[i][0]).toLowerCase() === nutzer.mail) { s.getRange(i + 2, 2, 1, 2).setValues([[pub, new Date()]]); CacheService.getScriptCache().remove('pubs'); return; }
  }
  s.appendRow([nutzer.mail, pub, new Date()]);
  CacheService.getScriptCache().remove('pubs');
}

// Mitglieder, für die noch kein (passender) verpackter Listen-Schlüssel da ist
function bedarf(e) {
  const pubs = allePubs(), res = [];
  [e.besitzer].concat(e.freigaben).forEach(function (m) {
    const k = e.schluessel[m];
    if (pubs[m] && (!k || k.pub !== pubs[m])) res.push({ mail: m, pub: pubs[m] });
  });
  return res;
}

function meinSchluessel(e, nutzer) {
  const k = e.schluessel[nutzer.mail], p = allePubs()[nutzer.mail];
  return k && k.pub === p ? k.k : '';
}

// verpackte Schlüssel ablegen: { mail: { pub, k } }
function schluesselAblegen(nutzer, d) {
  const lock = LockService.getScriptLock();
  lock.waitLock(20000);
  try {
    const s = blatt(), row = zeileSuchen(s, clean(d.lid, 80));
    if (row < 0) return { ok: false, error: 'Die Liste ist nicht online.' };
    const e = zeileLesen(s, row);
    if (!darf(e, nutzer)) return { ok: false, error: 'Kein Zugriff auf diese Liste.' };
    const mitglieder = [e.besitzer].concat(e.freigaben);
    Object.keys(d.schluessel || {}).forEach(function (m) {
      const x = d.schluessel[m];
      if (mitglieder.indexOf(m) >= 0 && x && /^[A-Za-z0-9+\/=]{20,400}$/.test(String(x.k)) && /^[A-Za-z0-9+\/=]{40,60}$/.test(String(x.pub)))
        e.schluessel[m] = { pub: String(x.pub), k: String(x.k) };
    });
    s.getRange(row, 10).setValue(JSON.stringify(e.schluessel));
    return { ok: true };
  } finally { lock.releaseLock(); }
}

// ---------- Listen-Übersicht ----------
// Spalten: Listen-ID | Titel (verschlüsselt) | Besitzer | Freigaben | Version | Geändert | Geändert von | Datei-ID | Geräte | Schlüssel
function blatt() {
  const p = PropertiesService.getScriptProperties();
  let ss = p.getProperty('tabelle') ? SpreadsheetApp.openById(p.getProperty('tabelle')) : null;
  if (!ss) { einrichten(); ss = SpreadsheetApp.openById(p.getProperty('tabelle')); }
  return ss.getSheetByName('Listen');
}

function ordner() {
  const p = PropertiesService.getScriptProperties();
  return DriveApp.getFolderById(p.getProperty('ordner'));
}

function zeileSuchen(s, lid) {
  const n = s.getLastRow() - 1;
  if (n < 1) return -1;
  const v = s.getRange(2, 1, n, 1).getValues();
  for (let i = 0; i < v.length; i++) if (String(v[i][0]) === lid) return i + 2;
  return -1;
}

function zeileLesen(s, row) {
  const r = s.getRange(row, 1, 1, 10).getValues()[0];
  let sk = {};
  try { sk = JSON.parse(String(r[9] || '{}')); } catch (x) {}
  return { lid: String(r[0]), titel: String(r[1]), besitzer: String(r[2]).toLowerCase(),
    freigaben: String(r[3]).split(/[;,\s]+/).map(function (x) { return x.trim().toLowerCase(); }).filter(String),
    version: Number(r[4]) || 0, geaendert: r[5] instanceof Date ? r[5].toISOString() : String(r[5]), von: String(r[6]), datei: String(r[7]), geraete: Number(r[8]) || 0, schluessel: sk };
}

function darf(e, nutzer) { return e.besitzer === nutzer.mail || e.freigaben.indexOf(nutzer.mail) >= 0; }

function oeffentlich(e, nutzer) {
  const o = { lid: e.lid, titel: e.titel, besitzer: e.besitzer, freigaben: e.freigaben, version: e.version, geaendert: e.geaendert, von: e.von, geraete: e.geraete };
  if (nutzer) { o.meinSchluessel = meinSchluessel(e, nutzer); o.bedarf = bedarf(e); }
  return o;
}

function meineListen(nutzer) {
  const s = blatt(), n = s.getLastRow() - 1, res = [];
  if (n < 1) return res;
  for (let row = 2; row <= n + 1; row++) {
    const e = zeileLesen(s, row);
    if (darf(e, nutzer)) res.push(oeffentlich(e, nutzer));
  }
  return res;
}

function holen(nutzer, d) {
  const s = blatt(), row = zeileSuchen(s, clean(d.lid, 80));
  if (row < 0) return { ok: true, fehlt: true };
  const e = zeileLesen(s, row);
  if (!darf(e, nutzer)) return { ok: false, keinZugriff: true, besitzer: e.besitzer, error: 'Diese Liste hat ' + e.besitzer + ' online gestellt. Bitte um Freigabe bitten.' };
  if (Number(d.version) === e.version) return Object.assign({ ok: true, unveraendert: true }, oeffentlich(e, nutzer));
  const daten = DriveApp.getFileById(e.datei).getBlob().getDataAsString('UTF-8');
  return Object.assign({ ok: true, daten: daten }, oeffentlich(e, nutzer));
}

function speichern(nutzer, d) {
  const lid = clean(d.lid, 80), daten = String(d.daten || '');
  if (!/^[A-Za-z0-9_\-]{6,80}$/.test(lid)) return { ok: false, error: 'Ungültige Listen-ID.' };
  if (!daten || daten.length > MAX_DATEN) return { ok: false, error: 'Liste ist leer oder zu groß.' };
  const lock = LockService.getScriptLock();
  lock.waitLock(20000);
  try {
    const s = blatt(), now = new Date();
    let row = zeileSuchen(s, lid);
    const titel = clean(d.titel, 2000), geraete = Math.max(0, Number(d.geraete) || 0);
    if (row < 0) {
      const f = ordner().createFile(lid + '.kgl', daten, 'text/plain');
      const sk = {}, x = d.schluessel && d.schluessel[nutzer.mail];
      if (x && x.k && x.pub) sk[nutzer.mail] = { pub: String(x.pub), k: String(x.k) };
      s.appendRow([lid, titel, nutzer.mail, '', 1, now, nutzer.name, f.getId(), geraete, JSON.stringify(sk)]);
      return { ok: true, version: 1, neu: true };
    }
    const e = zeileLesen(s, row);
    if (!darf(e, nutzer)) return { ok: false, keinZugriff: true, besitzer: e.besitzer, error: 'Diese Liste hat ' + e.besitzer + ' online gestellt. Bitte um Freigabe bitten.' };
    if (Number(d.basis) !== e.version) return { ok: false, konflikt: true, version: e.version, error: 'Die Liste wurde inzwischen geändert.' };
    DriveApp.getFileById(e.datei).setContent(daten);
    s.getRange(row, 2).setValue(titel || e.titel);
    s.getRange(row, 5, 1, 3).setValues([[e.version + 1, now, nutzer.name]]);
    s.getRange(row, 9).setValue(geraete);
    return { ok: true, version: e.version + 1 };
  } finally { lock.releaseLock(); }
}

function freigeben(nutzer, d) {
  const lock = LockService.getScriptLock();
  lock.waitLock(20000);
  try {
    const s = blatt(), row = zeileSuchen(s, clean(d.lid, 80));
    if (row < 0) return { ok: false, error: 'Die Liste ist noch nicht online.' };
    const e = zeileLesen(s, row);
    if (!darf(e, nutzer)) return { ok: false, error: 'Kein Zugriff auf diese Liste.' };
    let neu = (d.mails || []).map(function (m) { return clean(m, 150).toLowerCase(); })
      .filter(function (m) { return /^[a-z0-9.\-_]+@/.test(m) && (m.endsWith('@' + DOMAIN) || ADMIN_MAILS.indexOf(m) >= 0) && m !== e.besitzer; });
    if (e.besitzer !== nutzer.mail) {
      // Mitglieder dürfen nur hinzufügen
      neu = e.freigaben.concat(neu);
    }
    const uniq = neu.filter(function (m, i) { return neu.indexOf(m) === i; });
    s.getRange(row, 4).setValue(uniq.join('; '));
    e.freigaben = uniq;
    return { ok: true, liste: oeffentlich(e, nutzer) };
  } finally { lock.releaseLock(); }
}

// Besitzer: Liste vom Server nehmen (Datei in den Papierkorb). Mitglied: eigene Freigabe entfernen.
function verlassen(nutzer, d) {
  const lock = LockService.getScriptLock();
  lock.waitLock(20000);
  try {
    const s = blatt(), row = zeileSuchen(s, clean(d.lid, 80));
    if (row < 0) return { ok: true };
    const e = zeileLesen(s, row);
    if (e.besitzer === nutzer.mail) {
      try { DriveApp.getFileById(e.datei).setTrashed(true); } catch (x) {}
      s.deleteRow(row);
      return { ok: true, geloescht: true };
    }
    s.getRange(row, 4).setValue(e.freigaben.filter(function (m) { return m !== nutzer.mail; }).join('; '));
    return { ok: true };
  } finally { lock.releaseLock(); }
}

// Einmal im Editor ausführen: legt Tabelle und Ordner an und fragt die Berechtigungen ab.
function einrichten() {
  const p = PropertiesService.getScriptProperties();
  if (!p.getProperty('ordner')) {
    const it = DriveApp.getFoldersByName(ORDNER);
    p.setProperty('ordner', (it.hasNext() ? it.next() : DriveApp.createFolder(ORDNER)).getId());
  }
  if (!p.getProperty('tabelle')) {
    const ss = SpreadsheetApp.create('Kundengeräteliste Server – Listen');
    const s = ss.getSheets()[0];
    s.setName('Listen');
    s.appendRow(['Listen-ID', 'Titel (verschlüsselt)', 'Besitzer', 'Freigaben', 'Version', 'Geändert', 'Geändert von', 'Datei-ID', 'Geräte', 'Schlüssel (verpackt)']);
    s.setFrozenRows(1);
    DriveApp.getFileById(ss.getId()).moveTo(DriveApp.getFolderById(p.getProperty('ordner')));
    p.setProperty('tabelle', ss.getId());
  }
  // Zugriff auf die Tabelle der Service-Mappe prüfen
  const n = SpreadsheetApp.openById(SM_TABELLE).getSheetByName('Nutzer');
  if (!n) throw new Error('Blatt „Nutzer“ der Service-Mappe nicht gefunden.');
  Logger.log('Eingerichtet. Nutzer in der Service-Mappe: ' + (n.getLastRow() - 1));
}
