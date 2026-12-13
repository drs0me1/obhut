/* Konsol's shell at / (DD-258, DD-267), Genel, its first page (DD-298), and İndirme (generation 3, DD-295): the committed build
   under Data/console/yeni with the real CSP from Data/templates/Caddyfile on every page response, fixture APIs,
   and the event stream served by the suite's own static server (yeni-harness.cjs) so that it can stay open and
   push events. The frame: the five sections, Sistem's count and the top bar's chip (both lead to Sistem →
   Sağlık), the sidebar's cards, the palette (sections, tabs, the theme, İşlemler), İşlemler, the pending banner,
   the theme button, the skip link, phone bars, the app manifest and no service worker, a new
   build while a page is open, polling without a stream, unknown values as —, any other address landing on
   Genel. Genel: the checks that need attention with their tabs, the service, the shares, the connections, the
   version, no action. İndirme: the state in words (active, inactive, failed, activating, an unknown state), the actions
   with their busy state, their errors where they were taken and the focus kept, the torrent port (opening asks
   first, closing acts at once), the image (the check only on a click: güncel, yeni, denetlenemedi; the update
   asked first, followed to its end, a failed or cut-off run), the log on demand, a 503, and the worst values (a
   very long error, channel and digest) at 1440, 390 and 320 in both themes. Fails on any console error, CSP
   violation or page error. Never contacts a server.
   PLAYWRIGHT_MODULE="$(npm root -g)/playwright" node Data/tests/yeni-ui.cjs */
const assert = require("node:assert/strict");

// Documentation values only (RFC 5737/6598 addresses, example names); shapes as in tools/konsol-ui/src/api/sema.ts.
const NOW = 1791845000;
const HEX = "3f9a".repeat(16);
const IMAGE = "registry.example/qbittorrent";
const indirme = (o = {}) => ({ adres: "http://indir.ev", durum: "active", imaj: `${IMAGE}@sha256:${HEX}`, kanal: `${IMAGE}:latest`,
  torrent: { acik: false, port: 6881 }, guncelleniyor: false, guncelleme: null,
  kullanim: { islemci: 3.25, bellek: 191 * 1024 ** 2, alinan: 5.5 * 1024 ** 3, gonderilen: 812 * 1024 ** 2, indirme_hizi: 4 * 1024 ** 2, yukleme_hizi: 300 * 1024 }, ...o });
const LOG = Array.from({ length: 60 }, (_, i) => `2026-12-11T10:${String(i).padStart(2, "0")}:00+03:00 qbittorrent[812]: satır ${i + 1}`).join("\n") + "\n";
// A refusal as long as a real one can be: systemd's reason with the unit, the job and the journal hint.
const LONG_ERROR = "qBittorrent başlatılamadı: konsol-indirme.service için başlatma işi başarısız oldu, çünkü denetim süreci bir hata koduyla çıktı; " +
  "ayrıntı için journalctl -xeu konsol-indirme.service komutunun çıktısına bakın. Birim dosyası /etc/containers/systemd/konsol-indirme.container " +
  "okunamadıysa ya da imaj registry.example/qbittorrent@sha256:" + HEX + " yerelde bulunamadıysa önce imajı güncelleyin.";
const data = {
  kaynaklar: { host: "sunucu", version: "2026.12.11-v3-300", surum: "3.0.0", domain: "ev", os: "Debian GNU/Linux 13 (trixie)", kernel: "6.12.0", uptime: 432000,
    cores: 4, read_at: NOW, sampled_at: NOW, cpu: 2.0, mem: { total: 8300000000, used: 700000000 },
    net: { wan: "203.0.113.10", wan6: "", iface: "eth0", tailscale: "100.64.0.2", tailscale6: "" }, root: "/srv", disk: { total: 250700000000, free: 238000000000 } },
  saglik: { status: "bad", read_at: NOW, checks: [
    { id: "units", name: "Servisler", status: "bad", detail: "Çalışmayan: konsol-indirme.service" },
    { id: "tailscale", name: "Tailscale", status: "ok", detail: "çalışıyor" }] },
  guncelleme: { kurulu: "2026.12.11-v3-300", kurulu_surum: "3.0.0", son: "2026.12.11-v3-300", son_surum: "3.0.0", commit: "0".repeat(40), yeni: false,
    denetlendi: NOW, hata: "", is: { durum: "tamam", hedef: "", mesaj: "", bitis: 0, asama: "" } },
  bekleyen: { bekleyen: null },
  etkinlik: { items: [] },
  // The other sections' first reads (their own suites cover them).
  onarim: { calisiyor: false, kurulu: true, rapor: null },
  adlar: { revizyon: "rev-1", alan: "ev", hatalar: [], adlar: [{ ad: "panel.ev", aile: 4, hedef: "tailscale", kaynak: "base" }], kayitlar: [], yonlendirme: false, sunucular: [] },
  paylasim: { host: "http://100.64.0.2:61010", items: [], max: 32, limits: {} },
  depolama: { read_at: NOW, kok: "/srv", kullananlar: [], hatalar: [] },
  "wireguard/state": { kurulu: true, durduruldu: false, endpoint: "203.0.113.10", max: 10, reserved: [22, 53],
    defaults: { dns: "1.1.1.1, 1.0.0.1", keepalive: 21, mtu: 1420, port: 61001 }, now: NOW, active_window: 45, networks: [], revizyon: "rev-wg" },
  git: { adres: "http://git.ev", durum: "active", imaj: "registry.example/gitea@sha256:" + "c".repeat(64), surum: "1.0.0", depolar: 11 },
  tunel: { merkez: { version: "79cf36f85b31", hub_url: "wss://203.0.113.10:443", fingerprint: "sha256:ab", started_at: "2026-12-12T00:00:00Z",
    dist_available: true, agents_registered: 0, agents_online: 0, server_agent: "obhut", server_targets: ["127.0.0.1:62110"] }, ajanlar: [], kurallar: [] },
};
let expectedFailures = [];  // URL fragments whose failed loads (4xx/5xx) are part of the scenario
const h = require("./yeni-harness.cjs").create({ name: "konsol-yeni-ui", url: process.env.KONSOL_URL || "http://127.0.0.1:8768", data,
  expected: () => expectedFailures });
const { base, shots, status, calls, errors, stream, push, waitFor, newPage, count, noHorizontalScroll, shot } = h;
h.handlers["/api/state"] = () => ({ body: { root: "/srv", writable: true, textLimit: 1048576, trash: { count: 0, size: 0 },
  disk: { total: 250700000000, free: 238000000000, used: 0, mount: false } } });
h.handlers["/api/list"] = () => ({ body: { path: "", entries: [], skipped: 0 } });
h.handlers["/api/extract"] = () => ({ body: { durum: "yok", arsiv: "", klasor: "", sonuc: "", mesaj: "" } });
h.handlers["/api/trash"] = () => ({ body: { items: [] } });

// ---- İndirme's server: the view, the actions (each may be held back or refused), the image check and update, the log
const srv = { view: indirme(), read: null, act: null, hold: null, check: { durum: "guncel", hata: "" }, checkReply: null, updateReply: null, log: LOG, logReply: null };
const EFFECT = {
  // As the backend: no use while stopped; after a start the rates wait for a second read.
  baslat: (v) => { v.durum = "active"; v.kullanim = { ...indirme().kullanim, islemci: null, indirme_hizi: null, yukleme_hizi: null }; },
  durdur: (v) => { v.durum = "inactive"; v.kullanim = null; },
  "yeniden-baslat": (v) => { v.durum = "active"; },
  "torrent-ac": (v) => { v.torrent.acik = true; },
  "torrent-kapat": (v) => { v.torrent.acik = false; },
};
/** A promise the next action waits for, and its release. */
function holdNext() {
  let release;
  srv.hold = new Promise((resolve) => { release = resolve; });
  return () => release();
}
h.handlers["/api/konsol/indirme"] = () => srv.read ?? { body: srv.view };
h.handlers["/api/konsol/indirme/eylem"] = async (req) => {
  const held = srv.hold;
  srv.hold = null;
  if (held) await held;
  const refused = srv.act;
  srv.act = null;
  if (refused) return refused;
  EFFECT[req.body.eylem](srv.view);
  return { body: { ok: true } };
};
h.handlers["/api/konsol/git/eylem"] = (req) => {
  data.git.durum = req.body.eylem === "durdur" ? "inactive" : "active";
  return { body: { ok: true } };
};
h.handlers["/api/konsol/indirme/imaj"] = (req) => {
  if (req.method === "GET") return srv.checkReply ?? { body: srv.check };
  const refused = srv.updateReply;
  srv.updateReply = null;
  if (refused) return refused;
  srv.view.guncelleniyor = true;
  srv.view.guncelleme = { durum: "calisiyor", mesaj: "", bitis: null };
  return { status: 202, body: { ok: true } };
};
h.handlers["/api/konsol/indirme/gunluk"] = () => srv.logReply ?? { contentType: "text/plain; charset=utf-8", body: srv.log };
const eylemler = () => h.posts("indirme/eylem").map((b) => b.eylem);

