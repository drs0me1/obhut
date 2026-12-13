/* Konsol's Bağlantı section (generation 3, docs/nesil-3.md; DD-258) in the committed build under Data/console/yeni, with
   the production CSP and fixtures of WireGuard's built-in routes (/api/konsol/wireguard, DD-271;
   panel/master_wireguard.py), the local names (/api/konsol/adlar) and the settings transaction (DD-275) that change
   as the page asks (yeni-harness.cjs). The tabs (Tailscale first, WireGuard, Yerel adlar; ?sekme= in the address).
   Tailscale: the node's state from Sistem → Sağlık's "tailscale" check in words, its tailnet addresses, Konsol's and
   qBittorrent's names, the admin console's links opening outside. WireGuard (#/baglanti?sekme=wireguard, its networks as
   ?ag=): networks as tabs, devices (on/off, QR, profile, DNS and keepalive, delete), adding a device (numbers sent
   as integers), the network's name and default DNS with its revision: immediate as before. Starting and stopping
   WireGuard, adding, opening, closing, removing and regenerating a network go through the settings plan with the
   state's revizyon and their exact bodies: an opening waits for the 60 s confirmation in the pending banner, a
   closing commits at once, removing and regenerating need the typed word (sent as onay). WireGuard off after
   install ("Aç" creates the first network), turned off ("Aç"), a pending change holding the planned actions,
   master-wg not answering (Sistem → Sağlık); polling only while shown and visible. QR codes and profiles are
   fetched only on a click, with cache "no-store", and their object URLs are revoked. The chosen network's card
   (state, switch, port, addresses, DNS, "Ağ ayarları") sits above its devices' card ("Cihaz ekle"). Yerel adlar:
   the managed names read-only with their owner, the operator's records added, edited, switched and deleted as a
   draft → plan → apply (committed at once) with their exact bodies, forwarding to a provider or the operator's
   servers, a refused plan, the local domain through the plan with the 300 s confirmation only from the new
   address. Fails on any console error, CSP violation or page error. Never contacts a server.
   PLAYWRIGHT_MODULE="$(npm root -g)/playwright" node Data/tests/yeni-wireguard-ui.cjs */
const assert = require("node:assert/strict");

// ---- fixtures: documentation values only (RFC 5737/6598 addresses, example names)
const NOW = 1791845000;
const CF = "1.1.1.1, 1.0.0.1, 2606:4700:4700::1001";
const QUAD9 = "9.9.9.9, 149.112.112.112, 2620:fe::fe";
const ADGUARD = "94.140.14.14, 94.140.15.15, 2a10:50c0::ad1:ff";
const REV = (c) => c.repeat(64);
// A 1×1 PNG: the page shows the QR from a blob URL and revokes it once the image is decoded.
const PNG = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==", "base64");
const peer = (o) => ({ name: "", ipv4: "", ipv6: "", handshake: 0, rx: 0, tx: 0, profile: true, dns: CF, provider: "Cloudflare", keepalive: 21, mtu: 1420,
  enabled: true, online: false, active_at: null, ...o });
const net = (i, o) => ({ iface: `wg${i}`, port: 61001, server4: `10.8.${i}.1`, subnet4: `10.8.${i}.0/24`, server6: `fd42:8:${i}::1`, subnet6: `fd42:8:${i}::/64`,
  dns: CF, label: "", active: true, count: 0, revision: REV(String(i)), peers: [], ...o });
function networks() {
  return [
    net(0, { count: 3, peers: [
      peer({ name: "iphone", ipv4: "10.8.0.2", ipv6: "fd42:8:0::2", handshake: NOW - 30, rx: 52428800, tx: 10485760, online: true, active_at: NOW - 5 }),
      peer({ name: "macbook", ipv4: "10.8.0.3", ipv6: "fd42:8:0::3", handshake: NOW - 3600, rx: 2048, tx: 1024, dns: QUAD9, provider: "Quad9", keepalive: 25 }),
      peer({ name: "tv", ipv4: "10.8.0.4", ipv6: "fd42:8:0::4", handshake: NOW - 90000, enabled: false, keepalive: 0 })] }),
    net(1, { port: 61020, label: "Misafir", dns: ADGUARD, active: false, count: 1, peers: [
      peer({ name: "misafir-tel", ipv4: "10.8.1.2", ipv6: "fd42:8:1::2", dns: ADGUARD, provider: "AdGuard" })] }),
  ];
}
const wg = { state: null };
// Sistem → Sağlık's Tailscale check, the one the Tailscale tab shows.
const TS_CHECK = { id: "tailscale", name: "Tailscale", status: "ok", detail: "çalışıyor · çevrimiçi · anahtar 120 gün sonra doluyor" };
const EXIT_CHECK = { id: "exitnode", name: "Exit node", status: "ok", detail: "Onaylı" };
// The local names (GET /api/konsol/adlar): Konsol's (IPv4 and IPv6), the download service's, the shares', a base name
// other than Konsol's, and one record of the operator's.
const names = () => ({ revizyon: "rev-1", alan: "ev", hatalar: [],
  adlar: [
    { ad: "panel.ev", aile: 4, hedef: "tailscale", kaynak: "base" },
    { ad: "panel.ev", aile: 6, hedef: "fd7a:115c:a1e0::2", kaynak: "base" },
    { ad: "indir.ev", aile: 4, hedef: "tailscale", kaynak: "indirme" },
    { ad: "paylas.ev", aile: 4, hedef: "tailscale", kaynak: "paylasim" },
    { ad: "sunucu.ev", aile: 4, hedef: "tailscale", kaynak: "base" }],
  kayitlar: [{ name: "yazici.ev", target: "192.0.2.40", enabled: true }], yonlendirme: true, sunucular: ["1.1.1.1", "1.0.0.1"] });
function reset(o = {}) {
  // The server's offer for a new network (master_wireguard.suggest_port): the default port for the first one,
  // else the first free port from 61020 (wg1 holds 61020 in the fixture).
  const nets = o.networks ?? networks();
  wg.state = { kurulu: true, durduruldu: false, endpoint: "203.0.113.10", max: 10, reserved: [22, 53, 80, 443, 41641, 61010],
    defaults: { dns: CF, keepalive: 21, mtu: 1420, port: nets.length ? 61021 : 61001 },
    now: NOW, active_window: 45, networks: nets, revizyon: "rev-wg", ...o };
}
reset();

const data = {
  kaynaklar: { host: "sunucu", version: "2026.08.06-v2-248", surum: "1.1.0", domain: "ev", os: "Debian GNU/Linux 13 (trixie)", kernel: "6.12.0", uptime: 432000,
    cores: 4, read_at: NOW, sampled_at: NOW, cpu: 2.0, mem: { total: 8375186227, used: 696254464 },
    net: { wan: "203.0.113.10", wan6: "", iface: "eth0", tailscale: "100.64.0.2", tailscale6: "fd7a:115c:a1e0::2" }, root: "/srv", disk: { total: 269186688614, free: 255550000000 } },
  saglik: { status: "ok", read_at: NOW - 60, checks: [TS_CHECK, EXIT_CHECK] },
  guncelleme: { kurulu: "2026.08.06-v2-248", kurulu_surum: "1.1.0", son: "2026.08.06-v2-248", son_surum: "1.1.0", commit: "0".repeat(40), yeni: false,
    denetlendi: NOW, hata: "", is: { durum: "tamam", hedef: "", mesaj: "", bitis: 0, asama: "" }, baslatilabilir: true },
  bekleyen: { bekleyen: null },
  etkinlik: { items: [] },
  adlar: names(),
  git: { adres: "http://git.ev", durum: "active", imaj: "registry.example/gitea@sha256:" + "c".repeat(64), surum: "1.0.0", depolar: 11 },
  tunel: { merkez: { version: "79cf36f85b31", hub_url: "wss://203.0.113.10:443", fingerprint: "sha256:ab", started_at: "2026-12-12T00:00:00Z",
    dist_available: true, agents_registered: 0, agents_online: 0, server_agent: "obhut", server_targets: ["127.0.0.1:62110"] }, ajanlar: [], kurallar: [] },
};

let expectedFailures = [];
const h = require("./yeni-harness.cjs").create({ name: "konsol-yeni-wireguard-ui", url: process.env.KONSOL_URL || "http://127.0.0.1:8772", data,
  expected: () => expectedFailures });
const { base, waitFor, newPage, push, count, noHorizontalScroll, styleAttributes, shot } = h;

// ---- WireGuard's routes, changing as asked. Like the route table, a number sent as text is refused.
const BASE = "/api/konsol/wireguard";
const nets = () => wg.state.networks;
const netOf = (iface) => nets().find((n) => n.iface === iface);
const notInt = (...values) => values.some((v) => !Number.isInteger(v));
const refused = { status: 400, body: { error: "sayı bekleniyordu" } };
h.handlers[BASE + "/state"] = ({ method }) => (method === "GET" ? { body: JSON.parse(JSON.stringify(wg.state)) } : undefined);
const forced = [];  // replies for the next POSTs to /api/konsol/wireguard

// ---- the settings transaction's WireGuard section (DD-275): plan, apply, confirm, roll back
const OPENING = ["baslat", "ag-ekle", "ag-ac"];
const TYPED = ["ag-kaldir", "yeniden-uret"];
const TYPED_TEXT = "Bu işlem geri alınamaz; uygulamak için onayla yazın.";
const plan = (o = {}) => ({ revizyon: "rev-wg", onay_sn: 0, degisiklikler: [], etkiler: [], uyarilar: [], uygulanabilir: true, ...o });
const item = (islem, nesne, once, sonra) => ({ alan: "wireguard", islem, nesne, once, sonra });
function wgPlan(w) {
  const typedMissing = TYPED.includes(w.eylem) && w.onay !== "onayla";
  const timed = OPENING.includes(w.eylem);
  const items = {
    baslat: [item("ac", "WireGuard", "kapalı", "açık")],
    durdur: [item("kapat", "WireGuard", "açık", "kapalı")],
    "ag-ekle": [item("ekle", "WireGuard ağı", null, `UDP ${w.ag?.port}`)],
    "ag-ac": [item("ac", `WireGuard ağı ${w.iface}`, "kapalı", "açık")],
    "ag-kapat": [item("kapat", `WireGuard ağı ${w.iface}`, "açık", "kapalı")],
    "ag-kaldir": [item("kaldir", `WireGuard ağı ${w.iface}`, "UDP", null)],
    "yeniden-uret": [item("degistir", `WireGuard ağı ${w.iface} · sunucu anahtarı`, "mevcut anahtar", "yeni anahtar")],
  }[w.eylem];
  const uyarilar = [];
  if (!timed) uyarilar.push({ seviye: "warn", metin: "Onay beklemeden hemen kalıcı olur; bağlı cihazların bağlantısı kopar." });
  if (typedMissing) uyarilar.push({ seviye: "bad", metin: TYPED_TEXT });
  if (timed) uyarilar.push({ seviye: "info", metin: "Uygulandıktan sonra 60 saniye içinde onaylamazsanız kendiliğinden geri alınır." });
  return plan({ onay_sn: timed ? 60 : 0, degisiklikler: items, etkiler: ["Güvenlik duvarı yeniden kurulur."], uyarilar, uygulanabilir: !typedMissing });
}
const stale = () => ({ status: 409, body: { error: "Ayarlar değişmiş. Yenileyip yeniden inceleyin." } });
let undo = null;  // the rollback of the pending opening
function wgApply(w) {
  const n = w.iface ? netOf(w.iface) : null;
  switch (w.eylem) {
    case "baslat":
      wg.state.durduruldu = false;
      return () => (wg.state.durduruldu = true);
    case "durdur":
      wg.state.durduruldu = true;
      return null;
    case "ag-ekle": {
      const used = new Set(nets().map((x) => x.iface));
      let i = 0;
      while (used.has(`wg${i}`)) i += 1;
      nets().push(net(i, { port: w.ag.port, dns: w.ag.dns, label: w.ag.label ?? "" }));
      return () => (wg.state.networks = nets().filter((x) => x.iface !== `wg${i}`));
    }
    case "ag-ac":
      n.active = true;
      return () => (n.active = false);
    case "ag-kapat":
      n.active = false;
      return null;
    case "ag-kaldir":
      wg.state.networks = nets().filter((x) => x !== n);
      return null;
    default:
      n.peers = [];
      return null;
  }
}
// The local names and the local domain (master_settings.py: dns, domain); the plan's items as the server words them.
const dnsItem = (islem, nesne, once, sonra) => ({ alan: "dns", islem, nesne, once, sonra });
const answer = (r) => (r.target === "tailscale" ? "Tailscale adresi" : r.target) + (r.enabled ? "" : " · kapalı");
const forwarding = (on, servers) => (on ? "Üst DNS: " + servers.join(", ") : "Yanıtlanmaz");
function namesPlan(body) {
  if (body.domain) {
    return plan({ revizyon: data.adlar.revizyon, onay_sn: 300, degisiklikler: [{ alan: "alan-adi", islem: "degistir", nesne: "Yerel alan adı", once: "ev", sonra: body.domain }],
      etkiler: ["dnsmasq yeniden başlar; yerel adlar birkaç saniye yanıt vermeyebilir.", "Caddy ve dosya servisleri yeni adla yeniden başlar."],
      uyarilar: [{ seviye: "warn", metin: `Değişikliği 5 dakika içinde yeni adresten onaylayın: panel.${body.domain}.` }] });
  }
  const was = data.adlar.kayitlar, now = body.dns.records;
  const items = now.map((r) => {
    const old = was.find((x) => x.name === r.name);
    if (!old) return dnsItem("ekle", r.name, null, answer(r));
    return JSON.stringify(old) === JSON.stringify(r) ? null : dnsItem("degistir", r.name, answer(old), answer(r));
  }).filter(Boolean);
  for (const old of was.filter((x) => !now.some((r) => r.name === x.name))) items.push(dnsItem("kaldir", old.name, answer(old), null));
  const before = forwarding(data.adlar.yonlendirme, data.adlar.sunucular), after = forwarding(body.dns.forward, body.dns.servers);
  if (before !== after) items.push(dnsItem("degistir", "Dış adlar", before, after));
  return plan({ revizyon: data.adlar.revizyon, degisiklikler: items, etkiler: ["dnsmasq yeniden başlar; yerel adlar birkaç saniye yanıt vermeyebilir."] });
}
function namesApply(body) {
  if (body.domain) return { body: { pending: { id: "p-alan", phase: "awaiting", seconds: 300, domain: { old: "ev", new: body.domain } } } };
  Object.assign(data.adlar, { revizyon: "rev-" + (h.requests.length + 1), kayitlar: body.dns.records, yonlendirme: body.dns.forward, sunucular: body.dns.servers });
  return { body: { pending: null, committed: true } };
}
const isNames = (body) => Boolean(body.dns || body.domain);
// DD-305: Genel ad. A name is accepted only when it resolves to the server (the backend asks DNS; here a fixed table).
const genel = { ad: "", wan: "203.0.113.7", cozum: [], dogru: false };
const DNS = { "tunnel.example.com": ["203.0.113.7"], "eski.example.com": ["198.51.100.1"] };
const genelPosts = [];
h.handlers["/api/konsol/genel-ad"] = ({ method, body }) => {
  if (method === "GET") return { body: { ...genel } };
  if (method !== "POST") return undefined;
  genelPosts.push(body);
  const ad = body.ad.trim().toLowerCase().replace(/\.$/, "");
  if (ad && !(DNS[ad] || []).includes(genel.wan)) {
    return { status: 400, body: { error: `${ad} bu sunucunun genel IPv4 adresini göstermiyor (${(DNS[ad] || []).join(", ") || "kayıt yok"}).` } };
  }
  const degisti = ad !== genel.ad;
  Object.assign(genel, { ad, cozum: ad ? DNS[ad] : [], dogru: Boolean(ad) });
  return { body: { ...genel, degisti, profiller: degisti ? 2 : 0 } };
};

h.handlers["/api/konsol/ayarlar/plan"] = ({ method, body }) => {
  if (method !== "POST") return undefined;
  if (forced.length) return forced.shift();
  if (isNames(body)) return body.revision === data.adlar.revizyon ? { body: namesPlan(body) } : stale();
  if (!body.wireguard) return { status: 400, body: { error: "fixture" } };
  return body.revision === wg.state.revizyon ? { body: wgPlan(body.wireguard) } : stale();
};
h.handlers["/api/konsol/ayarlar/uygula"] = ({ method, body }) => {
  if (method !== "POST") return undefined;
  if (forced.length) return forced.shift();
  if (isNames(body)) return body.revision === data.adlar.revizyon ? namesApply(body) : stale();
  if (body.revision !== wg.state.revizyon) return stale();
  const w = body.wireguard;
  if (TYPED.includes(w.eylem) && w.onay !== "onayla") return { status: 400, body: { error: TYPED_TEXT } };
  const back = wgApply(w);
  wg.state.revizyon = "rev-wg" + h.requests.length;
  if (!OPENING.includes(w.eylem)) return { body: { pending: null, committed: true } };
  undo = back;
  return { body: { pending: { id: "p-wg", phase: "awaiting", seconds: 60, wireguard: { eylem: w.eylem, iface: w.iface ?? null } } } };
};
h.handlers["/api/konsol/ayarlar/onayla"] = ({ method }) => (method === "POST" ? ((undo = null), { body: { ok: true } }) : undefined);
h.handlers["/api/konsol/ayarlar/geri-al"] = ({ method }) => {
  if (method !== "POST") return undefined;
  undo?.();
  undo = null;
  return { body: { ok: true } };
};
h.dynamic.push([/^\/api\/konsol\/wireguard\/nets\/(wg\d)\/(ayarlar|peers)$/, ({ method, body }, m) => {
  if (method !== "POST") return undefined;
  if (forced.length) return forced.shift();
  const n = netOf(m[1]);
  if (!n) return { status: 400, body: { error: "geçersiz arayüz" } };
  switch (m[2]) {
    case "ayarlar":
      if (body.revision !== n.revision) return { status: 409, body: { error: "Ağ ayarları değişmiş; pencereyi kapatıp yeniden açın" } };
      Object.assign(n, { dns: body.dns, label: body.label, revision: REV("e") });
      return { body: { iface: n.iface, dns: body.dns, label: body.label } };
    default: {
      if (notInt(body.keepalive, body.mtu)) return refused;
      const ipv4 = `10.8.${n.iface.slice(2)}.${n.peers.length + 2}`;
      n.peers.push(peer({ name: body.name, ipv4, ipv6: `fd42:8:${n.iface.slice(2)}::${n.peers.length + 2}`, dns: body.dns, keepalive: body.keepalive, mtu: body.mtu,
        provider: body.dns === ADGUARD ? "AdGuard" : "Özel" }));
      return { status: 201, body: { name: body.name, ipv4 } };
    }
  }
}]);
h.dynamic.push([/^\/api\/konsol\/wireguard\/nets\/(wg\d)\/peers\/([^/]+)\/(remove|durum|keepalive|dns|qr\.png|profile)$/, ({ method, body }, m) => {
  const n = netOf(m[1]);
  const name = decodeURIComponent(m[2]);
  const p = n?.peers.find((x) => x.name === name);
  if (!p) return { status: 404, body: { error: "peer yok" } };
  if (method === "GET" && m[3] === "qr.png") return { contentType: "image/png", body: PNG, headers: { "Content-Disposition": `attachment; filename="${name}.png"` } };
  if (method === "GET" && m[3] === "profile") {
    return { contentType: "text/plain; charset=utf-8", body: `[Interface]\nAddress = ${p.ipv4}/32\nPrivateKey = fixture\n`,
      headers: { "Content-Disposition": `attachment; filename="${name}.conf"` } };
  }
  if (method !== "POST") return undefined;
  if (forced.length) return forced.shift();
  if (m[3] === "keepalive" && notInt(body.keepalive)) return refused;
  if (m[3] === "remove") n.peers = n.peers.filter((x) => x !== p);
  else if (m[3] === "durum") p.enabled = body.on;
  else if (m[3] === "keepalive") p.keepalive = body.keepalive;
  else p.dns = body.dns;
  return { body: { ok: true } };
}]);

// ---- helpers
const url = (hash) => new URL("/" + hash, base).href;
const WG = "#/baglanti?sekme=wireguard";
const queryOf = async (page) => new URLSearchParams((await page.evaluate(() => location.hash)).split("?")[1] ?? "");
const wgPosts = (suffix) => h.requests.filter((r) => r.method === "POST" && r.path === BASE + suffix).map((r) => r.body);
const wgGets = (suffix) => h.requests.filter((r) => r.method === "GET" && r.path.startsWith(BASE) && r.path.endsWith(suffix)).length;
const states = () => h.requests.filter((r) => r.method === "GET" && r.path === BASE + "/state").length;
const lastWg = (suffix) => wgPosts(suffix).at(-1);
const settingsPosts = (action) => h.requests.filter((r) => r.method === "POST" && r.path === "/api/konsol/ayarlar/" + action).map((r) => r.body);
const lastSettings = (action) => settingsPosts(action).at(-1);
/** The open plan sheet's plan, once it is shown; returns the planned body. */
async function planned(sheet) {
  await sheet.getByTestId("plan").waitFor();
  return lastSettings("plan");
}
async function noStyles(page, where) {
  assert.deepEqual(await styleAttributes(page), [], "no style attributes: " + where);
}
/** Whether leaving the page now would ask first (the leave guard's beforeunload handler). */
const guarded = (page) => page.evaluate(() => {
  const event = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(event);
  return event.defaultPrevented;
});
// Records the secret downloads' fetch options and the object URLs made and revoked (an init script, outside the CSP).
async function spy(page) {
  await page.addInitScript(() => {
    window.__secrets = [];
    window.__urls = { made: [], revoked: [] };
    const original = window.fetch;
    window.fetch = function (input, init) {
      const address = typeof input === "string" ? input : input.url;
      if (/\/api\/konsol\/wireguard\/.*\/(qr\.png|profile)$/.test(address)) window.__secrets.push({ address, cache: init && init.cache });
      return original.apply(this, arguments);
    };
    const make = URL.createObjectURL.bind(URL), revoke = URL.revokeObjectURL.bind(URL);
    URL.createObjectURL = (blob) => {
      const made = make(blob);
      window.__urls.made.push(made);
      return made;
    };
    URL.revokeObjectURL = (address) => {
      window.__urls.revoked.push(address);
      revoke(address);
    };
  });
}
const secrets = (page) => page.evaluate(() => window.__secrets);
const objectUrls = (page) => page.evaluate(() => window.__urls);
async function open(options = {}, clock = false) {
  const page = await newPage(options, { clock });
  await spy(page);
  return page;
}
const panel = (page) => page.locator(".modal-sheet");