const badge = (page, id) => page.locator(`.sidebar [data-badge="${id}"]`);
const optionLabels = (page) => page.locator(".palette-option .palette-label").allInnerTexts();
const clippedBarLabels = (page) => page.locator(".bottom-bar .bb-item span").evaluateAll((els) => els.filter((e) => e.scrollWidth > e.clientWidth + 0.5).map((e) => e.textContent));
const focused = (page) => page.evaluate(() => {
  const e = document.activeElement;
  return e === document.body ? "body" : e.dataset.eylem || e.dataset.testid || e.getAttribute("aria-label") || e.tagName;
});

(async () => {
  // The suite tests the committed build: it must match its sources and name the pinned packages it bundles.
  h.checkBuild();

  await h.start();
  try {
    // ================= desktop, light, live stream: / opens Genel (DD-298)
    let page = await newPage();
    const fontRequests = [];
    page.on("request", (r) => { if (r.resourceType() === "font") fontRequests.push(r.url()); });
    await page.goto(new URL("/", base).href);
    await page.waitForURL((u) => u.pathname === "/" && u.hash === "#/genel");
    const h1 = page.locator("main h1");
    assert.equal(await h1.innerText(), "Genel");
    assert.equal(await page.title(), "Genel · Konsol");
    assert.equal(await page.getByTestId("page-desc").innerText(), "Sunucunun bir bakışta durumu: dikkat isteyenler, indirme, paylaşımlar, bağlantılar.");
    await page.locator(".brand-host").filter({ hasText: "sunucu · panel.ev" }).waitFor();
    assert.deepEqual(await page.locator(".sidebar .nav-item .nav-label").allInnerTexts(), ["Genel", "Servisler", "Dosyalar", "Bağlantı", "Sistem"]);
    assert.deepEqual(await page.locator('.sidebar .nav-item[aria-current="page"]').allInnerTexts(), ["Genel"]);
    await badge(page, "sistem").filter({ hasText: /^1$/ }).waitFor();
    assert.equal(await page.locator(".sidebar [data-badge]").count(), 1, "only Sistem carries a count");
    assert.match(await badge(page, "sistem").getAttribute("class"), /badge-danger/);
    assert.equal(await page.locator(".sidebar").getByRole("link", { name: /^Sistem\s*,\s*1 hata$/ }).count(), 1, "the count's meaning is spoken, the digit is not");
    const chip = page.locator(".desktop-tools .chip");
    assert.equal(await chip.innerText(), "1 konu");
    assert.match(await chip.getAttribute("class"), /chip-danger/);
    assert.equal(await chip.getAttribute("href"), "#/sistem", "the count opens Sistem → Sağlık");
    assert.equal(await page.getByTestId("tailscale").innerText(), "Tailscale bağlı");
    assert.match(await page.getByTestId("tailscale").getAttribute("class"), /is-ok/);
    assert.equal(await page.getByTestId("version").innerText(), "Obhut 3.0.0 · güncel");
    assert.equal(await page.locator(".pending").count(), 0);
    assert.deepEqual(await h.styleAttributes(page), [], "no style attributes");
    // DD-268: installable as an app; the manifest opens Genel, its icons answer, nothing registers a service worker.
    const cdp = await page.context().newCDPSession(page);
    const manifest = await cdp.send("Page.getAppManifest");
    assert.match(manifest.url, /\/manifest\.json$/);
    assert.deepEqual(manifest.errors, [], "the manifest parses without an error");
    const declared = JSON.parse(manifest.data);
    assert.deepEqual([declared.name, declared.short_name, declared.start_url, declared.scope, declared.display],
      ["Obhut Konsol", "Obhut", "/#/genel", "/", "standalone"]);
    for (const icon of declared.icons) {
      const res = await page.request.get(new URL(icon.src, base).href);
      assert.equal(res.status(), 200, icon.src);
      assert.equal(res.headers()["content-type"], icon.type, icon.src);
    }
    assert.equal(await page.evaluate(() => navigator.serviceWorker?.controller ?? null), null, "no service worker");
    // DD-297: the device's own type faces; no font is fetched.
    assert.deepEqual(fontRequests, [], "no font requested");
    assert.match(await h1.evaluate((el) => getComputedStyle(el).fontFamily), /^ui-rounded/);

    // ---- Genel: what needs attention (each with the tab that settles it), the service, the shares, the connections,
    // the server; it runs nothing itself.
    const attention = page.getByTestId("genel-dikkat");
    const unitsItem = attention.locator('[data-denetim="units"]');
    await unitsItem.waitFor();
    assert.equal(await attention.locator(".genel-item").count(), 1, "only the check that is not ok");
    assert.equal(await unitsItem.locator(".pill").innerText(), "Sorun var");
    assert.equal(await unitsItem.getByRole("link", { name: "İndirme" }).getAttribute("href"), "#/servisler", "a stopped download unit leads to Servisler → İndirme");
    await page.getByTestId("genel-indirme").locator(".pill").filter({ hasText: "Çalışıyor" }).waitFor();
    assert.equal(await page.getByTestId("genel-torrent").innerText(), "Kapalı\ntorrent portu 6881");
    assert.equal(await page.getByTestId("genel-indirme").getByRole("link", { name: "qBittorrent'i aç" }).getAttribute("href"), "http://indir.ev");
    // DD-303: each service card's head is the link to its tab; there is no separate "go to" button.
    assert.equal(await page.getByTestId("genel-indirme").locator(".svc-head").getAttribute("href"), "#/servisler");
    assert.equal(await page.getByTestId("genel-git").locator(".svc-head").getAttribute("href"), "#/servisler?sekme=git");
    assert.equal(await page.getByTestId("genel-paylasimlar").locator(".svc-head").getAttribute("href"), "#/dosyalar?sekme=paylasimlar");
    assert.deepEqual(await page.getByTestId("genel-indirme").getByRole("link").allInnerTexts(), ["İndirme\nÇalışıyor", "qBittorrent'i aç"]);
    assert.equal(await page.getByTestId("genel-acik-paylasim").innerText(), "0");
    // The four figure tiles: CPU, memory and disk as shares with their bars, and how long the server has been up.
    assert.deepEqual(await page.getByTestId("genel-kaynaklar").locator(".metric-label").allInnerTexts(), ["İşlemci", "Bellek", "Disk", "Açık kalma"]);
    assert.equal(await page.getByTestId("genel-islemci").innerText(), "%2");
    assert.equal(await page.getByTestId("genel-kaynaklar").locator(".usage").count(), 3);
    await page.getByTestId("genel-wireguard").locator(".pill").filter({ hasText: "Ağ yok" }).waitFor();
    assert.equal(await page.getByTestId("genel-tailscale").locator(".pill").innerText(), "Tailscale bağlı");
    assert.equal(await page.getByTestId("genel-tailscale").getAttribute("href"), "#/baglanti");
    assert.equal(await page.getByTestId("genel-surum").innerText(), "3.0.0 · güncel");
    assert.equal(await page.locator(".genel-page").getByRole("button").count(), 0, "Genel has links, no actions");
    assert(await noHorizontalScroll(page));
    assert.deepEqual(await h.styleAttributes(page), []);
    await shot(page, "1440-light-genel.png", true);
    await unitsItem.getByRole("link", { name: "İndirme" }).click();
    await page.waitForURL((u) => u.hash === "#/servisler");
    await h1.filter({ hasText: "Servisler" }).waitFor();
    assert.equal(await page.title(), "Servisler · Konsol");
    assert.equal(await page.getByTestId("page-desc").innerText(), "İndirme ve Git: sunucuda çalışan iki servis.");
    assert.deepEqual(await page.locator('.sidebar .nav-item[aria-current="page"]').allInnerTexts(), ["Servisler"]);
    assert.equal(await page.getByRole("tab", { name: "İndirme" }).getAttribute("aria-selected"), "true", "İndirme is Servisler' first tab");

    // ---- İndirme: the running service
    const service = page.getByTestId("indirme-service");
    const pill = page.getByTestId("indirme-state");
    await pill.filter({ hasText: "Çalışıyor" }).waitFor();
    assert.match(await pill.getAttribute("class"), /pill-ok/);
    assert.equal(await page.getByTestId("indirme-line").innerText(), "qBittorrent çalışıyor.");
    const open = page.getByTestId("indirme-open");
    assert.equal(await open.innerText(), "qBittorrent'i aç");
    assert.deepEqual([await open.getAttribute("href"), await open.getAttribute("target"), await open.getAttribute("rel")], ["http://indir.ev", "_blank", "noopener"]);
    assert.match(await open.getAttribute("class"), /btn-primary/, "opening qBittorrent is the page's first action");
    assert.equal(await service.locator("[data-eylem]").count(), 0, "no Başlat while it runs; restart and stop wait in the menu");
    // DD-303: Yeniden başlat and Durdur are in the "⋯" menu: it says what it holds, opens on a click, ↓ moves, Esc
    // closes it and gives the focus back.
    const more = service.getByTestId("more");
    assert.deepEqual([await more.getAttribute("aria-haspopup"), await more.getAttribute("aria-expanded"), await more.getAttribute("aria-label")],
      ["menu", "false", "qBittorrent'in diğer eylemleri"]);
    await more.click();
    const menu = service.getByRole("menu");
    assert.equal(await more.getAttribute("aria-expanded"), "true");
    assert.deepEqual(await menu.getByRole("menuitem").evaluateAll((els) => els.map((e) => e.dataset.eylem)), ["yeniden-baslat", "durdur"]);
    assert.equal(await focused(page), "yeniden-baslat", "the menu's first item has the focus");
    await page.keyboard.press("ArrowDown");
    assert.equal(await focused(page), "durdur");
    await page.keyboard.press("ArrowDown");
    assert.equal(await focused(page), "yeniden-baslat", "↓ from the last wraps to the first");
    await shot(page, "1440-light-indirme-menu.png");
    await page.keyboard.press("Escape");
    await menu.waitFor({ state: "detached" });
    assert.equal(await focused(page), "more", "Esc gives the focus back to the button");
    await more.click();
    await page.getByTestId("indirme-line").click();
    await menu.waitFor({ state: "detached" });
    const fromMenu = async (eylem) => {
      if (await more.getAttribute("aria-expanded") !== "true") await more.click();
      await menu.locator(`[data-eylem="${eylem}"]`).click();
    };
    assert.equal(await page.getByTestId("indirme-address").innerText(), "http://indir.ev");
    // The container's use as figure tiles: the speed both ways, CPU as a share of the whole server, memory; the totals.
    assert.deepEqual(await page.getByTestId("indirme-kullanim").locator(".metric-value").allInnerTexts(), ["4 MB/sn", "300 KB/sn", "%3,3", "191 MB"]);
    assert.equal(await page.getByTestId("kullanim-toplam").innerText(), "Servis açıldığından beri: indirilen 5,5 GB · yüklenen 812 MB");
    assert.equal(await page.getByTestId("torrent-switch").getAttribute("aria-checked"), "false");
    assert.equal(await page.getByTestId("torrent-state").innerText(), "Port 6881 kapalı; indirmeler sürer, ama gelen bağlantı olmaz.");
    assert.equal(await page.getByTestId("image-channel").innerText(), `${IMAGE}:latest`);
    assert.equal(await page.getByTestId("image-digest").innerText(), "sha256:" + HEX.slice(0, 12));
    assert.equal(await page.getByTestId("image-digest").getAttribute("title"), "sha256:" + HEX, "the full digest on hover");
    assert.equal(await page.getByTestId("image-check").innerText(), "Kanalda yeni imaj olup olmadığı denetlenmedi.");
    assert.equal(count("indirme/imaj"), 0, "the registry is asked only on a click");
    assert.equal(count("indirme/gunluk"), 0, "the log is read only on a click");
    assert.equal(await page.getByTestId("log-text").count(), 0);
    assert(await noHorizontalScroll(page));
    await shot(page, "1440-light-indirme.png", true);

    // Yeniden başlat from the menu, held: the menu closes and its button is busy; the card says what is happening;
    // every other action waits; the focus is on the menu's button.
    let release = holdNext();
    await fromMenu("yeniden-baslat");
    await menu.waitFor({ state: "detached" });
    assert.equal(await more.getAttribute("aria-busy"), "true");
    assert.equal(await page.getByTestId("indirme-busy").innerText(), "Yeniden başlatılıyor… Servis hazır olana kadar bekleniyor; birkaç dakika sürebilir.");
    assert.equal(await page.getByTestId("image-update").getAttribute("aria-disabled"), "true");
    assert(await page.getByTestId("torrent-switch").isDisabled(), "the torrent switch waits too");
    await more.click();
    assert.equal(await menu.locator('[data-eylem="durdur"]').getAttribute("aria-disabled"), "true");
    await menu.locator('[data-eylem="durdur"]').click({ force: true });  // aria-disabled keeps it clickable: it must do nothing
    await shot(page, "1440-light-indirme-busy.png");
    release();
    await page.getByTestId("indirme-note").filter({ hasText: "qBittorrent yeniden başlatıldı." }).waitFor();
    assert.equal(await page.locator('.indirme-page [role="status"]').first().innerText(), "qBittorrent yeniden başlatıldı.", "the result is announced");
    assert.deepEqual(eylemler(), ["yeniden-baslat"], "nothing else was sent while it waited");
    assert.equal(await focused(page), "more", "the focus stays on the menu's button, never on the page");

    // Durdur: the menu goes and Başlat comes; the focus moves to Başlat, never to the page.
    await fromMenu("durdur");
    await pill.filter({ hasText: "Durdu" }).waitFor();
    assert.match(await pill.getAttribute("class"), /pill-neutral/);
    assert.equal(await page.getByTestId("indirme-line").innerText(), "qBittorrent durduruldu; indirmeler bekliyor.");
    assert.deepEqual(await service.locator("[data-eylem]").evaluateAll((els) => els.map((e) => e.dataset.eylem)), ["baslat"]);
    assert.equal(await focused(page), "baslat", "Durdur went away: the focus is on Başlat");
    assert.equal(await page.getByTestId("indirme-kullanim").count(), 0, "no use figures while it is stopped");

    // A refused start: the error stays under the service's buttons, wraps, and the next try clears it.
    expectedFailures = ["/api/konsol/indirme/eylem"];
    srv.act = { status: 500, body: { error: LONG_ERROR } };
    await service.locator('[data-eylem="baslat"]').click();
    const serviceError = page.getByTestId("indirme-error");
    await serviceError.filter({ hasText: "konsol-indirme.service" }).waitFor();
    assert.equal(await serviceError.innerText(), LONG_ERROR);
    assert.equal(await serviceError.getAttribute("role"), "alert");
    assert.equal(await service.getByTestId("indirme-error").count(), 1, "the error is in the service's card");
    assert.equal(await page.getByTestId("torrent-error").count(), 0);
    assert.equal(await focused(page), "baslat");
    assert(await noHorizontalScroll(page));
    await shot(page, "1440-light-indirme-error.png", true);
    await service.locator('[data-eylem="baslat"]').click();
    await pill.filter({ hasText: "Çalışıyor" }).waitFor();
    await serviceError.waitFor({ state: "detached" });
    assert.equal(await focused(page), "more", "Başlat went away: the focus is on the menu's button");
    // Just started: memory and totals at once, the CPU share and the speed after the next read.
    assert.equal(await page.getByTestId("kullanim-islemci").innerText(), "Ölçülüyor…");
    assert.equal(await page.getByTestId("kullanim-indirme").innerText(), "Ölçülüyor…");
    assert.equal(await page.getByTestId("kullanim-yukleme").innerText(), "Ölçülüyor…");
    assert.equal(await page.getByTestId("kullanim-bellek").innerText(), "191 MB");
    expectedFailures = [];

    // The states in words: failed, activating (read every 2 s while it changes), an unknown state.
    for (const [durum, text, tone, line] of [
      ["failed", "Hata verdi", "danger", "qBittorrent hata verip durdu. Günlüğe bakıp yeniden başlatın."],
      ["activating", "Başlıyor", "accent", "qBittorrent başlıyor…"],
      ["bilinmiyor", "Bilinmiyor", "warning", "Servisin durumu okunamadı."],
    ]) {
      srv.view.durum = durum;
      await page.reload();
      await pill.filter({ hasText: text }).waitFor();
      assert.match(await pill.getAttribute("class"), new RegExp("pill-" + tone), durum);
      assert.equal(await page.getByTestId("indirme-line").innerText(), line);
      if (durum === "failed") assert.deepEqual(await service.locator("[data-eylem]").evaluateAll((els) => els.map((e) => e.dataset.eylem)), ["baslat"]);
      if (durum === "activating") {
        const before = count("indirme");
        await waitFor(() => count("indirme") >= before + 2, "read every 2 s while it starts", 5000);
        srv.view.durum = "active";
        await pill.filter({ hasText: "Çalışıyor" }).waitFor({ timeout: 4000 });
      }
    }
    srv.view.durum = "active";
    await page.reload();
    await pill.filter({ hasText: "Çalışıyor" }).waitFor();

    // ---- the torrent port: opening asks first and names the internet and the port; Vazgeç and Esc send nothing.
    const sw = page.getByTestId("torrent-switch");
    await sw.click();
    let dialog = page.getByRole("dialog", { name: "Torrent portu 6881 internete açılsın mı?" });
    await dialog.waitFor();
    assert.match(await page.getByTestId("torrent-ask").innerText(), /Port 6881 \(TCP ve UDP\) sunucunun internet adresinde yayınlanır/);
    assert.equal(await page.evaluate(() => document.activeElement.textContent.trim()), "Vazgeç", "the safe choice has the focus");
    await shot(page, "1440-light-torrent-ask.png");
    await page.keyboard.press("Escape");
    await dialog.waitFor({ state: "detached" });
    assert.equal(await focused(page), "torrent-switch", "the focus is back on the switch");
    await sw.click();
    await dialog.waitFor();
    await dialog.getByRole("button", { name: "Vazgeç" }).click();
    await dialog.waitFor({ state: "detached" });
    assert.deepEqual(eylemler(), ["yeniden-baslat", "durdur", "baslat", "baslat"], "no torrent action without the confirmation");
    release = holdNext();
    await sw.click();
    await dialog.waitFor();
    await page.getByTestId("torrent-go").click();
    await dialog.waitFor({ state: "detached" });
    await page.getByTestId("torrent-state").filter({ hasText: "Açılıyor…" }).waitFor();
    assert.equal(await sw.getAttribute("aria-busy"), "true");
    assert.equal(await focused(page), "torrent-switch", "the focus is not lost while it opens");
    release();
    await page.locator('[data-testid="torrent-switch"][aria-checked="true"]').waitFor();
    assert.equal(await page.getByTestId("torrent-state").innerText(), "Port 6881 (TCP ve UDP) internete açık; eşler bu sunucuya bağlanabilir.");
    assert.equal(await page.getByTestId("indirme-note").innerText(), "Torrent portu internete açıldı.");
    assert.equal(await focused(page), "torrent-switch");
    // Closing acts at once; a refusal stays in the torrent card.
    await sw.click();
    await page.locator('[data-testid="torrent-switch"][aria-checked="false"]').waitFor();
    assert.equal(await page.getByRole("dialog").count(), 0, "closing asks nothing");
    assert.deepEqual(eylemler().slice(-2), ["torrent-ac", "torrent-kapat"]);
    expectedFailures = ["/api/konsol/indirme/eylem"];
    srv.act = { status: 409, body: { error: "Başka bir işlem sürüyor; bitince yeniden deneyin." } };
    await sw.click();
    await dialog.waitFor();
    await page.getByTestId("torrent-go").click();
    await page.getByTestId("torrent-error").filter({ hasText: "Başka bir işlem sürüyor; bitince yeniden deneyin." }).waitFor();
    assert.equal(await page.getByTestId("indirme-error").count(), 0, "the service's card stays clear");
    assert.equal(await sw.getAttribute("aria-checked"), "false");
    expectedFailures = [];

    // ---- the image: the check on a click (güncel, yeni, denetlenemedi, a refused read).
    const checkRun = page.getByTestId("image-check-run");
    const checkLine = page.getByTestId("image-check");
    const update = page.getByTestId("image-update");
    const lineHeight = await checkLine.evaluate((e) => e.getBoundingClientRect().height);
    await checkRun.click();
    await checkLine.filter({ hasText: "İmaj güncel." }).waitFor();
    assert.match(await checkLine.getAttribute("class"), /ok-text/);
    assert.equal(await checkLine.evaluate((e) => e.getBoundingClientRect().height), lineHeight, "the line keeps its height");
    assert.equal(count("indirme/imaj"), 1);
    srv.check = { durum: "yeni", hata: "" };
    await checkRun.click();
    await checkLine.filter({ hasText: "Kanalda yeni bir imaj var." }).waitFor();
    assert.match(await update.getAttribute("class"), /btn-primary/, "a new image makes Güncelle the primary action");
    srv.check = { durum: "denetlenemedi", hata: "Kayıt defteri 503 döndürdü." };
    await checkRun.click();
    await checkLine.filter({ hasText: "Denetlenemedi: Kayıt defteri 503 döndürdü." }).waitFor();
    assert.match(await checkLine.getAttribute("class"), /warn-text/);
    assert.match(await update.getAttribute("class"), /btn-secondary/);
    expectedFailures = ["/api/konsol/indirme/imaj"];
    srv.checkReply = { status: 502, body: { error: "Konteyner aracı yanıt vermedi." } };
    await checkRun.click();
    await checkLine.filter({ hasText: "Denetlenemedi: Konteyner aracı yanıt vermedi." }).waitFor();
    srv.checkReply = null;
    expectedFailures = [];

    // Güncelle: asked first (Vazgeç has the focus); a refusal stays in the dialog.
    await update.click();
    dialog = page.getByRole("dialog", { name: "qBittorrent'in imajı güncellensin mi?" });
    await dialog.waitFor();
    assert(await dialog.getByText(`${IMAGE}:latest`).isVisible(), "the dialog names the channel");
    assert.equal(await page.evaluate(() => document.activeElement.textContent.trim()), "Vazgeç");
    expectedFailures = ["/api/konsol/indirme/imaj"];
    srv.updateReply = { status: 409, body: { error: "Bir güncelleme zaten sürüyor." } };
    await page.getByTestId("update-go").click();
    await page.getByTestId("update-ask-error").filter({ hasText: "Bir güncelleme zaten sürüyor." }).waitFor();
    assert(await dialog.isVisible(), "the dialog stays open with its refusal");
    expectedFailures = [];
    // The update runs: the page follows it every 2 s, everything else waits, the focus stays on Güncelle.
    await page.getByTestId("update-go").click();
    await dialog.waitFor({ state: "detached" });
    await page.getByTestId("image-updating").filter({ hasText: "İmaj güncelleniyor…" }).waitFor();
    assert.equal(await focused(page), "image-update", "the focus returns to Güncelle, which waits");
    assert.equal(await update.getAttribute("aria-disabled"), "true");
    assert.equal(await checkRun.getAttribute("aria-disabled"), "true");
    await service.getByTestId("more").click();
    assert.equal(await service.locator('[data-eylem="durdur"]').getAttribute("aria-disabled"), "true");
    await page.keyboard.press("Escape");
    assert(await sw.isDisabled());
    assert.equal(await page.getByTestId("indirme-note").innerText(), "İmaj güncellemesi başladı.");
    await shot(page, "1440-light-image-updating.png");
    const readsBefore = count("indirme");
    await waitFor(() => count("indirme") >= readsBefore + 2, "read every 2 s while the image updates", 5000);
    Object.assign(srv.view, { guncelleniyor: false, guncelleme: { durum: "tamam", mesaj: "İmaj güncellendi.", bitis: NOW + 7200 } });
    const result = page.getByTestId("image-result");
    await result.filter({ hasText: "İmaj güncellendi." }).waitFor({ timeout: 4000 });
    assert.match(await result.getAttribute("class"), /notice-ok/);
    assert.equal(await checkLine.innerText(), "Kanalda yeni imaj olup olmadığı denetlenmedi.", "the check's answer was about the old image");
    assert.equal(await update.getAttribute("aria-disabled"), null, "Güncelle is free again");
    // A failed run.
    await update.click();
    await page.getByTestId("update-go").click();
    await page.getByTestId("image-updating").waitFor();
    Object.assign(srv.view, { guncelleniyor: false, guncelleme: { durum: "hata", mesaj: "İmaj indirilemedi: bağlantı zaman aşımına uğradı.", bitis: NOW + 7300 } });
    await result.filter({ hasText: "Güncelleme başarısız: İmaj indirilemedi: bağlantı zaman aşımına uğradı." }).waitFor({ timeout: 4000 });
    assert.match(await result.getAttribute("class"), /notice-danger/);
    // A run cut off (its record still says calisiyor when the job is gone).
    await update.click();
    await page.getByTestId("update-go").click();
    await page.getByTestId("image-updating").waitFor();
    Object.assign(srv.view, { guncelleniyor: false, guncelleme: { durum: "calisiyor", mesaj: "", bitis: null } });
    await result.filter({ hasText: "Güncelleme yarıda kaldı; sonucu okunamadı. İmajı yeniden denetleyin." }).waitFor({ timeout: 4000 });
    // A failed run from before the page was opened.
    srv.view.guncelleme = { durum: "hata", mesaj: "İmaj indirilemedi.", bitis: NOW - 3600 };
    await page.reload();
    await page.getByTestId("image-last-failure").filter({ hasText: /^Son güncelleme başarısız \(.+\): İmaj indirilemedi\.$/ }).waitFor();
    srv.view.guncelleme = null;

    // ---- the log on demand: monospace, bounded, at its end; Yenile reads it again; a refusal is shown.
    const logLoad = page.getByTestId("log-load");
    assert.equal(await logLoad.innerText(), "Göster");
    await logLoad.click();
    const logText = page.getByTestId("log-text");
    await logText.waitFor();
    assert.equal(await logText.innerText(), LOG.trimEnd());
    assert.match(await logText.evaluate((e) => getComputedStyle(e).fontFamily), /mono/i);
    const box = await logText.evaluate((e) => ({ max: getComputedStyle(e).maxHeight, scroll: e.scrollHeight > e.clientHeight, end: e.scrollTop + e.clientHeight >= e.scrollHeight - 2 }));
    assert.notEqual(box.max, "none", "the log has a bounded height");
    assert(box.scroll && box.end, "the log scrolls and shows its last lines");
    assert.equal(await logLoad.innerText(), "Yenile");
    await shot(page, "1440-light-log.png", true);
    srv.log = LOG + "2026-12-11T11:00:00+03:00 qbittorrent[812]: yeni satır\n";
    await logLoad.click();
    await logText.filter({ hasText: "yeni satır" }).waitFor();
    assert.equal(count("indirme/gunluk"), 2);
    expectedFailures = ["/api/konsol/indirme/gunluk"];
    srv.logReply = { status: 503, body: { error: "Günlük okunamadı." } };
    await logLoad.click();
    await page.getByTestId("log-error").filter({ hasText: "Günlük okunamadı." }).waitFor();
    srv.logReply = null;
    expectedFailures = [];

    // ---- a view the server cannot read (503): the reason and Yeniden dene.
    expectedFailures = ["/api/konsol/indirme"];
    srv.read = { status: 503, body: { error: "qBittorrent'in durumu okunamadı." } };
    await page.reload();
    const loadError = page.getByTestId("indirme-load-error");
    await loadError.filter({ hasText: "qBittorrent'in durumu okunamadı." }).waitFor();
    assert.equal(await page.getByTestId("indirme-service").count(), 0, "no invented state");
    await shot(page, "1440-light-indirme-503.png");
    srv.read = null;
    await page.getByTestId("indirme-retry").click();
    await pill.filter({ hasText: "Çalışıyor" }).waitFor();
    await loadError.waitFor({ state: "detached" });
    expectedFailures = [];

    // ---- the shell: the stream (one fetch with X-Konsol and Accept: text/event-stream).
    await waitFor(() => stream.clients.size >= 1, "event stream connected");
    await page.locator('.app[data-baglanti="canli"]').waitFor();
    assert.deepEqual(stream.headers[0], { konsol: "1", accept: "text/event-stream" });
    push("saglik", { status: "ok", read_at: NOW + 100, checks: data.saglik.checks.map((c) => ({ ...c, status: "ok", detail: "çalışıyor" })) });
    await badge(page, "sistem").waitFor({ state: "detached" });
    await chip.filter({ hasText: /^Her şey yolunda$/ }).waitFor();
    assert.match(await chip.getAttribute("class"), /chip-ok/);
    push("kaynaklar", { ...data.kaynaklar, domain: "ev2" });
    await page.locator(".brand-host").filter({ hasText: "sunucu · panel.ev2" }).waitFor();
    // Unknown events and comments are ignored; data split over several lines is joined.
    for (const res of stream.clients) res.write(": canli\n\nevent: bilinmeyen\ndata: {}\n\nevent: kaynaklar\ndata: {\"host\":\"sunucu\",\"version\":\"2026.12.11-v3-300\",\ndata: \"domain\":\"ev\"}\n\n");
    await page.locator(".brand-host").filter({ hasText: /^sunucu · panel\.ev$/ }).waitFor();

    // Running jobs and İşlemler.
    const job = { tur: "guncelleme", id: "a".repeat(32), ad: "Obhut güncellemesi", durum: "calisiyor", adim: "Kurulum çalışıyor", bitis: null };
    push("islemler", { items: [job] });
    const activity = page.getByRole("button", { name: "İşlemler, 1 çalışıyor" });
    await activity.waitFor();
    await activity.click();
    const drawer = page.getByRole("dialog", { name: "İşlemler" });
    await drawer.waitFor();
    assert.equal(await page.evaluate(() => document.querySelector(".app").inert), true, "the page behind the drawer is inert");
    assert.equal(await page.evaluate(() => document.activeElement.getAttribute("aria-label")), "Kapat");
    assert.equal(await drawer.locator(".job-name").innerText(), "Obhut güncellemesi");
    assert.equal(await drawer.locator(".job-meta").innerText(), "Güncelleme · Kurulum çalışıyor");
    assert.equal(await drawer.locator(".pill").innerText(), "Çalışıyor");
    assert.equal(await drawer.getByTestId("connection").innerText(), "Canlı bağlantı açık.");
    for (let n = 0; n < 3; n++) await page.keyboard.press("Tab");
    assert(await drawer.evaluate((d) => d.contains(document.activeElement)), "Tab stays in the drawer");
    await shot(page, "1440-light-drawer.png");
    await page.keyboard.press("Escape");
    await drawer.waitFor({ state: "detached" });
    assert.equal(await page.evaluate(() => document.activeElement.classList.contains("activity-btn")), true, "focus returns to İşlemler");
    const checksBefore = count("guncelleme");
    push("islemler", { items: [{ ...job, durum: "tamam", adim: "", bitis: NOW + 100 }] });
    await waitFor(() => count("guncelleme") > checksBefore, "a finished update job reads the update state again");
    await page.getByRole("button", { name: "İşlemler", exact: true }).click();
    await drawer.locator(".empty").filter({ hasText: "Şu an çalışan işlem yok" }).waitFor();
    assert.equal(await drawer.locator('.job[data-durum="tamam"] .pill').innerText(), "Tamamlandı");
    await drawer.getByRole("button", { name: "Kapat" }).click();
    await drawer.waitFor({ state: "detached" });

    // A pending settings change: the banner names it and counts down locally from `seconds`.
    push("bekleyen", { bekleyen: { id: "p1", phase: "awaiting", seconds: 45 } });
    const banner = page.locator(".pending");
    await banner.waitFor();
    assert.equal(await banner.getByTestId("pending-title").innerText(), "Bekleyen değişiklik: Yerel adlar", "a change that names no subject is the local names'");
    assert.match(await page.getByTestId("countdown").innerText(), /^0:4[45]$/);
    assert.deepEqual(await banner.locator(".pending-actions button").allInnerTexts(), ["Onayla", "Geri al"]);
    await page.getByTestId("countdown").filter({ hasText: /^0:4[0-3]$/ }).waitFor({ timeout: 4000 });
    await shot(page, "1440-light-pending.png");
    push("bekleyen", { bekleyen: { id: "p2", phase: "awaiting", seconds: 50, wireguard: { eylem: "ag-ekle", iface: "wg1" } } });
    await banner.getByTestId("pending-title").filter({ hasText: "Bekleyen değişiklik: WireGuard ağı ekle" }).waitFor();
    push("bekleyen", { bekleyen: { id: "p3", phase: "awaiting", seconds: 290, domain: { old: "ev", new: "evim" } } });
    await banner.getByTestId("pending-title").filter({ hasText: "Bekleyen değişiklik: Yerel alan adı · ev → evim" }).waitFor();
    push("bekleyen", { bekleyen: { id: "p3", phase: "applying", seconds: 170 } });
    await banner.locator(".pending-detail").filter({ hasText: "Değişiklik sunucuda uygulanıyor…" }).waitFor();
    assert.equal(await page.getByTestId("countdown").count(), 0, "no countdown while applying");
    push("bekleyen", { bekleyen: null });
    await banner.waitFor({ state: "detached" });

    // The server closes each stream with "kapat" after a while; the page reconnects at once.
    await waitFor(() => Date.now() - stream.lastConnect > 5500, "stream older than the planned-close minimum", 8000);
    const before = stream.connections;
    for (const res of stream.clients) { res.write('event: kapat\ndata: {"neden":"sure"}\n\n'); res.end(); }
    const closedAt = Date.now();
    await waitFor(() => stream.connections === before + 1 && stream.clients.size === 1, "reconnect after kapat", 2500);
    assert(Date.now() - closedAt < 2000, "reconnected without waiting for retry");

    // The command palette: Ctrl+K, two groups, Turkish-aware filtering, keyboard, Enter navigates.
    await page.locator("main h1").click();
    await page.keyboard.press("Control+K");
    const palette = page.getByRole("dialog", { name: "Komut paleti" });
    await palette.waitFor();
    const input = palette.getByRole("combobox");
    assert(await input.evaluate((el) => el === document.activeElement), "the field has focus");
    assert.equal(await input.getAttribute("placeholder"), "Sayfa ya da işlem ara");
    assert.deepEqual(await palette.locator(".palette-group-name").allInnerTexts(), ["Sayfalar", "Eylemler"]);
    assert.deepEqual(await palette.locator('[aria-labelledby="palet-grup-0"] .palette-label').allInnerTexts(),
      ["Genel", "Servisler", "Servisler → Git", "Dosyalar", "Dosyalar → Çöp kutusu", "Dosyalar → Paylaşımlar", "Dosyalar → Depolama",
        "Bağlantı", "Bağlantı → WireGuard", "Bağlantı → Yerel adlar", "Bağlantı → Genel ad", "Bağlantı → Tüneller", "Sistem", "Sistem → Güncellemeler", "Sistem → Sunucu", "Sistem → Yedek"], "each section, then its other tabs");
    assert.deepEqual(await palette.locator('[aria-labelledby="palet-grup-1"] .palette-label').allInnerTexts(), ["Tema: sistem", "Tema: açık", "Tema: koyu", "İşlemleri göster"]);
    await shot(page, "1440-light-palette.png");
    await input.fill("İŞ");
    let labels = await optionLabels(page);
    assert(labels.includes("İşlemleri göster"), "İŞ finds iş: " + labels);
    assert(!labels.includes("Sistem"), "İŞ does not find is: " + labels);
    await input.fill("is");
    assert((await optionLabels(page)).includes("Sistem"));
    await input.fill("torrent");
    assert.deepEqual(await optionLabels(page), ["Servisler"]);
    await input.fill("gitea");
    assert.deepEqual(await optionLabels(page), ["Servisler", "Servisler → Git"]);
    await input.fill("dosya çöp");
    assert.deepEqual(await optionLabels(page), ["Dosyalar", "Dosyalar → Çöp kutusu"]);
    await input.fill("hesap");
    assert.deepEqual(await optionLabels(page), [], "no account any more");
    await palette.locator(".palette-empty").filter({ hasText: "Sonuç yok." }).waitFor();
    await input.fill("");
    const selected = () => palette.locator('[aria-selected="true"] .palette-label').innerText();
    assert.equal(await selected(), "Genel");
    await page.keyboard.press("ArrowDown");
    assert.equal(await selected(), "Servisler");
    assert.equal(await input.getAttribute("aria-activedescendant"), await palette.locator('[aria-selected="true"]').getAttribute("id"));
    await page.keyboard.press("ArrowUp");
    await page.keyboard.press("ArrowUp");
    assert.equal(await selected(), "İşlemleri göster", "↑ from the first wraps to the last");
    await input.fill("wireguard");
    assert.equal(await selected(), "Bağlantı");
    await page.keyboard.press("ArrowDown");
    assert.equal(await selected(), "Bağlantı → WireGuard");
    await page.keyboard.press("Enter");
    await page.waitForURL((u) => u.hash === "#/baglanti?sekme=wireguard");
    await palette.waitFor({ state: "detached" });
    assert.equal(await h1.innerText(), "Bağlantı");
    assert.equal(await page.evaluate(() => document.activeElement.tagName), "H1", "the new page's heading has focus");
    assert.deepEqual(await page.locator('.sidebar .nav-item[aria-current="page"]').allInnerTexts(), ["Bağlantı"]);
    await page.getByRole("tab", { name: "WireGuard", selected: true }).waitFor();
    // Meta+K too; Esc closes and focus returns where it was; Tab stays in the palette.
    const search = page.getByRole("button", { name: "Ara ya da komut yaz" });
    await search.focus();
    await page.keyboard.press("Meta+K");
    await palette.waitFor();
    await page.keyboard.press("Escape");
    await palette.waitFor({ state: "detached" });
    assert(await search.evaluate((el) => el === document.activeElement), "focus back on the search field");
    await search.click();
    await palette.waitFor();
    for (let n = 0; n < 2; n++) await page.keyboard.press("Tab");
    assert(await input.evaluate((el) => el === document.activeElement), "Tab stays in the palette");
    await page.keyboard.press("Escape");
    await palette.waitFor({ state: "detached" });
    // An action: the theme from the palette.
    await page.keyboard.press("Control+K");
    await input.fill("tema koyu");
    await page.keyboard.press("Enter");
    await palette.waitFor({ state: "detached" });
    assert.equal(await page.evaluate(() => document.documentElement.dataset.theme), "dark");
    assert.equal(await page.evaluate(() => getComputedStyle(document.body).backgroundColor), "rgb(0, 0, 0)");

    // The top bar's theme button: it names the choice and steps sistem → açık → koyu, kept across a reload.
    await page.goto(new URL("/#/sistem", base).href);
    await h1.filter({ hasText: "Sistem" }).waitFor();
    const themeButton = page.locator(".desktop-tools").getByTestId("theme");
    assert.equal(await themeButton.getAttribute("aria-label"), "Tema: koyu; değiştir", "the palette's choice is kept");
    await themeButton.click();
    assert.equal(await page.evaluate(() => document.documentElement.hasAttribute("data-theme")), false, "Sistem follows the system");
    assert.equal(await page.evaluate(() => localStorage.getItem("konsol.tema")), "sistem");
    assert.equal(await page.locator(".desktop-tools [role=status]").innerText(), "Tema: sistem", "the new choice is said");
    await themeButton.click();
    assert.equal(await page.evaluate(() => document.documentElement.dataset.theme), "light");
    await themeButton.click();
    assert.equal(await page.evaluate(() => document.documentElement.dataset.theme), "dark");
    await page.reload();
    await h1.filter({ hasText: "Sistem" }).waitFor();
    assert.equal(await page.evaluate(() => document.documentElement.dataset.theme), "dark");
    await themeButton.click();
    assert.equal(await page.evaluate(() => localStorage.getItem("konsol.tema")), "sistem");
    // Only the five sections exist: any other address (VPN's and generation 2's too) lands on Genel, unredirected otherwise.
    for (const unknown of ["#/vpn", "#/indirme", "#/git", "#/uygulamalar", "#/erisim", "#/podman", "#/wireguard", "#/bilinmeyen"]) {
      await page.evaluate(() => { location.hash = "#/sistem"; });
      await h1.filter({ hasText: "Sistem" }).waitFor();
      await page.evaluate((hash) => { location.hash = hash; }, unknown);
      await page.waitForFunction(() => location.hash === "#/genel");
      await h1.filter({ hasText: "Genel" }).waitFor();
      assert.deepEqual(await page.locator('.sidebar .nav-item[aria-current="page"]').allInnerTexts(), ["Genel"], unknown);
    }
    // The skip link is the first stop and focuses the page.
    await page.reload();
    await h1.filter({ hasText: "Genel" }).waitFor();
    await page.keyboard.press("Tab");
    assert.equal(await page.evaluate(() => document.activeElement.className), "skip-link");
    await page.keyboard.press("Enter");
    assert.equal(await page.evaluate(() => document.activeElement.id), "icerik");
    await page.context().close();

    // ================= the worst values on İndirme and the phone, both themes (system setting)
    Object.assign(srv.view, {
      kanal: "registry.example/" + "ortak-depo/".repeat(6) + "qbittorrent:surum-5.1.2-r0-ls402-uzun-etiket",
      imaj: "registry.example/" + "ortak-depo/".repeat(6) + "qbittorrent@sha256:" + HEX,
      adres: "http://indir.cok-uzun-bir-yerel-alan-adi-ornegi-ev",
      torrent: { acik: true, port: 65535 },
    });
    for (const colorScheme of ["light", "dark"]) {
      page = await newPage({ colorScheme });
      await page.goto(new URL("/#/servisler", base).href);
      await page.getByTestId("indirme-state").filter({ hasText: "Çalışıyor" }).waitFor();
      push("bekleyen", { bekleyen: { id: "p4", phase: "awaiting", seconds: 58 } });
      await page.locator(".pending").waitFor();
      assert.equal(await page.evaluate(() => getComputedStyle(document.body).backgroundColor), colorScheme === "dark" ? "rgb(0, 0, 0)" : "rgb(242, 242, 247)");
      assert(await noHorizontalScroll(page));
      await shot(page, `1440-${colorScheme}-indirme-uzun.png`, true);
      push("bekleyen", { bekleyen: null });
      await page.context().close();

      page = await newPage({ colorScheme, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, reducedMotion: "reduce" });
      await page.goto(new URL("/", base).href);
      await page.waitForURL((u) => u.hash === "#/genel");
      await page.locator(".mobile-top .chip").filter({ hasText: /^1$/ }).waitFor();
      assert.equal(await page.locator(".sidebar").isVisible(), false, "no sidebar on a phone");
      assert.equal(await page.locator(".desktop-tools").isVisible(), false);
      assert.equal(await page.locator(".mobile-top .chip").getAttribute("aria-label"), "1 konu dikkat istiyor");
      assert(await page.getByRole("button", { name: "Ara", exact: true }).isVisible());
      assert(await page.locator(".mobile-top").getByTestId("theme").isVisible(), "the theme on a phone's top bar too");
      const bar = page.getByRole("navigation", { name: "Alt menü" });
      assert.deepEqual(await bar.locator(".bb-item").allInnerTexts(), ["Genel", "Servisler", "Dosyalar", "Bağlantı", "Sistem"]);
      assert.equal(await bar.getByRole("link", { name: "Genel" }).getAttribute("aria-current"), "page");
      for (const height of await bar.locator(".bb-item").evaluateAll((els) => els.map((e) => e.getBoundingClientRect().height))) assert(height >= 44, "touch target " + height);
      // On a phone Genel carries what the sidebar's cards carry on a wide screen.
      assert.equal(await page.getByTestId("genel-surum").innerText(), "3.0.0 · güncel");
      await page.getByTestId("genel-indirme").locator(".pill").filter({ hasText: "Çalışıyor" }).waitFor();
      assert(await noHorizontalScroll(page), "390 Genel with the long values");
      assert.deepEqual(await clippedBarLabels(page), [], "the five labels fit at 390 px");
      await page.getByTestId("genel-depolar").filter({ hasText: "11" }).waitFor();
      await shot(page, `390-${colorScheme}-genel.png`, true);
      // Git (DD-301): its state, "Gitea'yı aç", the facts; stopping hides Durdur and offers Başlat.
      await bar.getByRole("link", { name: "Servisler" }).tap();
      await page.waitForURL((u) => u.hash === "#/servisler");
      await page.getByRole("tab", { name: "Git" }).tap();
      await page.waitForURL((u) => u.hash === "#/servisler?sekme=git");
      await page.getByTestId("git-state").filter({ hasText: "Çalışıyor" }).waitFor();
      const gitOpen = page.getByTestId("git-open");
      assert.deepEqual([await gitOpen.innerText(), await gitOpen.getAttribute("href"), await gitOpen.getAttribute("target")], ["Gitea'yı aç", "http://git.ev", "_blank"]);
      assert.deepEqual([await page.getByTestId("git-depolar").innerText(), await page.getByTestId("git-surum").innerText()], ["11", "1.0.0"]);
      for (const height of await page.locator(".git-page").locator("a.btn, button").evaluateAll((els) => els.filter((e) => e.offsetParent).map((e) => e.getBoundingClientRect().height))) assert(height >= 44, "touch target " + height);
      assert(await noHorizontalScroll(page), "390 Git");
      await shot(page, `390-${colorScheme}-git.png`, true);
      await page.locator(".git-page").getByTestId("more").tap();
      for (const height of await page.locator('.git-page [role="menuitem"]').evaluateAll((els) => els.map((e) => e.getBoundingClientRect().height))) assert(height >= 44, "menu item " + height);
      assert(await noHorizontalScroll(page), "390 Git with its menu open");
      await shot(page, `390-${colorScheme}-git-menu.png`);
      await page.locator('.git-page [data-eylem="durdur"]').tap();
      await page.getByTestId("git-state").filter({ hasText: "Durdu" }).waitFor();
      assert.equal(await page.getByTestId("git-note").innerText(), "Gitea durduruldu.");
      await page.locator('.git-page [data-eylem="baslat"]').tap();
      await page.getByTestId("git-state").filter({ hasText: "Çalışıyor" }).waitFor();
      assert.deepEqual(h.posts("git/eylem").slice(-2).map((b) => b.eylem), ["durdur", "baslat"]);
      await page.getByRole("tab", { name: "İndirme" }).tap();
      await page.waitForURL((u) => u.hash === "#/servisler");
      // İndirme's controls are touch targets; the long channel and the error wrap.
      await page.getByTestId("indirme-state").filter({ hasText: "Çalışıyor" }).waitFor();
      const targets = await page.locator(".indirme-page").locator("a.btn, button").evaluateAll((els) =>
        els.filter((e) => e.offsetParent).map((e) => [e.dataset.testid || e.dataset.eylem || e.textContent.trim(), Math.round(e.getBoundingClientRect().height)]));
      for (const [name, height] of targets) assert(height >= 44 || name === "torrent-switch", `touch target ${name}: ${height}`);
      expectedFailures = ["/api/konsol/indirme/eylem"];
      srv.act = { status: 500, body: { error: LONG_ERROR } };
      await page.locator(".indirme-page").getByTestId("more").tap();
      await page.locator('[data-eylem="yeniden-baslat"]').tap();
      await page.getByTestId("indirme-error").waitFor();
      expectedFailures = [];
      assert(await noHorizontalScroll(page), "390 İndirme with the long values");
      assert.deepEqual(await h.styleAttributes(page), []);
      await shot(page, `390-${colorScheme}-indirme.png`, true);
      // Reduced motion: the update's spinner stands still.
      srv.view.guncelleniyor = true;
      await page.reload();
      await page.getByTestId("image-updating").waitFor();
      assert.equal(await page.locator('[data-testid="image-updating"] .spinner').evaluate((e) => getComputedStyle(e).animationName), "none");
      srv.view.guncelleniyor = false;
      await page.reload();
      await page.getByTestId("indirme-state").waitFor();
      await bar.getByRole("link", { name: "Dosyalar" }).tap();
      await page.waitForURL((u) => u.hash === "#/dosyalar");
      assert.equal(await page.locator("main h1").innerText(), "Dosyalar");
      assert.equal(await bar.getByRole("link", { name: "Dosyalar" }).getAttribute("aria-current"), "page");
      assert.deepEqual(await clippedBarLabels(page), [], "the labels fit at 390 px");
      await bar.getByRole("link", { name: "Sistem" }).tap();
      await page.waitForURL((u) => u.hash === "#/sistem");
      assert.equal(await bar.getByRole("link", { name: "Sistem" }).getAttribute("aria-current"), "page");
      assert.equal(await page.evaluate(() => document.activeElement.tagName), "H1", "a new page takes the focus");
      await page.getByRole("button", { name: "Ara", exact: true }).tap();
      const phonePalette = page.getByRole("dialog", { name: "Komut paleti" });
      await phonePalette.waitFor();
      assert(await noHorizontalScroll(page));
      await shot(page, `390-${colorScheme}-palette.png`);
      await page.keyboard.press("Escape");
      await phonePalette.waitFor({ state: "detached" });
      await page.setViewportSize({ width: 320, height: 640 });
      await page.waitForFunction(() => innerWidth === 320 && matchMedia("(max-width: 360px)").matches);
      // A tab strip wider than the phone scrolls sideways and shows the chosen tab.
      await page.evaluate(() => { location.hash = "#/dosyalar?sekme=depolama"; });
      const chosenTab = page.getByRole("tab", { name: "Depolama", selected: true });
      await chosenTab.waitFor();
      assert(await chosenTab.evaluate((t) => {
        const strip = t.parentElement.getBoundingClientRect(), tab = t.getBoundingClientRect();
        return t.parentElement.scrollWidth > t.parentElement.clientWidth && tab.left >= strip.left - 1 && tab.right <= strip.right + 1;
      }), "the chosen tab is in the strip's view at 320 px");
      await page.evaluate(() => { location.hash = "#/servisler"; });
      await page.getByTestId("indirme-state").filter({ hasText: "Çalışıyor" }).waitFor();
      await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
      assert(await noHorizontalScroll(page), "320 px");
      assert.deepEqual(await clippedBarLabels(page), [], "labels fit at 320 px");
      await shot(page, `320-${colorScheme}-indirme.png`, true);
      await page.context().close();
    }
    srv.view = indirme();

    // ================= a new build while the page is open (DD-280): the page's own files, asked with HEAD
    let etag = '"yapi-1"';
    const heads = [];
    const ownFiles = (p) => p.route(/\/app\.(js|css)$/, (route) => {
      if (route.request().method() !== "HEAD") return route.continue();
      heads.push(route.request().url());
      return route.fulfill({ status: 200, headers: { ETag: etag + (route.request().url().endsWith(".css") ? "-css" : "-js") } });
    });
    page = await newPage();
    await ownFiles(page);
    await page.goto(new URL("/#/servisler", base).href);
    await waitFor(() => stream.clients.size === 1 && heads.length === 2, "the page noted its script and style sheet");
    const buildNotice = page.getByTestId("build-notice");
    // The installer writes the new build number first; while the files are the old ones nothing happens.
    push("kaynaklar", { ...data.kaynaklar, version: "2026.12.11-v3-301" });
    await waitFor(() => heads.length >= 4, "looked again at once");
    await page.waitForTimeout(500);
    assert.equal(await buildNotice.count(), 0, "the same files: no notice, no reload");
    // The files change: the notice, and the page reloads itself.
    etag = '"yapi-2"';
    await buildNotice.filter({ hasText: "Konsol güncellendi (yapı v3-301). Sayfa yenileniyor…" }).waitFor({ timeout: 8000 });
    await page.waitForEvent("load", { timeout: 6000 });
    await page.locator("main h1").filter({ hasText: "Servisler" }).waitFor();
    assert.equal(await buildNotice.count(), 0, "the reloaded page runs the new files");
    await page.context().close();
    // With something entered (a new local domain typed in Bağlantı → Yerel adlar) the page waits for the operator.
    heads.length = 0;
    page = await newPage();
    await ownFiles(page);
    const heldNotice = page.getByTestId("build-notice");
    await page.goto(new URL("/#/baglanti?sekme=adlar", base).href);
    const domainField = page.getByLabel("Yeni yerel alan adı");
    await domainField.fill("evim");
    await waitFor(() => stream.clients.size === 1 && heads.length === 2, "noted");
    push("kaynaklar", { ...data.kaynaklar, version: "2026.12.11-v3-302" });
    etag = '"yapi-3"';
    await heldNotice.filter({ hasText: "Yeni arayüz sayfa yenilenince açılır; yenileyince girdikleriniz silinir." }).waitFor({ timeout: 8000 });
    await page.waitForTimeout(2500);
    assert.equal(new URL(page.url()).hash, "#/baglanti?sekme=adlar");
    assert.equal(await domainField.inputValue(), "evim", "nothing dropped while it waits");
    assert(await heldNotice.evaluate((e) => e.getBoundingClientRect().bottom <= document.querySelector(".tabs").getBoundingClientRect().top), "above the page's tabs");
    await shot(page, "1440-light-yeni-yapi.png");
    page.once("dialog", (d) => void d.accept());
    const reloadedByHand = page.waitForEvent("load", { timeout: 6000 });
    await heldNotice.getByRole("button", { name: "Şimdi yenile" }).click();
    await reloadedByHand;
    await page.locator("main h1").filter({ hasText: "Bağlantı" }).waitFor();
    assert.equal(await heldNotice.count(), 0);
    await page.context().close();

    // ================= no stream (404): polling, kaynaklar 10 s, saglik and guncelleme 60 s, etkinlik and bekleyen 5 s
    stream.mode = 404;
    expectedFailures = ["/api/konsol/olaylar"];
    for (const k of Object.keys(calls)) delete calls[k];
    const connectionsBefore = stream.connections;
    page = await newPage({}, { clock: true });
    await page.goto(new URL("/#/sistem", base).href);
    await page.locator('.app[data-baglanti="yoklama"]').waitFor();
    await badge(page, "sistem").waitFor();
    assert.equal(await page.locator(".desktop-tools .chip").innerText(), "1 konu");
    await waitFor(() => count("etkinlik") >= 1 && count("bekleyen") >= 1, "first reads");
    await page.waitForTimeout(100);
    const c0 = { k: count("kaynaklar"), s: count("saglik"), e: count("etkinlik"), b: count("bekleyen"), g: count("guncelleme") };
    await page.clock.runFor(5000);
    await waitFor(() => count("etkinlik") === c0.e + 1 && count("bekleyen") === c0.b + 1, "5 s reads");
    assert.equal(count("kaynaklar"), c0.k, "resources wait 10 s");
    await page.clock.runFor(5000);
    await waitFor(() => count("kaynaklar") === c0.k + 1 && count("etkinlik") === c0.e + 2, "10 s reads");
    assert.equal(count("saglik"), c0.s, "health waits 60 s");
    data.bekleyen = { bekleyen: { id: "p5", phase: "awaiting", seconds: 30 } };
    await page.clock.runFor(5000);
    await page.getByTestId("countdown").filter({ hasText: "0:30" }).waitFor();
    await page.clock.runFor(3000);
    await page.getByTestId("countdown").filter({ hasText: "0:27" }).waitFor();
    data.bekleyen = { bekleyen: null };
    await page.clock.runFor(45000);
    await waitFor(() => count("saglik") === c0.s + 1 && count("guncelleme") === c0.g + 1, "60 s reads");
    await page.locator(".pending").waitFor({ state: "detached" });
    assert.equal(stream.connections, connectionsBefore + 1, "a 404 stream is not asked again");
    await page.getByRole("button", { name: "İşlemler", exact: true }).click();
    assert.equal(await page.getByTestId("connection").innerText(), "Canlı bağlantı yok; durum birkaç saniyede bir okunuyor.");
    await page.context().close();

    // 503 (too many streams) polls as well.
    stream.mode = 503;
    page = await newPage();
    await page.goto(new URL("/#/servisler", base).href);
    await page.locator('.app[data-baglanti="yoklama"]').waitFor();
    await page.context().close();

    // A stream that keeps failing (502): retried after 3 s, then 6 s; after the third failure the page polls
    // while it keeps retrying (12 s), and a stream that answers again ends the polling.
    stream.mode = 502;
    const failingFrom = stream.connections;
    page = await newPage({}, { clock: true });
    await page.goto(new URL("/#/sistem", base).href);
    await page.locator('.app[data-baglanti="yeniden"]').waitFor();
    const settle = () => page.waitForTimeout(150);
    await settle();
    await page.clock.runFor(2900);
    assert.equal(stream.connections, failingFrom + 1, "no retry before 3 s");
    await page.clock.runFor(200);
    await waitFor(() => stream.connections === failingFrom + 2, "second try after 3 s");
    await settle();
    await page.clock.runFor(5900);
    assert.equal(stream.connections, failingFrom + 2, "the wait doubles");
    await page.clock.runFor(200);
    await waitFor(() => stream.connections === failingFrom + 3, "third try after 6 s");
    await page.locator('.app[data-baglanti="yoklama"]').waitFor();
    const polledBefore = count("etkinlik");
    await page.clock.runFor(5000);
    await waitFor(() => count("etkinlik") > polledBefore, "polling while the stream is down");
    stream.mode = "live";
    await page.clock.runFor(7000);
    await waitFor(() => stream.clients.size === 1, "the stream is back");
    await page.locator('.app[data-baglanti="canli"]').waitFor();
    const afterBack = count("etkinlik");
    await page.clock.runFor(10000);
    await page.waitForTimeout(100);
    assert.equal(count("etkinlik"), afterBack, "no polling once the stream is back");
    await page.context().close();

    // Nothing answers: every value stays unknown ("—"), never 0, İndirme shows the server's reason, nothing breaks.
    const silent = [...Object.keys(data).map((key) => "/api/konsol/" + key), "/api/konsol/indirme"];
    for (const p of silent) status[p] = 503;
    stream.mode = 503;
    expectedFailures = ["/api/konsol/"];
    for (const k of Object.keys(calls)) delete calls[k];
    page = await newPage();
    await page.goto(new URL("/#/servisler", base).href);
    await page.locator('.app[data-baglanti="yoklama"]').waitFor();
    await waitFor(() => ["kaynaklar", "saglik", "etkinlik", "bekleyen", "guncelleme", "indirme"].every((key) => count(key) >= 1), "every read tried");
    await page.waitForTimeout(200);
    assert.equal(await page.locator(".brand-host").innerText(), "—");
    assert.equal(await page.locator(".desktop-tools .chip").innerText(), "Durum —");
    assert.match(await page.locator(".desktop-tools .chip").getAttribute("class"), /chip-unknown/);
    assert.equal(await page.locator(".sidebar .badge").count(), 0, "no counts while unknown");
    assert.equal(await page.getByTestId("tailscale").innerText(), "Tailscale —");
    assert.equal(await page.getByTestId("version").innerText(), "Obhut —");
    await page.getByTestId("indirme-load-error").filter({ hasText: "fixture" }).waitFor();
    assert.equal(await page.getByTestId("indirme-service").count(), 0);
    await page.getByRole("button", { name: "İşlemler", exact: true }).click();
    await page.getByRole("dialog", { name: "İşlemler" }).locator(".empty").filter({ hasText: "Çalışan işlemler henüz okunamadı." }).waitFor();
    await shot(page, "1440-light-unknown.png");
    await page.context().close();
    for (const p of silent) delete status[p];
    stream.mode = "live";
    expectedFailures = [];

    assert.deepEqual(errors, []);
    console.log("PASS: Konsol shell, Genel and İndirme (build matches its sources, licence banner) under the production CSP — / opens Genel; " +
      "the five sections, Genel (the check that is not ok with the tab that settles it, the service, the shares, the connections, " +
      "the version, no action, at 1440 and 390), Sistem's count and the chip leading to Sistem → Sağlık, the sidebar's cards; İndirme: the state in words " +
      "(active, inactive, failed, activating read every 2 s, unknown), qBittorrent'i aç (new tab, noopener), the actions' busy state with " +
      "one action at a time, the focus kept or moved to the button left, a long refusal under the service's buttons, the torrent port " +
      "(asks first naming the internet and the port, Esc and Vazgeç send nothing, closing at once, a refusal in its own card), the image " +
      "(short digest with the full one on hover, the check only on a click: güncel, yeni, denetlenemedi, a refused read; Güncelle asked " +
      "first, a refusal in the dialog, followed every 2 s to tamam, hata or a cut-off run, an earlier failure), the log on demand " +
      "(monospace, bounded, at its end, Yenile, a refusal), a 503 with Yeniden dene; the worst values at 1440, 390 and 320 in both " +
      "themes with 44 px touch targets and reduced motion; the event stream (X-Konsol fetch, multi-line data, unknown events, kapat → " +
      "immediate reconnect), İşlemler (focus trap, Esc, focus return, a finished update job), the pending banner naming each change " +
      "with its countdown and phases, the palette (Ctrl+K/Meta+K, two groups, İŞ/is, ↑↓, Enter to a tab, the theme), the theme button " +
      "kept across a reload, any other address → Genel, the skip link, the phone's five-section bottom bar, the manifest opening " +
      "Genel and no service worker, a new build while a page is open (reload, or wait with a draft), polling without a stream " +
      "(404/503/502), unknown values as —, no font fetched. Screenshots: " + shots);
  } finally {
    await h.stop();
  }
})().catch((err) => {
  console.error(err);
  console.error("Screenshots: " + shots);
  process.exit(1);
});