(async () => {
  h.checkBuild();
  await h.start();
  try {
    // ================= networks as tabs, the network card and its devices
    let page = await open();
    await page.goto(url(WG));
    const tab = page.getByTestId("wireguard");
    // Bağlantı's second tab (generation 3): the head names the section and its sidebar entry is the current page.
    assert.equal(await page.locator("main h1").innerText(), "Bağlantı");
    assert.equal(await page.getByRole("tab", { selected: true }).first().innerText(), "WireGuard");
    assert.deepEqual(await page.locator('.sidebar .nav-item[aria-current="page"] .nav-label').allInnerTexts(), ["Bağlantı"]);
    const netTabs = tab.getByRole("tablist", { name: "WireGuard ağları" }).getByRole("tab");
    await netTabs.first().waitFor();
    assert.deepEqual(await netTabs.evaluateAll((ts) => ts.map((t) => [t.querySelector(".tab-label").textContent, t.querySelector(".tab-hint").textContent])),
      [["wg0 · Ana ağ", "1/3 bağlı · UDP 61001"], ["wg1 · Misafir", "Kapalı · UDP 61020"]]);
    // "Ağ ekle" follows the last network's tab (it moves on with each network); WireGuard'ı kapat keeps to the right.
    // No strip overflows downwards (a 1 px overflow showed a scroll bar beside the tabs).
    const strip = await page.evaluate(() => {
      const box = (s) => document.querySelector(s).getBoundingClientRect();
      const tabs = [...document.querySelectorAll('[data-testid="wireguard"] [role="tab"]')];
      return { lastTab: tabs.at(-1).getBoundingClientRect().right, add: box('[data-testid="wg-add-net"]').left,
        stop: box('[data-testid="wg-stop"]').right, bar: box('[data-testid="wireguard"] .tabs-bar').right,
        overflowing: [...document.querySelectorAll(".tablist")].filter((l) => l.scrollHeight > l.clientHeight).length };
    });
    assert(strip.add - strip.lastTab >= 0 && strip.add - strip.lastTab <= 16, `Ağ ekle beside the last network (${strip.add - strip.lastTab}px)`);
    assert(strip.bar - strip.stop <= 1, "WireGuard'ı kapat at the strip's right end");
    assert.equal(strip.overflowing, 0, "no tab strip overflows downwards");
    const card = tab.locator(".wg-net");
    const view = tab.locator(".wg-view");
    assert.equal(await card.locator("h2").innerText(), "wg0 · Ana ağ");
    assert.equal(await card.locator(".wg-net-title .meter-note").innerText(), "UDP 61001 · 10.8.0.0/24 · Yalnız internet");
    assert.equal(await card.getByTestId("wg-net-state").innerText(), "Çalışıyor");
    assert.deepEqual(await card.getByTestId("wg-summary").locator("dt").allInnerTexts(), ["Port", "Ağ", "Sunucu", "DNS", "Cihaz"]);
    assert.deepEqual(await card.getByTestId("wg-summary").locator("dd").allInnerTexts(),
      ["203.0.113.10:61001/udp · açık", "10.8.0.0/24", "10.8.0.1", "Cloudflare", "1 / 3 bağlı · 1 kapalı"]);
    const devicesCard = view.getByTestId("wg-devices");
    assert.equal(await devicesCard.locator("h3").innerText(), "Cihazlar");
    const row = (name) => devicesCard.locator(`tr[data-cihaz="${name}"]`);
    assert.deepEqual(await devicesCard.getByTestId("device-state").allInnerTexts(), ["Bağlı", "Boşta", "Kapalı"]);
    assert.equal(await row("iphone").locator(".cell-sub").innerText(), "DNS Cloudflare · keepalive 21 sn");
    assert.equal(await row("macbook").locator(".cell-sub").innerText(), "DNS Quad9 · keepalive 25 sn");
    assert.equal(await row("tv").locator(".cell-sub").innerText(), "DNS Cloudflare · keepalive kapalı");
    assert.equal(await row("iphone").locator('td[data-label="Adres"]').innerText(), "10.8.0.2\nfd42:8:0::2");
    assert.deepEqual(await devicesCard.locator('td[data-label="Son görülme"]').allInnerTexts(), ["az önce", "60 dakika önce", "—"]);
    assert.equal(await row("iphone").locator(".traffic").innerText(), "↓ 50 MB\n↑ 10 MB");
    assert.equal(wgGets("qr.png") + wgGets("/profile"), 0, "no secret is read before a click");
    await noStyles(page, "wireguard");
    assert(await noHorizontalScroll(page));
    await shot(page, "1440-light-wireguard.png", true);
    // The selected network is in the address and survives a reload.
    await netTabs.nth(1).click();
    await page.waitForURL((u) => u.hash === WG + "&ag=wg1");
    await card.locator("h2").filter({ hasText: "wg1 · Misafir" }).waitFor();
    await card.getByTestId("wg-off").waitFor();
    assert.equal(await card.getByTestId("wg-net-state").innerText(), "Kapalı");
    assert.deepEqual(await devicesCard.getByTestId("device-state").allInnerTexts(), ["Ağ kapalı"]);
    assert(await devicesCard.getByRole("switch", { name: "misafir-tel bağlantısı" }).isDisabled(), "devices of a stopped network wait");
    assert.deepEqual(await card.getByTestId("wg-summary").locator("dd").allInnerTexts(),
      ["203.0.113.10:61020/udp · dinlenmiyor", "10.8.1.0/24", "10.8.1.1", "AdGuard", "1 cihaz · bağlanamaz"]);
    await page.reload();
    await card.locator("h2").filter({ hasText: "wg1 · Misafir" }).waitFor();
    await shot(page, "1440-light-wireguard-kapali.png", true);
    // Turning a network on is planned and waits for the confirmation; turning it off commits at once.
    await card.getByRole("switch", { name: "wg1 ağı açık" }).click();
    let plans = page.getByRole("dialog", { name: "wg1 · Misafir açılsın mı?" });
    let body = await planned(plans);
    assert.deepEqual(body, { revision: "rev-wg", wireguard: { eylem: "ag-ac", iface: "wg1" } });
    assert.match(await plans.getByTestId("plan-window").innerText(), /Süreli onay: uygulandıktan sonra 1:00 içinde onaylamazsanız/);
    assert.deepEqual(await plans.locator(".plan-group[data-alan] .plan-title").allInnerTexts(), ["WireGuard"]);
    assert.equal(await plans.getByTestId("apply").innerText(), "Ağı aç");
    await shot(page, "1440-light-wireguard-ag-ac-plan.png");
    await plans.getByTestId("apply").click();
    await plans.waitFor({ state: "detached" });
    assert.deepEqual(lastSettings("uygula"), body, "apply sends the planned body unchanged");
    await tab.getByTestId("wg-note").filter({ hasText: "wg1 açıldı: UDP 61020 dinleniyor, cihazlar birkaç saniye içinde bağlanır; 60 saniye içinde yukarıdaki banttan onaylayın." }).waitFor();
    await card.getByTestId("wg-off").waitFor({ state: "detached" });
    const pending = page.locator(".pending");
    await pending.waitFor();
    await page.getByTestId("countdown").filter({ hasText: /^(1:00|0:59)$/ }).waitFor();
    assert.equal(await pending.getByTestId("pending-title").innerText(), "Bekleyen değişiklik: wg1 ağını aç", "the banner names the WireGuard action");
    // A pending change holds every planned action; devices still change.
    await tab.getByTestId("wg-locked").waitFor();
    for (const id of ["wg-add-net", "wg-stop"]) assert(await tab.getByTestId(id).isDisabled(), id);
    assert(await card.getByRole("switch", { name: "wg1 ağı açık" }).isDisabled());
    assert(await view.getByTestId("wg-add-device").isEnabled(), "devices are not settings changes");
    await shot(page, "1440-light-wireguard-bekliyor.png");
    await pending.getByTestId("pending-confirm").click();
    await pending.waitFor({ state: "detached" });
    assert.deepEqual(lastSettings("onayla"), { id: "p-wg" });
    await tab.getByTestId("wg-locked").waitFor({ state: "detached" });
    await card.getByRole("switch", { name: "wg1 ağı açık" }).click();
    plans = page.getByRole("dialog", { name: "wg1 · Misafir kapatılsın mı?" });
    body = await planned(plans);
    assert.match(await plans.getByTestId("wg-action-list").innerText(), /Bu ağdaki 1 cihaz bağlanamaz/);
    assert.equal(await plans.getByTestId("plan-window").innerText(), "Hemen kaydedilir; onay beklenmez.");
    const applied = settingsPosts("uygula").length;
    await plans.getByRole("button", { name: "Vazgeç" }).click();
    await plans.waitFor({ state: "detached" });
    assert.equal(settingsPosts("uygula").length, applied, "nothing applied on Vazgeç");
    await card.getByRole("switch", { name: "wg1 ağı açık" }).click();
    body = await planned(plans);
    assert.deepEqual(body, { revision: wg.state.revizyon, wireguard: { eylem: "ag-kapat", iface: "wg1" } }, "the revision after the opening, read again");
    assert.notEqual(body.revision, "rev-wg");
    await plans.getByTestId("apply").click();
    await plans.waitFor({ state: "detached" });
    assert.deepEqual(lastSettings("uygula"), body);
    await tab.getByTestId("wg-note").filter({ hasText: "wg1 kapatıldı: 1 cihazın bağlantısı kesildi." }).waitFor();
    assert.equal(await page.locator(".pending").count(), 0, "a closing does not wait");
    await card.getByTestId("wg-off").waitFor();
    // The "Ağı aç" button of a closed network plans the same opening; a stale page is refused.
    wg.state.revizyon = "rev-wg-baska";
    expectedFailures = ["/api/konsol/ayarlar/plan"];
    await card.getByTestId("wg-net-open").click();
    plans = page.getByRole("dialog", { name: "wg1 · Misafir açılsın mı?" });
    await plans.getByTestId("plan-error").filter({ hasText: "Ayarlar değişmiş. Yenileyip yeniden inceleyin." }).waitFor();
    assert(await plans.getByTestId("apply").isDisabled());
    await plans.getByRole("button", { name: "Vazgeç" }).click();
    await plans.waitFor({ state: "detached" });
    expectedFailures = [];
    await page.reload();
    await card.locator("h2").filter({ hasText: "wg1 · Misafir" }).waitFor();
    await card.getByTestId("wg-net-open").click();
    body = await planned(plans);
    assert.deepEqual(body, { revision: "rev-wg-baska", wireguard: { eylem: "ag-ac", iface: "wg1" } }, "the revision the page read");
    await plans.getByRole("button", { name: "Vazgeç" }).click();
    await plans.waitFor({ state: "detached" });

    // A device on or off at once.
    await netTabs.first().click();
    await card.locator("h2").filter({ hasText: "wg0 · Ana ağ" }).waitFor();
    await row("tv").getByRole("switch", { name: "tv bağlantısı" }).click();
    await waitFor(() => wgPosts("/nets/wg0/peers/tv/durum").length === 1, "device on");
    assert.deepEqual(lastWg("/nets/wg0/peers/tv/durum"), { on: true });
    await tab.getByTestId("wg-note").filter({ hasText: "tv açıldı: cihaz birkaç saniye içinde kendiliğinden bağlanır." }).waitFor();
    await row("tv").getByRole("switch", { name: "tv bağlantısı", checked: true }).waitFor();

    // ================= the QR code and the profile: fetched on a click, never cached, URLs revoked
    await row("iphone").getByRole("button", { name: "iphone QR kodu" }).click();
    const qr = page.getByRole("dialog", { name: "iphone · QR" });
    await qr.locator("img").waitFor();
    await page.waitForFunction(() => window.__urls.revoked.length === 1);
    let urls = await objectUrls(page);
    assert.deepEqual(urls.revoked, urls.made, "the QR's object URL is revoked once the image is decoded");
    assert.match(await qr.locator("img").getAttribute("src"), /^blob:/);
    assert.equal(await qr.locator("img").getAttribute("alt"), "iphone için WireGuard QR kodu");
    assert.match(await qr.innerText(), /QR ve profil cihazın gizli anahtarını taşır\. Yalnız cihazın kendisine okutun; ekran görüntüsü almayın\./);
    assert.equal(await qr.locator(".modal-desc").innerText(), "wg0 · 10.8.0.2 · Cloudflare DNS");
    assert.deepEqual(await secrets(page), [{ address: "/api/konsol/wireguard/nets/wg0/peers/iphone/qr.png", cache: "no-store" }]);
    const download = page.waitForEvent("download");
    await qr.getByRole("button", { name: "Profili indir" }).click();
    assert.equal((await download).suggestedFilename(), "iphone.conf");
    assert.deepEqual((await secrets(page))[1], { address: "/api/konsol/wireguard/nets/wg0/peers/iphone/profile", cache: "no-store" });
    await qr.locator(".modal-foot").getByRole("button", { name: "Kapat" }).click();
    await qr.waitFor({ state: "detached" });
    assert.equal(await page.locator("img[src^='blob:']").count(), 0, "nothing of the QR stays on the page");
    // The profile from the row (revoked after ~10 s; checked with the clock below).
    const rowDownload = page.waitForEvent("download");
    await row("macbook").getByRole("button", { name: "macbook profilini indir (gizli anahtar içerir)" }).click();
    assert.equal((await rowDownload).suggestedFilename(), "macbook.conf");
    assert.equal(wgGets("qr.png"), 1, "the QR was read once, on its click");

    // ================= add a device: name checks, DNS, keepalive, MTU; the QR opens afterwards
    await view.getByTestId("wg-add-device").click();
    let sheet = panel(page);
    await sheet.getByRole("heading", { name: "wg0 ağına cihaz ekle" }).waitFor();
    const go = sheet.getByTestId("review");
    assert(await go.isDisabled());
    await sheet.getByLabel("Cihaz adı").fill("iphone");
    await sheet.getByText("Bu ağda aynı adlı bir cihaz zaten var.").waitFor();
    assert(await go.isDisabled());
    await sheet.getByLabel("Cihaz adı").fill("ipad mini");
    await sheet.getByText("Harf, rakam, nokta, alt çizgi ve tire; en çok 32 karakter.").waitFor();
    await sheet.getByLabel("Cihaz adı").fill("ipad");
    assert.equal(await sheet.locator('[data-dns="Cloudflare"] input').isChecked(), true, "the network's default DNS");
    assert.equal(await sheet.locator('[data-dns="Cloudflare"] .badge').innerText(), "ağın varsayılanı");
    await sheet.locator('[data-dns="AdGuard"]').click();
    assert.equal(await sheet.getByLabel("PersistentKeepalive (saniye)").inputValue(), "21");
    await sheet.getByRole("button", { name: "25 sn" }).click();
    assert.equal(await sheet.getByRole("button", { name: "25 sn" }).getAttribute("aria-pressed"), "true");
    assert.match(await sheet.innerText(), /MTU 1420/);
    await shot(page, "1440-light-wireguard-cihaz-ekle.png");
    await go.click();
    const fresh = page.getByRole("dialog", { name: "ipad · QR" });
    await fresh.locator("img").waitFor();
    assert.deepEqual(lastWg("/nets/wg0/peers"), { name: "ipad", dns: ADGUARD, keepalive: 25, mtu: 1420 });
    await row("ipad").waitFor();
    await fresh.getByRole("button", { name: "Bitti" }).click();
    await fresh.waitFor({ state: "detached" });
    await tab.getByTestId("wg-note").filter({ hasText: "“ipad” eklendi." }).waitFor();

    // ================= a device's DNS and keepalive; afterwards the new QR is offered
    await row("macbook").getByRole("button", { name: "macbook düzenle" }).click();
    sheet = panel(page);
    await sheet.getByRole("heading", { name: "macbook · düzenle" }).waitFor();
    assert.equal(await sheet.locator(".modal-desc").innerText(), "wg0 · 10.8.0.3 · şu an DNS Quad9, keepalive 25 sn");
    assert.equal(await sheet.locator('[data-dns="Quad9"] .badge').innerText(), "şu an");
    assert(await sheet.getByTestId("review").isDisabled(), "nothing changed yet");
    await sheet.locator('[data-dns="Özel"]').click();
    await sheet.getByRole("textbox", { name: "DNS sunucuları · özel adresler" }).fill("192.0.2.53,  2001:db8::53");
    await sheet.getByRole("button", { name: "Kapalı" }).click();
    await sheet.getByTestId("review").click();
    await sheet.waitFor({ state: "detached" });
    assert.deepEqual(lastWg("/nets/wg0/peers/macbook/dns"), { dns: "192.0.2.53, 2001:db8::53" });
    assert.deepEqual(lastWg("/nets/wg0/peers/macbook/keepalive"), { keepalive: 0 });
    await tab.getByTestId("wg-note").filter({ hasText: "macbook güncellendi: DNS Özel, keepalive kapalı. Cihazda yeni QR'ı okutun." }).waitFor();
    await tab.getByTestId("qr-offer").click();
    await page.getByRole("dialog", { name: "macbook · QR" }).locator("img").waitFor();
    await page.getByRole("dialog", { name: "macbook · QR" }).locator(".modal-foot").getByRole("button", { name: "Kapat" }).click();
    // An invalid custom address is refused before the server.
    await row("macbook").getByRole("button", { name: "macbook düzenle" }).click();
    sheet = panel(page);
    await sheet.getByRole("textbox", { name: "DNS sunucuları · özel adresler" }).fill("dns.example.org");
    await sheet.getByText("Geçerli IPv4 ya da IPv6 adreslerini virgülle ayırarak yazın.").waitFor();
    assert(await sheet.getByTestId("review").isDisabled());
    await sheet.getByRole("button", { name: "Vazgeç" }).click();
    await sheet.waitFor({ state: "detached" });

    // ================= delete a device (asked first)
    await row("tv").getByRole("button", { name: "tv sil" }).click();
    const del = page.getByRole("dialog", { name: "“tv” silinsin mi?" });
    await del.waitFor();
    assert.match(await del.innerText(), /10\.8\.0\.4 adresi boşa çıkar/);
    await del.getByRole("button", { name: "Cihazı sil" }).click();
    await del.waitFor({ state: "detached" });
    assert.deepEqual(lastWg("/nets/wg0/peers/tv/remove"), {});
    await row("tv").waitFor({ state: "detached" });

    // ================= the network's name and default DNS, guarded by its revision
    await card.getByTestId("wg-net-settings").click();
    sheet = panel(page);
    await sheet.getByRole("heading", { name: "wg0 · ağ ayarları" }).waitFor();
    assert.equal(await sheet.locator('[data-dns="Cloudflare"] .badge').innerText(), "kayıtlı");
    await sheet.getByLabel("Ağın adı").fill(" Ev");
    await sheet.getByText("Ağ adının başında ya da sonunda boşluk olamaz.").waitFor();
    await sheet.getByLabel("Ağın adı").fill("Ev ağı");
    await sheet.locator('[data-dns="Quad9"]').click();
    await shot(page, "1440-light-wireguard-ag-ayarlari.png");
    await sheet.getByTestId("review").click();
    await sheet.waitFor({ state: "detached" });
    assert.deepEqual(lastWg("/nets/wg0/ayarlar"), { dns: QUAD9, revision: REV("0"), label: "Ev ağı" });
    await tab.getByTestId("wg-note").filter({ hasText: "wg0 ayarları kaydedildi. Mevcut anahtarlar ve cihaz profilleri korundu." }).waitFor();
    await card.locator("h2").filter({ hasText: "wg0 · Ev ağı" }).waitFor();
    // Changed meanwhile (another tab): the server refuses the stale revision and the panel says so.
    await card.getByTestId("wg-net-settings").click();
    sheet = panel(page);
    await sheet.getByLabel("Ağın adı").fill("Ev");
    netOf("wg0").revision = REV("f");
    expectedFailures = ["/api/konsol/wireguard/nets/wg0/ayarlar"];
    await sheet.getByTestId("review").click();
    await sheet.getByTestId("panel-error").filter({ hasText: "Ağ ayarları değişmiş; pencereyi kapatıp yeniden açın" }).waitFor();
    assert.deepEqual(lastWg("/nets/wg0/ayarlar"), { dns: QUAD9, revision: REV("e"), label: "Ev" }, "the revision read when the panel opened");
    expectedFailures = [];

    // ================= regenerate the key (typed word, the devices listed), then the plan; it commits at once
    await sheet.getByTestId("wg-regen").click();
    await sheet.getByRole("heading", { name: "wg0 · Ev ağı yeniden üretilsin mi?" }).waitFor();
    assert.match(await sheet.locator(".modal-list").innerText(), /3 cihazın profili ve QR kodu silinir \(iphone, macbook, ipad\)/);
    assert(await sheet.getByTestId("review").isDisabled());
    assert.equal(await sheet.getByTestId("review").innerText(), "İncele");
    assert(await sheet.getByLabel("Onaylamak için onayla yazın").evaluate((el) => el === document.activeElement), "the typed word has focus");
    const regenPlans = settingsPosts("plan").length;
    await sheet.getByLabel("Onaylamak için onayla yazın").fill("onay");
    assert(await sheet.getByTestId("review").isDisabled());
    await sheet.getByLabel("Onaylamak için onayla yazın").fill("onayla");
    await sheet.getByTestId("review").click();
    body = await planned(sheet);
    assert.equal(settingsPosts("plan").length, regenPlans + 1, "the plan only after the typed word");
    assert.deepEqual(body, { revision: wg.state.revizyon, wireguard: { eylem: "yeniden-uret", iface: "wg0", onay: "onayla" } });
    assert.equal(await sheet.getByTestId("plan-window").innerText(), "Hemen kaydedilir; onay beklenmez.");
    assert.equal(await sheet.getByTestId("apply").innerText(), "Yeniden üret");
    assert.match(await sheet.getByTestId("apply").getAttribute("class"), /btn-danger/);
    await shot(page, "1440-light-wireguard-yeniden-uret-plan.png");
    // Geri returns to the typed word, which is asked again.
    await sheet.getByTestId("plan-back").click();
    await sheet.getByLabel("Onaylamak için onayla yazın").waitFor();
    assert(await sheet.getByTestId("review").isDisabled(), "the word is typed again");
    await sheet.getByLabel("Onaylamak için onayla yazın").fill("onayla");
    await sheet.getByTestId("review").click();
    body = await planned(sheet);
    await sheet.getByTestId("apply").click();
    await sheet.waitFor({ state: "detached" });
    assert.deepEqual(lastSettings("uygula"), body);
    await tab.getByTestId("wg-note").filter({ hasText: "wg0 yeniden üretildi: 3 cihaz silindi, yeni sunucu anahtarı etkin." }).waitFor();
    await devicesCard.getByText("Henüz cihaz yok").waitFor();
    assert.equal(await page.locator(".pending").count(), 0);

    // ================= add a network: the next free one, port checks, name, DNS; the plan waits for the confirmation
    await tab.getByTestId("wg-add-net").click();
    sheet = panel(page);
    await sheet.getByRole("heading", { name: "Ağ ekle" }).waitFor();
    assert.equal((await sheet.getByTestId("wg-ident").innerText()).replace(/\s+/g, " "), "wg2 10.8.2.0/24 sunucu 10.8.2.1 Yalnız internet");
    assert.equal(await sheet.getByLabel("UDP portu").inputValue(), "61021", "the server's offer for a later network");
    await sheet.getByLabel("UDP portu").fill("61001");
    await sheet.getByText("UDP 61001 kullanımda (wg0); başka bir port yazın.").waitFor();
    await sheet.getByLabel("UDP portu").fill("41641");
    await sheet.getByText("UDP 41641 kullanımda (sunucu); başka bir port yazın.").waitFor();
    await sheet.getByLabel("UDP portu").fill("80");
    await sheet.getByText("1024 ile 65535 arasında bir port yazın.").waitFor();
    assert(await sheet.getByTestId("review").isDisabled());
    await sheet.getByLabel("UDP portu").fill("61030");
    await sheet.getByLabel("Ağın adı · isteğe bağlı").fill("İş");
    assert.match(await sheet.locator(".modal-list").innerText(), /UDP 61030 internete açılır/);
    await sheet.getByTestId("review").click();
    body = await planned(sheet);
    assert.deepEqual(body, { revision: wg.state.revizyon, wireguard: { eylem: "ag-ekle", ag: { port: 61030, dns: CF, label: "İş" } } }, "the port as an integer");
    assert.match(await sheet.getByTestId("plan-window").innerText(), /1:00 içinde/);
    assert.equal(await sheet.getByTestId("apply").innerText(), "Ağı oluştur");
    await shot(page, "1440-light-wireguard-ag-ekle-plan.png");
    await sheet.getByTestId("apply").click();
    await sheet.waitFor({ state: "detached" });
    assert.deepEqual(lastSettings("uygula"), body);
    await page.waitForURL((u) => u.hash === WG + "&ag=wg2");
    await card.locator("h2").filter({ hasText: "wg2 · İş" }).waitFor();
    await tab.getByTestId("wg-note").filter({ hasText: "wg2 oluşturuldu: UDP 61030 açık; 60 saniye içinde yukarıdaki banttan onaylayın." }).waitFor();
    await page.locator(".pending").getByTestId("pending-confirm").click();
    await page.locator(".pending").waitFor({ state: "detached" });

    // ================= remove a network (typed word): it commits at once
    await card.getByTestId("wg-net-settings").click();
    sheet = panel(page);
    await sheet.getByTestId("wg-remove").click();
    await sheet.getByRole("heading", { name: "wg2 · İş kaldırılsın mı?" }).waitFor();
    assert.equal(await sheet.getByTestId("wg-last").count(), 0, "not the last network");
    assert.match(await sheet.locator(".modal-list").innerText(), /UDP 61030 kapanır/);
    await sheet.getByLabel("Onaylamak için onayla yazın").fill("onayla");
    await sheet.getByTestId("review").click();
    body = await planned(sheet);
    assert.deepEqual(body, { revision: wg.state.revizyon, wireguard: { eylem: "ag-kaldir", iface: "wg2", onay: "onayla" } });
    assert.equal(await sheet.getByTestId("apply").innerText(), "Ağı kaldır");
    await sheet.getByTestId("apply").click();
    await sheet.waitFor({ state: "detached" });
    assert.deepEqual(lastSettings("uygula"), body);
    await page.waitForURL((u) => u.hash === WG);
    await tab.getByTestId("wg-note").filter({ hasText: "wg2 kaldırıldı: 0 cihaz silindi, UDP 61030 kapandı." }).waitFor();
    assert.deepEqual(await netTabs.evaluateAll((ts) => ts.map((t) => t.dataset.sekme)), ["wg0", "wg1"]);
    // The last network: the removal says what follows.
    wg.state.networks = [netOf("wg1")];
    await page.reload();
    await card.locator("h2").filter({ hasText: "wg1 · Misafir" }).waitFor();
    await card.getByTestId("wg-net-settings").click();
    await panel(page).getByTestId("wg-remove").click();
    await panel(page).getByTestId("wg-last").waitFor();
    await panel(page).getByRole("button", { name: "Vazgeç" }).click();
    await page.context().close();
    assert.equal(h.requests.filter((r) => /^\/api\/konsol\/wireguard\/(durdur|baslat|nets(\/wg\d\/(remove|reset|durum))?)$/.test(r.path)).length, 0,
      "nothing asks for the removed immediate routes");

    // ================= the limit, no network yet, a refused write
    reset({ max: 2 });
    page = await open();
    await page.goto(url(WG));
    await page.getByTestId("wg-add-net").waitFor();
    assert(await page.getByTestId("wg-add-net").isDisabled(), "at the limit");
    assert.equal(await page.locator("#wg-sinir").innerText(), "En çok 2 ağ");
    assert.equal(await page.getByTestId("wg-add-net").getAttribute("aria-describedby"), "wg-sinir");
    // A refusal shows the server's words.
    expectedFailures = ["/api/konsol/wireguard/nets/wg0/peers"];
    forced.push({ status: 400, body: { error: "geçersiz peer adı (harf, rakam, . _ -; en çok 32)" } });
    await page.getByTestId("wg-add-device").click();
    await panel(page).getByLabel("Cihaz adı").fill("tablet");
    await panel(page).getByTestId("review").click();
    await panel(page).getByTestId("panel-error").filter({ hasText: "geçersiz peer adı (harf, rakam, . _ -; en çok 32)" }).waitFor();
    await panel(page).getByRole("button", { name: "Vazgeç" }).click();
    expectedFailures = [];
    await page.context().close();

    // ================= off after install (K6): no network; "Aç" plans the first one, which turns WireGuard on
    reset({ networks: [] });
    page = await open();
    await page.goto(url(WG));
    const empty = page.getByTestId("wg-empty");
    await empty.getByText("WireGuard kapalı", { exact: true }).waitFor();
    assert.equal(await empty.locator(".empty-text").innerText(),
      "Tailscale kurulamayan cihazların bu sunucu üzerinden internete çıkması için. Açınca ilk ağ kurulur ve bir UDP portu internete açılır.");
    assert.equal(await page.getByTestId("wg-stopped").count(), 0, "not stopped: just no network yet");
    assert.equal(await page.getByTestId("wg-stop").count(), 0);
    await noStyles(page, "wireguard off");
    await shot(page, "1440-light-wireguard-bos.png");
    assert.equal(await page.getByTestId("wg-setup").innerText(), "Aç");
    await page.getByTestId("wg-setup").click();
    let sheet2 = panel(page);
    await sheet2.getByRole("heading", { name: "WireGuard'ı aç" }).waitFor();
    assert.equal(await sheet2.locator(".modal-desc").innerText(), "İlk ağ WireGuard'ı açar");
    assert.equal(await sheet2.getByLabel("UDP portu").inputValue(), "61001", "the installation's default port for the first network");
    assert.match(await sheet2.getByTestId("wg-ident").innerText(), /wg0/);
    await sheet2.getByTestId("review").click();
    let body2 = await planned(sheet2);
    assert.deepEqual(body2, { revision: "rev-wg", wireguard: { eylem: "ag-ekle", ag: { port: 61001, dns: CF } } }, "no name: no label");
    await sheet2.getByTestId("apply").click();
    await sheet2.waitFor({ state: "detached" });
    await page.getByTestId("wireguard").locator(".wg-net h2").filter({ hasText: "wg0 · Ana ağ" }).waitFor();
    await page.getByTestId("wg-note").filter({ hasText: "wg0 oluşturuldu: UDP 61001 açık; 60 saniye içinde yukarıdaki banttan onaylayın." }).waitFor();
    // Not confirmed: rolled back from the banner, the network goes again.
    await page.locator(".pending").getByTestId("pending-rollback").click();
    await page.locator(".pending").waitFor({ state: "detached" });
    assert.deepEqual(lastSettings("geri-al"), { id: "p-wg" });
    await page.getByTestId("wg-empty").waitFor();
    await page.context().close();
    // Turned off with no network: its own Aç first; the first network waits for it.
    reset({ networks: [], durduruldu: true });
    page = await open();
    await page.goto(url(WG));
    await page.getByTestId("wg-stopped").getByTestId("wg-start").waitFor();
    assert(await page.getByTestId("wg-setup").isDisabled(), "a stopped WireGuard adds no network");
    await page.context().close();

    // ================= running: "WireGuard'ı kapat" through the plan, at once; every network goes down
    reset();
    page = await open();
    await page.goto(url(WG));
    await page.locator('tr[data-cihaz="iphone"]').waitFor();
    await page.getByTestId("wg-stop").click();
    assert.equal(await page.getByTestId("wg-stop").innerText(), "WireGuard'ı kapat");
    const stop = page.getByRole("dialog", { name: "WireGuard kapatılsın mı?" });
    body2 = await planned(stop);
    assert.equal(await stop.locator(".modal-desc").innerText(), "2 ağ · 1 cihaz bağlı");
    assert.deepEqual(await stop.getByTestId("wg-action-list").locator("li").allInnerTexts(), [
      "Bütün ağlar kapanır, UDP portları ve yönlendirme kalkar; cihazlar bağlanamaz.",
      "Açınca önceden açık olan ağlar geri gelir.",
      "Anahtarlar, cihazlar ve profiller silinmez. Sunucu yeniden başlasa da kapalı kalır.",
    ]);
    assert.deepEqual(body2, { revision: "rev-wg", wireguard: { eylem: "durdur" } }, "no typed word for a stop");
    assert.equal(await stop.getByTestId("plan-window").innerText(), "Hemen kaydedilir; onay beklenmez.");
    assert.equal(await stop.getByTestId("apply").innerText(), "Kapat");
    await shot(page, "1440-light-wireguard-durdur.png");
    await stop.getByRole("button", { name: "Vazgeç" }).click();
    await stop.waitFor({ state: "detached" });
    assert.equal(settingsPosts("uygula").filter((b) => b.wireguard?.eylem === "durdur").length, 0, "nothing applied on Vazgeç");
    await page.getByTestId("wg-stop").click();
    body2 = await planned(stop);
    await stop.getByTestId("apply").click();
    await stop.waitFor({ state: "detached" });
    assert.deepEqual(lastSettings("uygula"), body2);
    await page.getByTestId("wireguard").getByTestId("wg-note").filter({ hasText: "WireGuard kapatıldı: ağlar kapandı, cihazlar bağlanamaz." }).waitFor();
    assert.equal(await page.locator(".pending").count(), 0);

    // ================= turned off: a banner with "Aç" (planned, 60 s), writes off, secrets still readable
    const stopped = page.getByTestId("wg-stopped");
    await stopped.waitFor();
    assert.equal(await stopped.locator(".notice-title").innerText(), "WireGuard kapalı");
    assert.equal(await stopped.locator(".notice-list").innerText(),
      "Cihazlar bağlanamaz; ağlar ve cihazlar değiştirilemez. Anahtarlar, cihazlar ve profiller duruyor. Açınca önceden açık olan ağlar geri gelir.");
    assert.equal(await stopped.getByTestId("wg-start").innerText(), "Aç");
    assert.equal(await page.getByTestId("wg-stop").count(), 0, "no WireGuard'ı kapat while it is off");
    assert.equal(await page.getByTestId("wg-net-state").innerText(), "WireGuard kapalı");
    for (const name of ["wg0 ağı açık", "iphone bağlantısı", "macbook bağlantısı"]) assert(await page.getByRole("switch", { name }).isDisabled(), name);
    for (const id of ["wg-add-device", "wg-add-net"]) assert(await page.getByTestId(id).isDisabled(), id);
    assert(await page.getByRole("button", { name: "iphone sil" }).isDisabled());
    assert(await page.getByRole("button", { name: "iphone QR kodu" }).isEnabled(), "the QR stays readable");
    await noStyles(page, "wireguard stopped");
    await shot(page, "1440-light-wireguard-durdu.png", true);
    await stopped.getByTestId("wg-start").click();
    const start = page.getByRole("dialog", { name: "WireGuard açılsın mı?" });
    body2 = await planned(start);
    assert.deepEqual(body2, { revision: wg.state.revizyon, wireguard: { eylem: "baslat" } });
    assert.match(await start.getByTestId("plan-window").innerText(), /1:00 içinde/);
    await start.getByTestId("apply").click();
    await start.waitFor({ state: "detached" });
    assert.deepEqual(lastSettings("uygula"), body2);
    await page.getByTestId("wireguard").getByTestId("wg-note").filter({ hasText: "WireGuard açıldı: önceden açık olan ağlar geri geldi; 60 saniye içinde yukarıdaki banttan onaylayın." }).waitFor();
    await stopped.waitFor({ state: "detached" });
    await page.locator(".pending").getByTestId("pending-confirm").click();
    await page.locator(".pending").waitFor({ state: "detached" });
    await page.getByTestId("wg-stop").waitFor();
    assert(await page.getByTestId("wg-add-device").isEnabled(), "writes on again");
    await page.context().close();
    // A stopped server read on a fresh page shows the banner at once.
    reset({ durduruldu: true });
    page = await open();
    await page.goto(url(WG));
    await page.getByTestId("wg-stopped").getByTestId("wg-start").waitFor();
    await page.context().close();

    // ================= master-wg does not answer: no networks to show, a way to the repair
    reset({ kurulu: false, networks: [] });
    page = await open();
    await page.goto(url(WG));
    const broken = page.getByTestId("wg-broken");
    await broken.getByText("WireGuard aracı yanıt vermiyor").waitFor();
    assert.equal(await broken.getByTestId("wg-health").getAttribute("href"), "#/sistem");
    assert.equal(await page.getByTestId("wg-setup").count(), 0, "nothing to turn on");
    await shot(page, "1440-light-wireguard-arizali.png");
    await page.context().close();

    // ================= polling: every 10 s while the tab is shown and the browser tab visible
    reset();
    page = await open({}, true);
    await page.goto(url(WG));
    await page.locator('tr[data-cihaz="iphone"]').waitFor();
    await page.waitForTimeout(100);
    const s0 = states();
    await page.clock.runFor(10000);
    await waitFor(() => states() === s0 + 1, "read after 10 s");
    // The page skips a tick while a read is in flight; let it take the answer before the clock moves on.
    await page.waitForTimeout(200);
    await page.clock.runFor(10000);
    await waitFor(() => states() === s0 + 2, "and after 20 s");
    // The profile's object URL goes after 10 s.
    const later = page.waitForEvent("download");
    await page.locator('tr[data-cihaz="iphone"]').getByRole("button", { name: /^iphone profilini indir/ }).click();
    await later;
    urls = await objectUrls(page);
    assert.equal(urls.made.length, 1);
    assert.deepEqual(urls.revoked, [], "kept while the download starts");
    await page.clock.runFor(10000);
    await page.waitForFunction(() => window.__urls.revoked.length === 1);
    const s1 = states();
    await page.evaluate(() => {
      Object.defineProperty(document, "hidden", { configurable: true, get: () => true });
      document.dispatchEvent(new Event("visibilitychange"));
    });
    await page.clock.runFor(30000);
    await page.waitForTimeout(150);
    assert.equal(states(), s1, "no reads while the browser tab is hidden");
    await page.evaluate(() => {
      Object.defineProperty(document, "hidden", { configurable: true, get: () => false });
      document.dispatchEvent(new Event("visibilitychange"));
    });
    await waitFor(() => states() === s1 + 1, "read when visible again");
    await page.getByRole("tablist", { name: "Bağlantı bölümleri" }).getByRole("tab", { name: "Tailscale" }).click();
    await page.waitForURL((u) => u.hash === "#/baglanti");
    const s2 = states();
    await page.clock.runFor(30000);
    await page.waitForTimeout(150);
    assert.equal(states(), s2, "no reads once another tab is shown");
    await page.context().close();

    // ================= Bağlantı: the tabs, Tailscale first
    reset();
    const statesBefore = states();
    page = await open();
    await page.goto(url("#/baglanti"));
    assert.equal(await page.locator("main h1").innerText(), "Bağlantı");
    assert.equal(await page.getByTestId("page-desc").innerText(), "Tailscale, WireGuard, yerel adlar, genel ad ve tüneller.");
    assert.deepEqual(await page.locator('.sidebar .nav-item[aria-current="page"] .nav-label').allInnerTexts(), ["Bağlantı"]);
    const vpnTabs = page.getByRole("tablist", { name: "Bağlantı bölümleri" }).getByRole("tab");
    assert.deepEqual(await vpnTabs.allInnerTexts(), ["Tailscale", "WireGuard", "Yerel adlar", "Genel ad", "Tüneller"]);
    assert.equal(await page.getByRole("tab", { selected: true }).innerText(), "Tailscale");
    // Tailscale: the check's state in words, its detail, the addresses and the two names, read-only.
    const ts = page.getByTestId("tailscale-tab");
    assert.equal(await ts.getByTestId("ts-pill").innerText(), "Bağlı");
    assert.equal(await ts.getByTestId("ts-detail").innerText(), TS_CHECK.detail);
    assert.deepEqual(await ts.getByTestId("ts-state").locator("dt").allInnerTexts(), ["IPv4", "IPv6", "Exit node", "Konsol", "qBittorrent"]);
    assert.deepEqual(await ts.getByTestId("ts-state").locator("dd").allInnerTexts(),
      ["100.64.0.2", "fd7a:115c:a1e0::2", "Onaylı\nCihazlar internete bu sunucu üzerinden çıkabilir.", "panel.ev", "indir.ev"]);
    assert.equal(await ts.getByRole("link", { name: "Sistem → Sağlık" }).count(), 0, "all well: no way to the repair");
    assert.equal(await ts.getByRole("link", { name: "Yerel adlar" }).getAttribute("href"), "#/baglanti?sekme=adlar");
    // The admin console's two pages open outside Konsol.
    for (const [id, page_] of [["ts-machines", "machines"], ["ts-dns", "dns"]]) {
      const link = ts.getByTestId(id);
      assert.equal(await link.getAttribute("href"), "https://login.tailscale.com/admin/" + page_);
      assert.equal(await link.getAttribute("target"), "_blank");
      assert.equal(await link.getAttribute("rel"), "noopener");
    }
    assert.deepEqual(await ts.getByTestId("ts-admin").locator("a").allInnerTexts(), ["Cihazlar ve çıkış düğümü", "DNS"]);
    assert.equal(states(), statesBefore, "the WireGuard tab reads nothing until shown");
    await noStyles(page, "tailscale");
    await shot(page, "1440-light-tailscale.png", true);
    // The check changes over the stream: a warning, then a problem, each with the way to Sistem → Sağlık.
    // An exit node the admin console has not approved yet: said in the row, the node itself stays "Bağlı".
    push("saglik", { status: "warn", read_at: NOW, checks: [TS_CHECK, { ...EXIT_CHECK, status: "warn", detail: "Onay bekliyor" }] });
    await ts.getByTestId("ts-exit").filter({ hasText: "Onay bekliyor" }).waitFor();
    assert.match(await ts.getByTestId("ts-exit").locator(".pill").getAttribute("class"), /pill-warning/);
    assert.equal(await ts.getByTestId("ts-pill").innerText(), "Bağlı");
    push("saglik", { status: "warn", read_at: NOW, checks: [{ ...TS_CHECK, status: "warn", detail: "çalışıyor · anahtar 5 gün sonra doluyor" }] });
    await ts.getByTestId("ts-pill").filter({ hasText: "Dikkat" }).waitFor();
    assert.equal(await ts.getByTestId("ts-detail").innerText(), "çalışıyor · anahtar 5 gün sonra doluyor");
    assert.equal(await ts.getByRole("link", { name: "Sistem → Sağlık" }).getAttribute("href"), "#/sistem");
    push("saglik", { status: "bad", read_at: NOW, checks: [{ ...TS_CHECK, status: "bad", detail: "Durum: NeedsLogin" }] });
    await ts.getByTestId("ts-pill").filter({ hasText: "Sorun var" }).waitFor();
    await shot(page, "1440-light-tailscale-sorun.png", true);
    // No Tailscale check in the read: no state is invented.
    push("saglik", { status: "ok", read_at: NOW, checks: [] });
    await ts.getByTestId("ts-detail").filter({ hasText: "Tailscale denetimi okunamadı." }).waitFor();
    assert.equal(await ts.getByTestId("ts-pill").count(), 0);
    push("saglik", data.saglik);
    await ts.getByTestId("ts-pill").filter({ hasText: "Bağlı" }).waitFor();
    // The tabs move with the arrows and the choice is in the address.
    await vpnTabs.filter({ hasText: "Tailscale" }).focus();
    await page.keyboard.press("ArrowRight");
    await page.waitForURL((u) => u.hash === WG);
    await page.locator('tr[data-cihaz="iphone"]').waitFor();
    await page.keyboard.press("End");
    await page.waitForURL((u) => u.hash === "#/baglanti?sekme=tuneller");
    await page.getByTestId("tunnels").waitFor();
    await page.keyboard.press("ArrowLeft");
    await page.waitForURL((u) => u.hash === "#/baglanti?sekme=genel-ad");
    await page.getByTestId("public-name").waitFor();
    await page.keyboard.press("ArrowLeft");
    await page.waitForURL((u) => u.hash === "#/baglanti?sekme=adlar");
    await page.getByTestId("local-names").waitFor();
    await page.keyboard.press("Home");
    await page.waitForURL((u) => u.hash === "#/baglanti");
    await page.context().close();

    // ================= Genel ad (DD-305): none yet, a name elsewhere refused in the sheet, a name here saved, removed.
    page = await open();
    await page.goto(url("#/baglanti?sekme=genel-ad"));
    const pub = page.getByTestId("public-name");
    await pub.getByTestId("public-name-value").filter({ hasText: "Yok" }).waitFor();
    assert.equal(await pub.getByTestId("public-name-wan").innerText(), "203.0.113.7");
    assert.equal(await pub.getByTestId("public-name-pill").count(), 0);
    assert.equal(await page.getByTestId("public-name-remove").count(), 0, "nothing to remove");
    assert.equal(await page.getByTestId("public-name-save").isDisabled(), true, "empty: nothing to save");
    await page.getByTestId("public-name-input").fill("eski.example.com");
    await page.getByTestId("public-name-save").click();
    const pubSheet = page.getByRole("dialog");
    assert.equal(await pubSheet.getByRole("heading").first().innerText(), "Genel ad eski.example.com olsun mu?");
    assert.match(await pubSheet.innerText(), /tüneller birkaç saniye kesilir/);
    expectedFailures = ["/api/konsol/genel-ad"];
    await pubSheet.getByTestId("public-name-go").click();
    await pubSheet.getByTestId("public-name-error").filter({ hasText: "198.51.100.1" }).waitFor();
    expectedFailures = [];
    await pubSheet.getByRole("button", { name: "Vazgeç" }).click();
    await page.getByTestId("public-name-input").fill("Tunnel.Example.com.");
    await page.getByTestId("public-name-save").click();
    await pubSheet.getByTestId("public-name-go").click();
    await pub.getByTestId("public-name-note").filter({ hasText: "Genel ad tunnel.example.com oldu" }).waitFor();
    assert.match(await pub.getByTestId("public-name-note").innerText(), /2 WireGuard profili güncellendi/);
    assert.equal(await pub.getByTestId("public-name-value").innerText(), "tunnel.example.com");
    assert.equal(await pub.getByTestId("public-name-dns").innerText(), "203.0.113.7");
    assert.equal(await pub.getByTestId("public-name-pill").innerText(), "Bu sunucuyu gösteriyor");
    await noStyles(page, "genel-ad");
    await shot(page, "1440-light-genel-ad.png", true);
    await page.getByTestId("public-name-remove").click();
    assert.equal(await pubSheet.getByRole("heading").first().innerText(), "Genel ad kaldırılsın mı?");
    await pubSheet.getByTestId("public-name-go").click();
    await pub.getByTestId("public-name-note").filter({ hasText: "Genel ad kaldırıldı" }).waitFor();
    assert.deepEqual(genelPosts, [{ ad: "eski.example.com" }, { ad: "tunnel.example.com" }, { ad: "" }]);
    await page.context().close();

    // ================= Yerel adlar: the managed names read-only, the records (draft → plan → apply), forwarding
    page = await open();
    await page.goto(url("#/baglanti?sekme=adlar"));
    const namesCard = page.getByTestId("names");
    await namesCard.locator('tr[data-kayit="yazici.ev"]').waitFor();
    assert.deepEqual(await namesCard.locator("tbody tr").evaluateAll((trs) => trs.map((t) => t.dataset.ad || "k:" + t.dataset.kayit)),
      ["panel.ev", "indir.ev", "paylas.ev", "sunucu.ev", "k:yazici.ev"], "one row per name, its IPv4 and IPv6 answers together");
    assert.equal(await namesCard.locator('tr[data-ad="panel.ev"] td[data-label="Yanıt"]').innerText(), "Tailscale adresi · 100.64.0.2 · fd7a:115c:a1e0::2");
    assert.deepEqual(await namesCard.locator('td[data-label="Sahibi"]').allInnerTexts(), ["Konsol", "İndirme", "Paylaşımlar", "Temel", "Elle"]);
    assert.deepEqual(await namesCard.locator("tr[data-ad]").getByTestId("name-locked").allInnerTexts(), ["Salt okunur", "Salt okunur", "Salt okunur", "Salt okunur"]);
    assert.equal(await namesCard.locator("tr[data-ad]").getByRole("switch").count() + await namesCard.locator("tr[data-ad]").getByRole("button").count(), 0,
      "no managed name is switched, edited or deleted here");
    assert.equal(await namesCard.getByRole("switch", { name: "yazici.ev açık" }).getAttribute("aria-checked"), "true");
    assert.equal(await namesCard.locator('tr[data-kayit="yazici.ev"] td[data-label="Yanıt"]').innerText(), "Sabit adres · 192.0.2.40");
    assert.equal(await page.getByTestId("forward").locator(".meter-note.mono").innerText(), "1.1.1.1, 1.0.0.1");
    assert.equal(await page.getByTestId("forward").getByRole("radio", { name: "Cloudflare" }).isChecked(), true);
    // The Tailscale admin guide names this server's tailnet address and the local domain.
    const guide = page.getByTestId("domain").locator("details.guide");
    await guide.locator("summary").click();
    assert.equal(await guide.getByRole("link", { name: "Tailscale Admin → DNS" }).getAttribute("href"), "https://login.tailscale.com/admin/dns");
    assert.deepEqual(await guide.locator(".mono").allInnerTexts(), ["100.64.0.2", "ev"]);
    await noStyles(page, "adlar");
    await shot(page, "1440-light-adlar.png", true);
    // The draft: a record off, a record added, forwarding to Quad9.
    assert.equal(await page.getByTestId("dns-draft").count(), 0);
    assert.equal(await guarded(page), false, "no draft, no question");
    await namesCard.getByRole("switch", { name: "yazici.ev açık" }).click();
    await page.getByTestId("dns-draft").filter({ hasText: "1 değişiklik kaydedilmedi" }).waitFor();
    assert.equal(await guarded(page), true, "a DNS draft asks before the tab closes");
    await page.getByTestId("add-record").click();
    let record = page.getByRole("dialog", { name: "Kayıt ekle" });
    await record.waitFor();
    assert.equal(await record.locator(".modal-desc").innerText(), ".ev altında bir ad; sunucunun DNS'i yanıtlar.");
    await record.getByRole("button", { name: "Taslağa ekle" }).click();
    await record.getByText("Adı yazın (ör. yazici).").waitFor();
    for (const taken of ["yazici", "indir", "panel.ev"]) {
      await record.getByLabel("Ad", { exact: true }).fill(taken);
      await record.getByText("Bu ad zaten kullanılıyor.").waitFor();
    }
    await record.getByLabel("Ad", { exact: true }).fill("Nas_1");
    await record.getByText("Küçük harf, rakam ve tire; noktayla ayrılmış parçalar.").waitFor();
    await record.getByLabel("Ad", { exact: true }).fill("nas");
    await record.getByLabel("Sabit bir IP adresi").check();
    await record.getByRole("button", { name: "Taslağa ekle" }).click();
    await record.getByText("IPv4 ya da IPv6 adresini yazın.").waitFor();
    await record.getByRole("textbox", { name: "IP adresi" }).fill("192.0.2");
    await record.getByText("Geçerli bir IPv4 ya da IPv6 adresi yazın.").waitFor();
    await record.getByRole("textbox", { name: "IP adresi" }).fill("192.0.2.50");
    await record.getByRole("button", { name: "Taslağa ekle" }).click();
    await record.waitFor({ state: "detached" });
    await namesCard.locator('tr[data-kayit="nas.ev"]').waitFor();
    await page.getByTestId("forward").getByText("Quad9").click();
    await page.getByTestId("dns-draft").filter({ hasText: "3 değişiklik kaydedilmedi" }).waitFor();
    assert(await page.getByTestId("review-domain").isDisabled() && await page.getByTestId("domain-input").isDisabled(), "no domain change over a draft");
    await shot(page, "1440-light-adlar-taslak.png", true);
    await page.getByTestId("review-dns").click();
    let namesSheet = page.getByRole("dialog", { name: "Yerel ad değişiklikleri" });
    await namesSheet.getByTestId("plan").waitFor();
    const DNS_BODY = { revision: "rev-1", dns: { records: [{ name: "yazici.ev", target: "192.0.2.40", enabled: false },
      { name: "nas.ev", target: "192.0.2.50", enabled: true }], forward: true, servers: ["9.9.9.9", "149.112.112.112"] } };
    assert.deepEqual(lastSettings("plan"), DNS_BODY, "the plan asks for exactly the draft");
    assert.equal(await namesSheet.locator(".modal-desc").innerText(), "Uygulayınca hemen kaydedilir; dnsmasq yeniden başlar.");
    assert.equal(await namesSheet.getByTestId("plan-window").innerText(), "Hemen kaydedilir; onay beklenmez.");
    assert.deepEqual(await namesSheet.locator(".plan-group[data-alan] .plan-title").allInnerTexts(), ["Yerel adlar (DNS)"]);
    assert.deepEqual(await namesSheet.locator(".plan-item .plan-object").allInnerTexts(), ["yazici.ev", "nas.ev", "Dış adlar"]);
    assert.equal(await namesSheet.getByTestId("apply").innerText(), "Uygula");
    await shot(page, "1440-light-adlar-plan.png");
    let reads = count("adlar");
    await namesSheet.getByTestId("apply").click();
    await namesSheet.waitFor({ state: "detached" });
    assert.deepEqual(lastSettings("uygula"), DNS_BODY, "apply sends the planned body unchanged");
    await page.getByTestId("names-note").filter({ hasText: "Yerel adlar kaydedildi." }).waitFor();
    await waitFor(() => count("adlar") > reads, "names read again");
    await page.getByTestId("dns-draft").waitFor({ state: "detached" });
    assert.equal(await namesCard.getByRole("switch", { name: "yazici.ev açık" }).getAttribute("aria-checked"), "false");
    assert.equal(await guarded(page), false, "a saved draft no longer asks");
    assert.equal(await page.locator(".pending").count(), 0, "the names commit at once");
    // Edit a record to the Tailscale address, delete the other, forward to the operator's own servers.
    await namesCard.getByRole("button", { name: "nas.ev kaydını düzenle" }).click();
    record = page.getByRole("dialog", { name: "Kaydı düzenle" });
    assert.equal(await record.getByLabel("Ad", { exact: true }).inputValue(), "nas");
    assert.equal(await record.getByRole("textbox", { name: "IP adresi" }).inputValue(), "192.0.2.50");
    await record.getByLabel("Sunucunun Tailscale adresi (değişse de izler)").check();
    await record.getByRole("button", { name: "Taslağa yaz" }).click();
    await record.waitFor({ state: "detached" });
    assert.equal(await namesCard.locator('tr[data-kayit="nas.ev"] td[data-label="Yanıt"]').innerText(), "Tailscale adresi · 100.64.0.2");
    await namesCard.getByRole("button", { name: "yazici.ev kaydını sil" }).click();
    await namesCard.locator('tr[data-kayit="yazici.ev"]').waitFor({ state: "detached" });
    const forward = page.getByTestId("forward");
    await forward.getByText("Özel").click();
    const custom = forward.getByRole("textbox", { name: "DNS sunucuları" });
    assert.equal(await custom.inputValue(), "");
    await forward.getByText("Yönlendirme için en az bir DNS sunucusu seçin.").waitFor();
    assert(await page.getByTestId("review-dns").isDisabled(), "no forwarding without a server");
    await custom.fill("192.0.2.53, 198.51.100.53");
    await custom.press("Tab");
    // A fifth server is refused while it is typed.
    await custom.fill("192.0.2.53, 198.51.100.53, 192.0.2.54, 192.0.2.55, 192.0.2.56");
    await forward.getByText("En çok dört sunucu yazılabilir.").waitFor();
    await custom.fill("192.0.2.53, 198.51.100.53");
    await custom.press("Tab");
    await page.getByTestId("dns-draft").filter({ hasText: "3 değişiklik kaydedilmedi" }).waitFor();
    await page.getByTestId("review-dns").click();
    namesSheet = page.getByRole("dialog", { name: "Yerel ad değişiklikleri" });
    await namesSheet.getByTestId("plan").waitFor();
    const DNS_BODY2 = { revision: data.adlar.revizyon, dns: { records: [{ name: "nas.ev", target: "tailscale", enabled: true }], forward: true,
      servers: ["192.0.2.53", "198.51.100.53"] } };
    assert.deepEqual(lastSettings("plan"), DNS_BODY2);
    assert.deepEqual(await namesSheet.locator(".plan-item").evaluateAll((items) => items.map((i) => i.dataset.islem)), ["degistir", "kaldir", "degistir"]);
    await namesSheet.getByTestId("apply").click();
    await namesSheet.waitFor({ state: "detached" });
    assert.deepEqual(lastSettings("uygula"), DNS_BODY2);
    await page.getByTestId("dns-draft").waitFor({ state: "detached" });
    assert.equal(await custom.inputValue(), "192.0.2.53, 198.51.100.53", "the saved servers stay in the field");
    // A refused plan shows the backend's words and can be asked again; Vazgeç drops the draft.
    await forward.getByRole("switch", { name: "Üst DNS'e gönder" }).click();
    await forward.getByText("yanıtlanmaz").waitFor();
    expectedFailures = ["/api/konsol/ayarlar/plan"];
    forced.push({ status: 409, body: { error: "Ayarlar değişmiş. Yenileyip yeniden inceleyin." } });
    await page.getByTestId("review-dns").click();
    namesSheet = page.getByRole("dialog", { name: "Yerel ad değişiklikleri" });
    await namesSheet.getByTestId("plan-error").filter({ hasText: "Ayarlar değişmiş. Yenileyip yeniden inceleyin." }).waitFor();
    assert(await namesSheet.getByTestId("apply").isDisabled());
    await namesSheet.getByRole("button", { name: "Yeniden denetle" }).click();
    await namesSheet.getByTestId("plan").waitFor();
    assert.deepEqual(lastSettings("plan"), { revision: data.adlar.revizyon, dns: { ...DNS_BODY2.dns, forward: false } }, "forwarding off keeps the servers");
    await namesSheet.getByRole("button", { name: "Vazgeç" }).click();
    await namesSheet.waitFor({ state: "detached" });
    await page.getByTestId("dns-draft").getByRole("button", { name: "Vazgeç" }).click();
    await page.getByTestId("dns-draft").waitFor({ state: "detached" });
    assert.equal(await guarded(page), false, "the dropped draft no longer asks");
    expectedFailures = [];

    // The local domain: plan (300 s), apply, then the confirmation only from the new address.
    const domainCard = page.getByTestId("domain");
    assert.equal(await domainCard.locator(".card-text").innerText(), "Geçerli: panel.ev. Değişince bütün yerel adlar birlikte değişir; onay yeni adresten verilir.");
    await page.getByTestId("review-domain").click();
    await domainCard.getByText("Yeni yerel alan adını yazın (ör. ev).").waitFor();
    await page.getByTestId("domain-input").fill("Ev");
    assert.equal(await guarded(page), true, "a typed domain asks before the tab closes");
    await page.getByTestId("review-domain").click();
    await domainCard.getByText("Yerel alan adı zaten bu değerde.").waitFor();
    await page.getByTestId("domain-input").fill("-ofis");
    await page.getByTestId("review-domain").click();
    await domainCard.getByText("Küçük harf, rakam ve tire; en çok 63 karakter, tireyle başlamaz ya da bitmez.").waitFor();
    assert.equal(settingsPosts("plan").filter((b) => b.domain).length, 0, "nothing asked while the name is wrong");
    await page.getByTestId("domain-input").fill("ofis");
    await page.getByTestId("review-domain").click();
    const domainSheet = page.getByRole("dialog", { name: "Yerel alan adı değişsin mi?" });
    await domainSheet.getByTestId("plan").waitFor();
    assert.equal(await domainSheet.locator(".modal-desc").innerText(), "ev → ofis");
    assert.deepEqual(lastSettings("plan"), { revision: data.adlar.revizyon, domain: "ofis" });
    assert.match(await domainSheet.getByTestId("plan-window").innerText(), /5:00 içinde onaylamazsanız/);
    assert.match(await domainSheet.locator(".modal-list").innerText(), /100\.64\.0\.2 sunucusuna “Restrict to domain” ile ofis alanını ekleyin/);
    assert.equal(await domainSheet.locator(".plan-address").innerText(), "http://panel.ofis/");
    assert.deepEqual(await domainSheet.locator(".plan-group[data-alan] .plan-title").allInnerTexts(), ["Yerel alan adı"]);
    assert.equal(await domainSheet.getByTestId("apply").innerText(), "Yerel alan adını değiştir");
    await shot(page, "1440-light-alan-plan.png");
    await domainSheet.getByTestId("apply").click();
    await domainSheet.waitFor({ state: "detached" });
    assert.deepEqual(lastSettings("uygula"), { revision: data.adlar.revizyon, domain: "ofis" });
    await page.getByTestId("names-note").filter({ hasText: "Alan adı değişikliği uygulandı; yeni adresten 5 dakika içinde onaylayın." }).waitFor();
    assert.equal(await guarded(page), false, "the applied domain is no draft");
    const domainBanner = page.locator(".pending");
    await domainBanner.waitFor();
    await page.getByTestId("countdown").filter({ hasText: /^(5:00|4:59)$/ }).waitFor();
    assert.equal(await domainBanner.getByTestId("pending-title").innerText(), "Bekleyen değişiklik: Yerel alan adı · ev → ofis");
    const domainNote = domainBanner.getByTestId("pending-domain");
    assert.match(await domainNote.innerText(), /ev → ofis değişiyor; yeni adresten onaylayın/);
    assert.equal(await domainNote.getByRole("link", { name: "panel.ofis" }).getAttribute("href"), "http://panel.ofis/#/baglanti?sekme=adlar");
    assert.equal(await domainNote.getByRole("link", { name: "panel.ev" }).getAttribute("href"), "http://panel.ev/#/baglanti?sekme=adlar");
    assert(await domainBanner.getByTestId("pending-confirm").isDisabled(), "a domain change is confirmed only from the new address");
    assert.equal(await page.getByTestId("domain-pending").getByRole("link").getAttribute("href"), "http://panel.ofis/#/baglanti?sekme=adlar");
    await page.getByTestId("names-locked").waitFor();
    for (const id of ["review-domain", "add-record"]) assert(await page.getByTestId(id).isDisabled(), "no new change while one is pending: " + id);
    assert(await namesCard.getByRole("switch", { name: "nas.ev açık" }).isDisabled());
    await shot(page, "1440-light-alan-bekliyor.png");
    await domainBanner.getByTestId("pending-rollback").click();
    await domainBanner.waitFor({ state: "detached" });
    assert.deepEqual(lastSettings("geri-al"), { id: "p-alan" });
    await page.getByTestId("pending-result").filter({ hasText: "Önceki ayarlar geri yüklendi." }).waitFor();
    await page.getByTestId("domain-pending").waitFor({ state: "detached" });
    await page.getByTestId("names-locked").waitFor({ state: "detached" });
    await page.context().close();
    // A names read that failed says so; nothing can be added.
    expectedFailures = ["/api/konsol/adlar"];
    h.status["/api/konsol/adlar"] = 502;
    page = await open();
    await page.goto(url("#/baglanti?sekme=adlar"));
    await page.getByTestId("names").getByRole("alert").filter({ hasText: "fixture" }).waitFor();
    assert(await page.getByTestId("add-record").isDisabled() && await page.getByTestId("review-domain").isDisabled());
    await page.context().close();
    delete h.status["/api/konsol/adlar"];
    expectedFailures = [];
    data.adlar = names();

    // ================= 1440, 390 and 320 in both themes
    for (const colorScheme of ["light", "dark"]) {
      reset();
      page = await open({ colorScheme });
      await page.goto(url(WG));
      await page.locator('tr[data-cihaz="iphone"]').waitFor();
      await noStyles(page, `1440 ${colorScheme}`);
      assert(await noHorizontalScroll(page), `1440 ${colorScheme}`);
      await shot(page, `1440-${colorScheme}-wireguard.png`, true);
      await page.context().close();
      page = await open({ colorScheme, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, reducedMotion: "reduce" });
      await page.goto(url(WG));
      await page.locator('tr[data-cihaz="iphone"]').waitFor();
      assert.equal(await page.locator('tr[data-cihaz="iphone"]').evaluate((el) => getComputedStyle(el).display), "grid", "devices as cards");
      assert.equal(await page.locator('.bottom-bar [data-nav="baglanti"]').getAttribute("aria-current"), "page", "the bar marks Bağlantı");
      await noStyles(page, `390 ${colorScheme}`);
      assert(await noHorizontalScroll(page), `390 ${colorScheme}`);
      await shot(page, `390-${colorScheme}-wireguard.png`, true);
      await page.getByTestId("wg-add-device").tap();
      const box = await panel(page).boundingBox();
      assert(Math.abs(box.y + box.height - 844) <= 1 && box.width === 390, "the side panel is a bottom sheet on a phone");
      await shot(page, `390-${colorScheme}-wireguard-panel.png`);
      await panel(page).locator(".modal-close").tap();
      await page.setViewportSize({ width: 320, height: 640 });
      await page.waitForFunction(() => innerWidth === 320);
      await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
      await noStyles(page, `320 ${colorScheme}`);
      assert(await noHorizontalScroll(page), `320 ${colorScheme}`);
      await shot(page, `320-${colorScheme}-wireguard.png`, true);
      await page.context().close();
    }

    // Tailscale, Yerel adlar and Genel ad at every width in both themes.
    for (const colorScheme of ["light", "dark"]) {
      for (const [width, height, mobile] of [[1440, 900, false], [390, 844, true], [320, 640, true]]) {
        page = await open({ colorScheme, viewport: { width, height }, ...(mobile ? { isMobile: true, hasTouch: true, reducedMotion: "reduce" } : {}) });
        for (const [name, hash, ready] of [["tailscale", "#/baglanti", "[data-ad=indir]"], ["adlar", "#/baglanti?sekme=adlar", '[data-kayit="yazici.ev"]'],
                                          ["genel-ad", "#/baglanti?sekme=genel-ad", "[data-testid=public-name-wan]"]]) {
          await page.goto(url(hash));
          await page.locator(ready).waitFor();
          await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
          await noStyles(page, `${width} ${colorScheme} ${name}`);
          assert(await noHorizontalScroll(page), `${width} ${colorScheme} ${name}`);
          await shot(page, `${width}-${colorScheme}-${name}.png`, true);
        }
        await page.context().close();
      }
    }

    assert.deepEqual(h.errors, []);
    console.log("PASS: Konsol Bağlantı under the production CSP — the tabs (Tailscale first, ?sekme= in the address, the arrows), Tailscale (the check's " +
      "state in words: Bağlı, Dikkat, Sorun var with the way to Sağlık, no check no state; its detail, IPv4 and IPv6, Konsol's and qBittorrent's " +
      "names, the admin console's links opening outside with noopener), WireGuard (built-in, /api/konsol/wireguard; planned actions through " +
      "the settings transaction, DD-275): networks as tabs (label, port, x/y bağlı, Kapalı, ?ag= across a reload), the network's card (state, " +
      "port, addresses, DNS, devices) above its devices' card, a network opened through the plan (60 s, the pending banner holding the planned " +
      "actions, Onayla) and closed at once (asked in the plan sheet, Vazgeç sends nothing), a stale revision refused, devices (state, DNS " +
      "provider and keepalive, addresses, last seen, traffic, on/off at once), QR and profile only on a click with cache no-store and revoked " +
      "object URLs (QR on load, profile after 10 s), add device (duplicate and name checks, DNS presets, keepalive chips, integer MTU, the QR " +
      "afterwards), DNS and keepalive (custom DNS, invalid custom refused, the new QR offered), delete, the network's name and default DNS with " +
      "its revision (409 on a stale one), regenerate and remove with the typed word sent as onay (devices listed, Geri asks the word again, " +
      "last network warned, at once), add network through the plan (next wgN, port checks, integer port, name, 60 s), off after install with Aç " +
      "(no label, rolled back), turned off with no network, WireGuard'ı kapat at once without a typed word, Aç planned with 60 s, master-wg not " +
      "answering, polling every 10 s only while shown and visible, no request to the removed routes; Yerel adlar (the managed names read-only " +
      "with their owners Konsol, İndirme, Paylaşımlar and Temel, IPv4 and IPv6 in one row, the operator's records added with their checks, " +
      "edited, switched and deleted as a draft with the leave guard, forwarding to a provider or up to four own servers, the exact plan and " +
      "apply bodies committed at once, a refused plan asked again, the local domain's checks, its plan with 300 s, the banner's links to the " +
      "new and old addresses, confirmation only from the new address, everything held while it waits, Geri al; a failed read), Genel ad " +
      "(none, a name elsewhere refused in the sheet, a name here saved with the hub and WireGuard note, removed), 1440/390/320 " +
      "in light and dark. Screenshots: " + h.shots);
  } finally {
    await h.stop();
  }
})().catch((err) => {
  console.error(err);
  console.error("Screenshots: " + h.shots);
  process.exit(1);
});
