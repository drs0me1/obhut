/* Konsol's Dosyalar → Paylaşımlar (DD-258, DD-267; folder shares over WebDAV on the tailnet, DD-158, DD-192, share
   registry schema 5), in the committed build under Data/console/yeni with the production CSP and fixture replies for
   every endpoint the page reads or posts to (yeni-harness.cjs): the boundary notice, n/max, one card per share (state:
   Açık, Kapalı, Klasör bulunamadı, Süresi doldu, Kullanılamıyor; the account with copy; the switch, permission and
   duration with renewal from today; the reason; the address with copy and the Infuse fields), the read/write
   acknowledgement with the exact request bodies, refusals in the server's words, one change at a time, the create
   sheet (folder chooser over the user area, user name rules, password rules, show/hide, generator, copy, the share's
   switch, permission and duration with their defaults) and the edit sheet, removal with the typed word, the deep links
   (?yeni=, ?paylasim=), the palette, 1440/390/320 in light and dark. Fails on any console error, CSP violation, page
   error or layout-audit finding (DD-270). Never contacts a server.
   PLAYWRIGHT_MODULE="$(npm root -g)/playwright" node Data/tests/yeni-paylasim-ui.cjs */
const assert = require("node:assert/strict");

// ---- fixtures: documentation values only (RFC 5737/6598 addresses, example names); shapes as in api/sema.ts
const NOW = 1791845000;
const DAY = 86400;
const A = "a".repeat(24), B = "b".repeat(24), C = "c".repeat(24), D = "d".repeat(24), E = "e".repeat(24), F = "f".repeat(24);
const TS = "http://100.64.0.2:61010";
const clone = (v) => JSON.parse(JSON.stringify(v));
// As panel/master_shares.py `public` builds a row: active when there is no reason.
const share = (id, path, username, o = {}) => ({ id, path, name: path.split("/").pop(), username, created: NOW - 10 * DAY, changed: NOW - DAY, type: "dir",
  available: true, enabled: true, permission: "ro", expires: NOW + 7 * DAY, expired: false, active: true, reason: "", url: `${TS}/s/${id}/`, ...o });
const SHARES = [
  share(A, "Filmler", "aile-medya"),
  share(B, "Belgeler/Ortak", "ofis", { permission: "rw", expires: NOW - DAY, expired: true, active: false, reason: "Süresi doldu; yeniden süre seçin." }),
  share(C, "Eski", "eski-arsiv", { available: false, active: false, reason: "Klasör bulunamadı veya değiştirildi." }),
  share(E, "Yedek", "yedek", { enabled: false, expires: null, active: false, reason: "Paylaşım kapalı." }),
  // Not active without a reason: the page's fallback.
  share(F, "indirilenler/Diziler", "dizi", { active: false }),
];
const LIMITS = { tail_connections: 64, tail_auth_parallel: 2, auth_failures: 5, auth_window_seconds: 60, auth_block_seconds: 300, auth_entries: 4096,
  share_failures: 100, share_window_seconds: 3600, share_block_seconds: 3600 };
const view = (o = {}) => ({ host: TS, items: clone(SHARES), max: 32, limits: LIMITS, ...o });

/** A copy of `v` with one share changed. */
function withShare(v, id, patch) {
  const next = clone(v);
  Object.assign(next.items.find((s) => s.id === id), patch);
  return next;
}

const data = {
  kaynaklar: { host: "sunucu", version: "2026.12.11-v3-300", surum: "3.0.0", domain: "ev", os: "Debian GNU/Linux 13 (trixie)", kernel: "6.12.0", uptime: 432000,
    cores: 4, read_at: NOW, sampled_at: NOW, cpu: 2.0, mem: { total: 8375186227, used: 696254464 },
    net: { wan: "203.0.113.10", wan6: "", iface: "eth0", tailscale: "100.64.0.2", tailscale6: "" }, root: "/srv", disk: { total: 269186688614, free: 255550000000 } },
  saglik: { status: "ok", read_at: NOW - 60, checks: [{ id: "tailscale", name: "Tailscale", status: "ok", detail: "çalışıyor" }] },
  guncelleme: { kurulu: "2026.12.11-v3-300", kurulu_surum: "3.0.0", son: "2026.12.11-v3-300", son_surum: "3.0.0", commit: "0".repeat(40), yeni: false,
    denetlendi: NOW, hata: "", is: { durum: "tamam", hedef: "", mesaj: "", bitis: 0, asama: "" } },
  bekleyen: { bekleyen: null },
  etkinlik: { items: [] },
};

let expectedFailures = [];
const h = require("./yeni-harness.cjs").create({ name: "konsol-yeni-paylasim-ui", url: process.env.KONSOL_URL || "http://127.0.0.1:8776", data,
  expected: () => expectedFailures });
const { base, waitFor, newPage, posts, noHorizontalScroll, styleAttributes, shot } = h;

// ---- dynamic replies
let shares = view();
const saveReplies = [];    // replies for the next paylasim/kaydet POSTs (else the current view)
const removeReplies = [];  // replies for the next paylasim/kaldir POSTs
h.handlers["/api/konsol/paylasim"] = ({ method }) => (method === "GET" ? { body: shares } : undefined);
h.handlers["/api/konsol/paylasim/kaydet"] = ({ method }) => (method === "POST" ? saveReplies.shift() ?? { body: shares } : undefined);
h.handlers["/api/konsol/paylasim/kaldir"] = ({ method }) => (method === "POST" ? removeReplies.shift() ?? { body: shares } : undefined);
/** The next save answers with `v`, which is also what the page reads from then on. */
const nextSave = (v) => {
  shares = v;
  saveReplies.push({ body: v });
};
// The files backend's folders (GET /api/list?path=&dirs=1), relative to the user area.
const FOLDERS = { "": ["Filmler", ".gizli", "Belgeler", "Müzik", "indirilenler"], Belgeler: ["Ortak", "Faturalar"], "Belgeler/Faturalar": [], "Belgeler/Ortak": [], Müzik: [], Filmler: [] };
h.handlers["/api/list"] = ({ query }) => {
  const at = query.get("path") ?? "";
  if (query.get("dirs") !== "1") return { status: 400, body: { error: "dirs=1 expected" } };
  if (!(at in FOLDERS)) return { status: 404, body: { error: "Klasör bulunamadı." } };
  return { body: { path: at, skipped: 0, entries: FOLDERS[at].map((name) => ({ name, type: "dir", size: null, mtime: NOW - DAY })) } };
};

// ---- helpers
const UI = "/";
const url = (hash) => new URL(UI + hash, base).href;
const SHARES_URL = "#/dosyalar?sekme=paylasimlar";
const hashOf = (page) => page.evaluate(() => location.hash);
const lastPost = (key) => posts(key).at(-1);
const dateTime = (s) => new Intl.DateTimeFormat("tr-TR", { day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" }).format(new Date(s * 1000));
/** Whether closing or reloading the tab now would ask first (the leave guard, DD-266). */
const guarded = (page) => page.evaluate(() => {
  const event = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(event);
  return event.defaultPrevented;
});
async function noStyles(page, where) {
  assert.deepEqual(await styleAttributes(page), [], "no style attributes: " + where);
}
const card = (page, id) => page.locator(`[data-paylasim="${id}"]`);
const toggleOf = (page, id) => card(page, id).getByTestId("share-switch");
const sheetOf = (page) => page.locator(".modal").filter({ has: page.getByTestId("share-form") });
const noteIs = (page, text) => page.getByTestId("share-note").filter({ hasText: text }).waitFor();
/** Waits until the focused element is the one `test` names: a data-testid, "H1", or a button's text. */
const focusOn = (page, what) => page.waitForFunction((w) => {
  const e = document.activeElement;
  return Boolean(e) && (e.getAttribute("data-testid") === w || e.tagName === w || e.textContent.trim() === w);
}, what, { timeout: 3000 });

async function openShares(page, extra = "") {
  await page.goto(url(SHARES_URL + extra));
  await page.getByTestId("share-head").waitFor();
}

(async () => {
  h.checkBuild();
  await h.start();
  try {
    // ================= the page: boundary, head, the cards in every state
    let page = await newPage({ permissions: ["clipboard-read", "clipboard-write"] });
    await openShares(page);
    assert.equal(await page.locator("main h1").innerText(), "Dosyalar");
    assert.equal(await page.getByRole("tab", { name: "Paylaşımlar" }).getAttribute("aria-selected"), "true");
    await card(page, F).waitFor();
    assert.deepEqual(await page.locator(".share-card .card-title").allInnerTexts(), ["Filmler", "Ortak", "Eski", "Yedek", "Diziler"]);
    assert.deepEqual(await page.getByTestId("share-path").allInnerTexts(),
      ["/srv/Filmler", "/srv/Belgeler/Ortak", "/srv/Eski", "/srv/Yedek", "/srv/indirilenler/Diziler"], "the folder's place under the user area");
    assert.deepEqual(await page.getByTestId("share-state").allInnerTexts(), ["Açık", "Süresi doldu", "Klasör bulunamadı", "Kapalı", "Kullanılamıyor"]);
    assert.deepEqual(await page.getByTestId("share-state").evaluateAll((els) => els.map((e) => e.className.match(/pill-(\w+)/)[1])),
      ["ok", "warning", "danger", "neutral", "warning"]);
    assert.equal(await page.getByTestId("share-count").innerText(), "5/32 klasör");
    assert.equal(await page.getByTestId("shares").getByText(/Erişim →|İnternet|HTTPS|Şifresiz/).count(), 0, "Tailscale only: no internet transport, no way to Erişim");
    // The boundary notice: the short form always, the detail in the address.
    const boundary = page.getByTestId("share-boundary");
    assert.match(await boundary.innerText(), /Paylaşmadan önce erişim sınırını kontrol edin/);
    assert.equal(await page.getByTestId("share-boundary-more").count(), 0);
    await page.getByTestId("share-boundary-toggle").click();
    await page.waitForURL((u) => u.hash === SHARES_URL + "&sinir=1");
    assert.match(await page.getByTestId("share-boundary-more").innerText(), /alıcının cihazına yalnız WebDAV portunu açın/);
    assert.equal(await page.getByTestId("share-boundary-toggle").getAttribute("aria-expanded"), "true");
    await page.reload();
    await page.getByTestId("share-boundary-more").waitFor();
    await page.getByTestId("share-boundary-toggle").click();
    await page.waitForURL((u) => u.hash === SHARES_URL);
    // Filmler: open, read-only, seven days.
    let c = card(page, A);
    assert.equal(await toggleOf(page, A).getAttribute("aria-checked"), "true");
    assert.equal(await page.getByRole("switch", { name: "Filmler paylaşımı" }).count(), 1, "the switch's name");
    assert.equal(await c.getByTestId("share-expiry").innerText(), "Bitiş · " + dateTime(NOW + 7 * DAY));
    assert.equal(await c.locator('[data-alan="izin"]').inputValue(), "ro");
    assert.equal(await c.locator('[data-alan="sure"]').inputValue(), "keep");
    assert.deepEqual(await c.locator('[data-alan="sure"] option').allTextContents(),
      ["Bitiş · " + dateTime(NOW + 7 * DAY), "1 gün (bugünden)", "7 gün (bugünden)", "30 gün (bugünden)", "Süresiz"]);
    assert.equal(await c.getByTestId("share-url").innerText(), `${TS}/s/${A}/`);
    assert.deepEqual(await c.getByTestId("share-infuse").locator("dd").allInnerTexts(), ["WebDAV (HTTP)", "100.64.0.2", "61010", `/s/${A}/`]);
    assert.equal(await c.getByTestId("share-reason").count(), 0);
    assert.doesNotMatch(await c.innerText(), /kullanılabilir olunca/);
    // Ortak: on but its time is up; read/write.
    c = card(page, B);
    assert.equal(await c.getByTestId("share-reason").innerText(), "Süresi doldu; yeniden süre seçin.");
    assert.match(await c.getByTestId("share-reason").getAttribute("class"), /warn-text/);
    assert.equal(await c.locator('[data-alan="sure"] option:checked').textContent(), "Süresi doldu · " + dateTime(NOW - DAY));
    assert.equal(await c.locator('[data-alan="izin"]').inputValue(), "rw");
    assert.match(await c.innerText(), /Paylaşım kullanılabilir olunca bu adresten erişilir\./);
    // Eski: the folder is gone; the switch still turns it off.
    c = card(page, C);
    assert.equal(await c.getByTestId("share-reason").innerText(), "Klasör bulunamadı veya değiştirildi.");
    assert.equal(await toggleOf(page, C).isDisabled(), false);
    // Yedek: turned off, no end.
    c = card(page, E);
    assert.equal(await toggleOf(page, E).getAttribute("aria-checked"), "false");
    assert.equal(await c.getByTestId("share-reason").innerText(), "Paylaşım kapalı.");
    assert.doesNotMatch(await c.getByTestId("share-reason").getAttribute("class"), /warn-text/, "turned off by the operator is no warning");
    assert.equal(await c.getByTestId("share-expiry").innerText(), "Süresiz");
    assert.equal(await c.locator('[data-alan="sure"]').inputValue(), "0");
    assert.deepEqual(await c.locator('[data-alan="sure"] option').allTextContents(), ["1 gün (bugünden)", "7 gün (bugünden)", "30 gün (bugünden)", "Süresiz"]);
    // The account and the address copy.
    assert.equal(await card(page, A).getByTestId("share-user").innerText(), "aile-medya");
    await card(page, A).getByRole("button", { name: "Filmler kullanıcı adı kopyala" }).click();
    assert.equal(await page.evaluate(() => navigator.clipboard.readText()), "aile-medya");
    await card(page, A).getByRole("button", { name: "Filmler adresi kopyala" }).click();
    assert.equal(await page.evaluate(() => navigator.clipboard.readText()), `${TS}/s/${A}/`);
    await page.getByRole("status").filter({ hasText: "Filmler adresi kopyalandı." }).waitFor();
    await noStyles(page, "list");
    assert(await noHorizontalScroll(page));
    await shot(page, "1440-light-paylasimlar.png", true);

    // ================= instant changes: the exact bodies, the question, refusals
    // Turning a share off.
    nextSave(withShare(shares, A, { enabled: false, active: false, reason: "Paylaşım kapalı." }));
    await toggleOf(page, A).click();
    await noteIs(page, "Filmler paylaşımı kapatıldı; hesap ve dosyalar korundu.");
    assert.deepEqual(lastPost("paylasim/kaydet"), { id: A, enabled: false });
    assert.equal(await toggleOf(page, A).getAttribute("aria-checked"), "false");
    assert.equal(await card(page, A).getByTestId("share-state").innerText(), "Kapalı");
    // Turning it on again.
    nextSave(withShare(shares, A, { enabled: true, active: true, reason: "" }));
    await toggleOf(page, A).click();
    await noteIs(page, "Filmler paylaşımı açıldı.");
    assert.deepEqual(lastPost("paylasim/kaydet"), { id: A, enabled: true });
    // Turning on a share whose time is up keeps it closed and says why.
    nextSave(withShare(shares, B, { enabled: false }));
    await toggleOf(page, B).click();
    await noteIs(page, "Ortak paylaşımı kapatıldı; hesap ve dosyalar korundu.");
    nextSave(withShare(shares, B, { enabled: true }));
    await toggleOf(page, B).click();
    await noteIs(page, "Ortak: seçim kaydedildi. Paylaşımın süresi dolmuş; açmak için yeni bir süre seçin.");
    assert.deepEqual(lastPost("paylasim/kaydet"), { id: B, enabled: true });
    // Read/write asks first; the select keeps the saved value meanwhile.
    let saves = posts("paylasim/kaydet").length;
    await card(page, A).locator('[data-alan="izin"]').selectOption("rw");
    let ask = page.getByRole("dialog", { name: "Yazma izni açılsın mı?" });
    await ask.waitFor();
    assert.equal(await ask.locator(".modal-desc").innerText(), "Filmler");
    assert.match(await ask.getByTestId("ask-write").innerText(), /WebDAV ile silinenler Çöp'e gitmez\./);
    assert.equal(await card(page, A).locator('[data-alan="izin"]').inputValue(), "ro");
    await focusOn(page, "Vazgeç");  // the safe answer has the focus
    await page.keyboard.press("Escape");
    await ask.waitFor({ state: "detached" });
    assert.equal(posts("paylasim/kaydet").length, saves, "declined: nothing sent");
    await card(page, A).locator('[data-alan="izin"]').selectOption("rw");
    await ask.waitFor();
    await ask.getByRole("button", { name: "Vazgeç" }).click();
    await ask.waitFor({ state: "detached" });
    assert.equal(posts("paylasim/kaydet").length, saves);
    await card(page, A).locator('[data-alan="izin"]').selectOption("rw");
    await ask.waitFor();
    nextSave(withShare(shares, A, { permission: "rw" }));
    await ask.getByRole("button", { name: "Yazma izni ver" }).click();
    await ask.waitFor({ state: "detached" });
    await noteIs(page, "Filmler erişimi okuma ve yazma.");
    assert.deepEqual(lastPost("paylasim/kaydet"), { id: A, permission: "rw", ack_write: true });
    assert.equal(await card(page, A).locator('[data-alan="izin"]').inputValue(), "rw");
    // Back to read-only: no question.
    nextSave(withShare(shares, B, { permission: "ro" }));
    await card(page, B).locator('[data-alan="izin"]').selectOption("ro");
    await noteIs(page, "Ortak erişimi salt okunur.");
    assert.deepEqual(lastPost("paylasim/kaydet"), { id: B, permission: "ro" });
    // A duration renews from today; choosing the current "Süresiz" again sends nothing.
    nextSave(withShare(shares, B, { expires: NOW + 7 * DAY, expired: false, active: true, reason: "" }));
    await card(page, B).locator('[data-alan="sure"]').selectOption("7");
    await noteIs(page, "Ortak süresi kaydedildi: 7 gün, bugünden.");
    assert.deepEqual(lastPost("paylasim/kaydet"), { id: B, days: 7 });
    assert.equal(await card(page, B).getByTestId("share-state").innerText(), "Açık");
    assert.equal(await card(page, B).locator('[data-alan="sure"]').inputValue(), "keep");
    saves = posts("paylasim/kaydet").length;
    await card(page, E).locator('[data-alan="sure"]').selectOption("0");
    await card(page, E).locator('[data-alan="sure"]').selectOption("0");
    assert.equal(posts("paylasim/kaydet").length, saves, "the same unlimited duration is no change");
    nextSave(withShare(shares, A, { expires: null }));
    await card(page, A).locator('[data-alan="sure"]').selectOption("0");
    await noteIs(page, "Filmler süresi kaydedildi: süresiz.");
    assert.deepEqual(lastPost("paylasim/kaydet"), { id: A, days: 0 });
    nextSave(withShare(shares, A, { expires: NOW + 30 * DAY }));
    await card(page, A).locator('[data-alan="sure"]').selectOption("30");
    await noteIs(page, "Filmler süresi kaydedildi: 30 gün, bugünden.");
    assert.deepEqual(lastPost("paylasim/kaydet"), { id: A, days: 30 });
    nextSave(withShare(shares, A, { expires: NOW + DAY }));
    await card(page, A).locator('[data-alan="sure"]').selectOption("1");
    await noteIs(page, "Filmler süresi kaydedildi: 1 gün, bugünden.");
    assert.deepEqual(lastPost("paylasim/kaydet"), { id: A, days: 1 });
    // A refusal: the server's words on the card, the switch back at the saved state, the view read again.
    expectedFailures = ["/api/konsol/paylasim/kaydet"];
    saveReplies.push({ status: 409, body: { error: "Başka bir kurulum/ayar işlemi sürüyor; yeniden deneyin." } });
    const reads = h.calls["/api/konsol/paylasim"];
    await toggleOf(page, A).click();
    await card(page, A).getByTestId("share-error").filter({ hasText: "Başka bir kurulum/ayar işlemi sürüyor; yeniden deneyin." }).waitFor();
    assert.deepEqual(lastPost("paylasim/kaydet"), { id: A, enabled: false });
    assert.equal(await toggleOf(page, A).getAttribute("aria-checked"), "true");
    await waitFor(() => h.calls["/api/konsol/paylasim"] > reads, "the view read again after a refusal");
    assert.equal(await card(page, B).getByTestId("share-error").count(), 0, "only the card it concerned");
    // A refused read/write: the server's words in the question and on the card; the question stays.
    saveReplies.push({ status: 400, body: { error: "Yazma izninin silmeyi de kapsadığını onaylayın." } });
    await card(page, B).locator('[data-alan="izin"]').selectOption("rw");
    await ask.waitFor();
    await ask.getByRole("button", { name: "Yazma izni ver" }).click();
    await ask.getByTestId("ask-error").filter({ hasText: "Yazma izninin silmeyi de kapsadığını onaylayın." }).waitFor();
    assert.deepEqual(lastPost("paylasim/kaydet"), { id: B, permission: "rw", ack_write: true });
    await ask.getByRole("button", { name: "Vazgeç" }).click();
    await ask.waitFor({ state: "detached" });
    assert.equal(await card(page, B).locator('[data-alan="izin"]').inputValue(), "ro");
    expectedFailures = [];
    // One change at a time: every control waits while a change is under way.
    let release;
    const gate = new Promise((r) => (release = r));
    await page.route("**/api/konsol/paylasim/kaydet", async (route) => {
      await gate;
      return h.answer(route);
    });
    nextSave(withShare(shares, C, { enabled: false }));
    await toggleOf(page, C).click();
    await page.locator('[data-testid="share-list"][aria-busy="true"]').waitFor();
    assert.equal(await page.locator('.share-list :is([role="switch"], select, button[data-eylem="duzenle"], button[data-eylem="kaldir"]):not([disabled])').count(), 0,
      "every control is off meanwhile");
    assert(await page.getByTestId("share-add").isDisabled());
    await page.getByRole("status").filter({ hasText: "Kaydediliyor…" }).waitFor();
    release();
    await noteIs(page, "Eski paylaşımı kapatıldı; hesap ve dosyalar korundu.");
    await page.unroute("**/api/konsol/paylasim/kaydet");
    assert.equal(await page.locator('[data-testid="share-list"][aria-busy="false"]').count(), 1);
    // Off and its folder gone: it cannot be turned on from here.
    assert(await toggleOf(page, C).isDisabled());
    await noStyles(page, "after changes");

    // ================= removal: the typed word, a refusal, the card gone
    await card(page, C).getByRole("button", { name: "Eski paylaşımını kaldır" }).click();
    ask = page.getByRole("dialog", { name: "“Eski” paylaşımı kaldırılsın mı?" });
    await ask.waitFor();
    assert.equal(await ask.locator(".modal-desc").innerText(), "/srv/Eski");
    assert.deepEqual(await ask.getByTestId("ask-remove").locator("li").allInnerTexts(), [
      "Bu klasörün paylaşımı ve hesabı iptal edilir.",
      "Klasör ve içindeki dosyalar silinmez.",
      "WebDAV hizmeti yenilenir; diğer paylaşımların sürmekte olan aktarımları da kesilir, yeniden bağlanabilirler."]);
    const go = ask.getByTestId("ask-go");
    assert(await go.isDisabled(), "not before the word");
    const word = ask.getByRole("textbox");
    await page.waitForFunction(() => document.activeElement?.closest(".confirm-word") !== null);  // the word's field has the focus
    await word.fill("onay");
    assert(await go.isDisabled());
    await word.fill(" ONAYLA ");
    assert.equal(await go.isDisabled(), false, "Turkish case rules, spaces trimmed");
    await shot(page, "1440-light-kaldir.png");
    expectedFailures = ["/api/konsol/paylasim/kaldir"];
    removeReplies.push({ status: 409, body: { error: "Önce bekleyen ayar değişikliğini onaylayın veya geri alın." } });
    await go.click();
    await ask.getByTestId("ask-error").filter({ hasText: "Önce bekleyen ayar değişikliğini onaylayın veya geri alın." }).waitFor();
    assert.deepEqual(lastPost("paylasim/kaldir"), { id: C });
    expectedFailures = [];
    shares = clone(shares);
    shares.items = shares.items.filter((s) => s.id !== C);
    removeReplies.push({ body: shares });
    await go.click();
    await ask.waitFor({ state: "detached" });
    await noteIs(page, "Eski paylaşımı kaldırıldı; klasör ve dosyalar korundu.");
    assert.equal(await card(page, C).count(), 0);
    assert.equal(await page.getByTestId("share-count").innerText(), "4/32 klasör");
    await focusOn(page, "H1");  // the button is gone: the heading has the focus
    await page.context().close();

    // ================= a new share: rules, the folder chooser, the password, its switch, permission and duration
    shares = view();
    page = await newPage({ permissions: ["clipboard-read", "clipboard-write"] });
    await openShares(page);
    await card(page, A).waitFor();
    await page.getByTestId("share-add").click();
    await page.waitForURL((u) => new URLSearchParams(u.hash.split("?")[1]).has("yeni"));
    let sheet = sheetOf(page);
    await sheet.waitFor();
    assert.equal(await sheet.locator("h2").innerText(), "Klasör paylaş");
    assert.equal(await sheet.locator(".modal-desc").innerText(), "Klasör ve hesap · Tailscale üzerinden WebDAV");
    const draft = sheet.getByTestId("share-draft");
    assert.equal(await draft.getByTestId("draft-switch").getAttribute("aria-checked"), "true", "a new share starts on");
    assert.equal(await draft.locator('[data-alan="izin"]').inputValue(), "ro");
    assert.equal(await draft.locator('[data-alan="sure"]').inputValue(), "7");
    assert.deepEqual(await draft.locator('[data-alan="sure"] option').allTextContents(), ["1 gün", "7 gün", "30 gün", "Süresiz"]);
    assert.match(await sheet.innerText(), /Sınırlar: 60 saniyede 5 hatalı giriş → 5 dakika engel; en çok 64 eşzamanlı bağlantı\./);
    assert.equal(await guarded(page), false, "an empty form is no draft");
    // Nothing typed: the rules, no request, the first field focused.
    saves = posts("paylasim/kaydet").length;
    await sheet.getByTestId("share-form-go").click();
    assert.deepEqual(await sheet.locator(".field-error").allInnerTexts(), ["Paylaşılacak klasörü seçin.", "Kullanıcı adını yazın.", "Parola yazın ya da üretin (en az 8 karakter)."]);
    await focusOn(page, "share-folder-value");  // the first field with a problem
    assert.equal(posts("paylasim/kaydet").length, saves);
    // The folder chooser over the user area.
    const listReads = () => h.requests.filter((r) => r.path === "/api/list").map((r) => r.query);
    await sheet.getByTestId("share-folder-toggle").click();
    const panel = sheet.getByTestId("share-folder-panel");
    await panel.locator(".folder-row").first().waitFor();
    assert.deepEqual(await panel.locator(".folder-row").evaluateAll((els) => els.map((e) => e.dataset.klasor)), ["Belgeler", "Filmler", "indirilenler", "Müzik"],
      "by name, hidden folders left out");
    assert.equal(await panel.locator('[data-klasor="Filmler"]').innerText().then((t) => t.includes("Paylaşılıyor")), true, "a shared folder is marked");
    assert.equal(listReads().at(-1), "?path=&dirs=1");
    await panel.getByRole("button", { name: "Belgeler içine gir" }).click();
    await panel.locator('[data-klasor="Belgeler/Faturalar"]').waitFor();
    assert.equal(listReads().at(-1), "?path=Belgeler&dirs=1");
    assert.match(await panel.locator('[data-klasor="Belgeler/Ortak"]').innerText(), /Paylaşılıyor/);
    assert.equal(await panel.locator(".folder-where").textContent(), "Şu an: /srv/Belgeler");
    await panel.getByRole("button", { name: "Faturalar seç" }).click();
    await panel.waitFor({ state: "detached" });
    assert.equal(await sheet.getByTestId("share-folder-value").inputValue(), "/srv/Belgeler/Faturalar");
    await page.waitForURL((u) => new URLSearchParams(u.hash.split("?")[1]).get("yeni") === "Belgeler/Faturalar", "the chosen folder is in the address");
    assert.equal(await sheet.locator("h2").innerText(), "Faturalar · WebDAV ile paylaş");
    await focusOn(page, "share-folder-toggle");
    // Esc closes the panel only.
    await sheet.getByTestId("share-folder-toggle").click();
    await panel.waitFor();
    await page.keyboard.press("Escape");
    await panel.waitFor({ state: "detached" });
    await sheet.waitFor();
    assert.equal(await guarded(page), true, "a chosen folder is a draft");
    // The user name rules.
    const user = sheet.locator('[data-alan="kullanici"]');
    const userError = () => sheet.locator(".field").filter({ has: page.locator('[data-alan="kullanici"]') }).locator(".field-error").innerText();
    await user.fill("OFIS");
    assert.equal(await userError(), "Bu kullanıcı adı başka bir paylaşımda kullanılıyor.", "case does not make another name");
    await user.fill("-x");
    assert.equal(await userError(), "Kullanıcı adı 3–32 harf/rakam veya . _ - içermeli; harf ya da rakamla başlamalı.");
    await user.fill("muhasebe");
    assert.equal(await sheet.locator(".field").filter({ has: page.locator('[data-alan="kullanici"]') }).locator(".field-error").count(), 0);
    // The password: rules, show/hide, the generator, copy.
    const pass = sheet.locator('[data-alan="parola"]');
    const passError = () => sheet.locator(".field").filter({ has: page.locator('[data-alan="parola"]') }).locator(".field-error").innerText();
    await pass.fill("kisa");
    assert.equal(await passError(), "Parola en az 8 karakter olmalı.");
    await pass.fill("iki:nokta12");
    assert.equal(await passError(), "Parolada : ve kontrol karakteri olamaz.");
    assert.equal(await pass.getAttribute("type"), "password");
    assert.equal(await pass.getAttribute("autocomplete"), "new-password");
    await sheet.getByTestId("share-pass-show").click();
    assert.equal(await pass.getAttribute("type"), "text");
    assert.equal(await sheet.getByTestId("share-pass-show").getAttribute("aria-pressed"), "true");
    await sheet.getByTestId("share-pass-show").click();
    assert.equal(await pass.getAttribute("type"), "password");
    await sheet.getByTestId("share-pass-generate").click();
    const generated = await pass.inputValue();
    assert.match(generated, /^[0-9a-f]{40}$/, "20 random bytes as hex");
    assert.equal(await pass.getAttribute("type"), "text", "a generated password is shown");
    await sheet.getByTestId("share-pass-generate").click();
    assert.notEqual(await pass.inputValue(), generated, "a new one each time");
    const password = await pass.inputValue();
    await sheet.getByRole("button", { name: "Parola kopyala" }).click();
    assert.equal(await page.evaluate(() => navigator.clipboard.readText()), password);
    // Read/write needs its acknowledgement; the share can start off; another duration.
    await draft.locator('[data-alan="izin"]').selectOption("rw");
    await draft.locator('[data-onay="yazma"]').waitFor();
    await draft.getByTestId("draft-switch").click();
    assert.equal(await draft.getByTestId("draft-switch").getAttribute("aria-checked"), "false");
    await draft.locator('[data-alan="sure"]').selectOption("30");
    await sheet.getByTestId("share-form-go").click();
    assert.deepEqual(await draft.locator(".field-error").allInnerTexts(), ["Yazma iznini onaylayın."]);
    assert.equal(posts("paylasim/kaydet").length, saves);
    await draft.locator('[data-onay="yazma"] input').check();
    await shot(page, "1440-light-yeni.png");
    // A refusal stays in the sheet with what was typed.
    expectedFailures = ["/api/konsol/paylasim/kaydet"];
    saveReplies.push({ status: 400, body: { error: "Bu klasör iç/geçici alan “indirilenler” ile çakışıyor. Bu alanı içermeyen bir klasör seçin." } });
    await sheet.getByTestId("share-form-go").click();
    await sheet.getByTestId("share-form-error").filter({ hasText: "“indirilenler” ile çakışıyor" }).waitFor();
    const body = { path: "Belgeler/Faturalar", username: "muhasebe", password, enabled: false, permission: "rw", days: 30, ack_write: true };
    assert.deepEqual(lastPost("paylasim/kaydet"), body, "the whole new share in one request");
    assert.equal(await user.inputValue(), "muhasebe");
    assert.equal(await pass.inputValue(), password);
    expectedFailures = [];
    const created = view();
    created.items.push(share(D, "Belgeler/Faturalar", "muhasebe", { enabled: false, permission: "rw", expires: NOW + 30 * DAY, active: false, reason: "Paylaşım kapalı." }));
    nextSave(created);
    await sheet.getByTestId("share-form-go").click();
    await sheet.waitFor({ state: "detached" });
    await noteIs(page, "Faturalar paylaşımı hazır.");
    assert.deepEqual(lastPost("paylasim/kaydet"), body);
    assert.equal(await hashOf(page), SHARES_URL, "closing removes the sheet from the address");
    await card(page, D).waitFor();
    assert.equal(await card(page, D).getByTestId("share-state").innerText(), "Kapalı");
    assert.equal(await page.getByTestId("share-count").innerText(), "6/32 klasör");
    assert.equal(await guarded(page), false, "no draft once saved");
    await focusOn(page, "share-add");
    // Opening again starts empty with the defaults; the password is gone.
    await page.getByTestId("share-add").click();
    await sheet.waitFor();
    assert.deepEqual([await sheet.locator('[data-alan="kullanici"]').inputValue(), await sheet.locator('[data-alan="parola"]').inputValue()], ["", ""]);
    assert.deepEqual([await draft.getByTestId("draft-switch").getAttribute("aria-checked"), await draft.locator('[data-alan="izin"]').inputValue(),
      await draft.locator('[data-alan="sure"]').inputValue()], ["true", "ro", "7"]);
    await page.keyboard.press("Escape");
    await sheet.waitFor({ state: "detached" });
    assert.equal(await hashOf(page), SHARES_URL);
    // A folder that is already shared: the sheet says so and offers its share.
    await page.getByTestId("share-add").click();
    await sheet.waitFor();
    await sheet.getByTestId("share-folder-toggle").click();
    await sheet.getByRole("button", { name: "Filmler seç" }).click();
    await sheet.getByTestId("share-exists").waitFor();
    await sheet.getByTestId("share-form-go").click();
    assert.equal(posts("paylasim/kaydet").length, saves + 2, "no request for a shared folder");
    await sheet.getByTestId("share-exists-edit").click();
    await page.waitForURL((u) => u.hash === `${SHARES_URL}&paylasim=${A}`);
    await sheet.locator("h2").filter({ hasText: "Filmler · paylaşımı düzenle" }).waitFor();
    await page.context().close();

    // ================= editing: only what changed is sent; the folder can move; removal from the sheet
    shares = view();
    page = await newPage();
    await openShares(page);
    await card(page, A).getByRole("button", { name: "Filmler paylaşımını düzenle" }).click();
    await page.waitForURL((u) => u.hash === `${SHARES_URL}&paylasim=${A}`);
    sheet = sheetOf(page);
    await sheet.waitFor();
    assert.equal(await sheet.locator("h2").innerText(), "Filmler · paylaşımı düzenle");
    assert.equal(await sheet.locator(".modal-desc").innerText(), "/srv/Filmler · klasör ve hesap");
    assert.equal(await sheet.getByTestId("share-folder-value").inputValue(), "/srv/Filmler");
    assert.equal(await sheet.locator('[data-alan="kullanici"]').inputValue(), "aile-medya");
    assert.equal(await sheet.locator('[data-alan="parola"]').inputValue(), "");
    assert.equal(await sheet.locator('[data-alan="parola"]').getAttribute("placeholder"), "Boş bırakın: mevcut parola korunur");
    assert.equal(await sheet.getByTestId("share-draft").count(), 0, "the switch, permission and duration stay on the card");
    assert.match(await sheet.innerText(), /Erişim \(açık ya da kapalı, izin, süre\) paylaşımın kartında değişir\./);
    assert(await sheet.getByTestId("share-form-go").isDisabled(), "nothing changed yet");
    assert.equal(await guarded(page), false);
    await sheet.locator('[data-alan="kullanici"]').fill("aile");
    assert.equal(await guarded(page), true);
    nextSave(view({ items: view().items.map((s) => (s.id === A ? { ...s, username: "aile" } : s)) }));
    await sheet.getByTestId("share-form-go").click();
    await sheet.waitFor({ state: "detached" });
    await noteIs(page, "Filmler paylaşımı güncellendi.");
    assert.deepEqual(lastPost("paylasim/kaydet"), { id: A, username: "aile" });
    assert.equal(await card(page, A).getByTestId("share-user").innerText(), "aile");
    // A new password and another folder; the same name and an empty password are left out.
    await card(page, A).getByRole("button", { name: "Filmler paylaşımını düzenle" }).click();
    await sheet.waitFor();
    await sheet.locator('[data-alan="parola"]').fill("kisa");
    await sheet.getByTestId("share-form-go").click();
    assert.equal(await sheet.locator(".field-error").innerText(), "Parola en az 8 karakter olmalı.");
    await sheet.locator('[data-alan="parola"]').fill("yeni-parola-2026");
    await sheet.getByTestId("share-folder-toggle").click();
    await sheet.getByRole("button", { name: "Müzik seç" }).click();
    nextSave(view({ items: view().items.map((s) => (s.id === A ? { ...s, username: "aile", path: "Müzik", name: "Müzik" } : s)) }));
    await sheet.getByTestId("share-form-go").click();
    await sheet.waitFor({ state: "detached" });
    assert.deepEqual(lastPost("paylasim/kaydet"), { id: A, path: "Müzik", password: "yeni-parola-2026" });
    await noteIs(page, "Filmler paylaşımı güncellendi.");
    assert.equal(await card(page, A).getByTestId("share-path").innerText(), "/srv/Müzik");
    // Removal from the sheet: the sheet closes, the typed confirmation opens.
    await card(page, B).getByRole("button", { name: "Ortak paylaşımını düzenle" }).click();
    await sheet.waitFor();
    await sheet.getByTestId("share-form-remove").click();
    ask = page.getByRole("dialog", { name: "“Ortak” paylaşımı kaldırılsın mı?" });
    await ask.waitFor();
    assert.equal(await hashOf(page), SHARES_URL);
    await ask.getByRole("textbox").fill("onayla");
    shares = clone(shares);
    shares.items = shares.items.filter((s) => s.id !== B);
    removeReplies.push({ body: shares });
    await ask.getByTestId("ask-go").click();
    await ask.waitFor({ state: "detached" });
    assert.deepEqual(lastPost("paylasim/kaldir"), { id: B });
    assert.equal(await card(page, B).count(), 0);
    await page.context().close();

    // ================= deep links: ?yeni=<folder>, ?paylasim=<id>
    shares = view();
    page = await newPage();
    await openShares(page, "&yeni=" + encodeURIComponent("Müzik"));
    sheet = sheetOf(page);
    await sheet.locator("h2").filter({ hasText: "Müzik · WebDAV ile paylaş" }).waitFor();
    assert.equal(await sheet.getByTestId("share-folder-value").inputValue(), "/srv/Müzik");
    await page.keyboard.press("Escape");
    await sheet.waitFor({ state: "detached" });
    // A folder that is already shared opens its share.
    await openShares(page, "&yeni=Belgeler%2FOrtak");
    await page.waitForURL((u) => u.hash === `${SHARES_URL}&paylasim=${B}`);
    await sheet.locator("h2").filter({ hasText: "Ortak · paylaşımı düzenle" }).waitFor();
    // A share's sheet; one that is gone says so.
    await openShares(page, "&paylasim=" + A);
    await sheet.locator("h2").filter({ hasText: "Filmler · paylaşımı düzenle" }).waitFor();
    await page.goto("about:blank");
    await openShares(page, "&paylasim=" + "9".repeat(24));
    await noteIs(page, "Bu paylaşım bulunamadı; kaldırılmış olabilir.");
    assert.equal(await hashOf(page), SHARES_URL);
    assert.equal(await sheet.count(), 0);
    // A hidden folder is refused before anything is sent.
    saves = posts("paylasim/kaydet").length;
    await openShares(page, "&yeni=.gizli");
    await sheet.waitFor();
    await sheet.locator('[data-alan="kullanici"]').fill("gizli");
    await sheet.locator('[data-alan="parola"]').fill("yeterince-uzun");
    await sheet.getByTestId("share-form-go").click();
    assert.equal(await sheet.locator(".field-error").first().innerText(), "Kök, gizli/iç klasörler ve geçersiz yollar paylaşılamaz.");
    assert.equal(posts("paylasim/kaydet").length, saves);
    await page.keyboard.press("Escape");
    await page.context().close();

    // ================= other states: empty, full, unreadable, no address
    page = await newPage();
    shares = view({ items: [] });
    await openShares(page);
    const empty = page.getByTestId("share-empty");
    await empty.waitFor();
    assert.match(await empty.innerText(), /Henüz paylaşım yok/);
    assert.equal(await page.getByTestId("share-count").innerText(), "0/32 klasör");
    await empty.getByRole("button", { name: "Paylaşım ekle" }).click();
    await sheetOf(page).waitFor();
    await page.keyboard.press("Escape");
    await shot(page, "1440-light-bos.png");
    shares = view({ max: 3 });
    await page.reload();
    await card(page, C).waitFor();
    assert(await page.getByTestId("share-add").isDisabled(), "the limit is reached");
    assert.match(await page.locator("#paylasim-sinir-dolu").innerText(), /En çok 3 paylaşım oluşturulabilir\./);
    expectedFailures = ["/api/konsol/paylasim"];
    h.status["/api/konsol/paylasim"] = 503;
    await page.reload();
    await page.getByTestId("share-load-error").filter({ hasText: "Paylaşımlar okunamadı: fixture" }).waitFor();
    delete h.status["/api/konsol/paylasim"];
    expectedFailures = [];
    // No usable address (the server could not name its Tailscale address): no Infuse fields.
    shares = withShare(view(), A, { url: "" });
    await page.reload();
    await card(page, A).waitFor();
    assert.equal(await card(page, A).getByTestId("share-no-url").innerText(), "Paylaşım adresi kullanılamıyor.");
    assert.equal(await card(page, A).getByTestId("share-infuse").count(), 0);
    await page.context().close();

    // ================= the palette leads here
    shares = view();
    page = await newPage();
    await page.goto(url("#/baglanti"));
    await page.locator("main h1").filter({ hasText: "Bağlantı" }).waitFor();
    await page.keyboard.press("Control+K");
    const palette = page.getByRole("dialog", { name: "Komut paleti" });
    await palette.waitFor();
    assert.deepEqual(await palette.locator(".palette-group-name").allInnerTexts(), ["Sayfalar", "Eylemler"]);
    await palette.getByRole("combobox").fill("paylaşım");
    assert.deepEqual(await palette.locator(".palette-option .palette-label").allInnerTexts(), ["Dosyalar", "Dosyalar → Paylaşımlar"]);
    await page.keyboard.press("ArrowDown");
    await page.keyboard.press("Enter");
    await page.waitForURL((u) => u.hash === SHARES_URL);
    await palette.waitFor({ state: "detached" });
    await card(page, A).waitFor();
    await page.context().close();

    // ================= 1440, 390 and 320 in both themes: no style attribute, no horizontal scroll
    shares = view();
    const VIEWS = [
      ["liste", SHARES_URL, "[data-paylasim]", true],
      ["sinir", SHARES_URL + "&sinir=1", "[data-testid=share-boundary-more]", true],
      ["yeni", SHARES_URL + "&yeni=" + encodeURIComponent("Belgeler/Faturalar"), "[data-testid=share-form]", false],
      ["duzenle", SHARES_URL + "&paylasim=" + A, "[data-testid=share-form]", false],
    ];
    for (const colorScheme of ["light", "dark"]) {
      for (const [width, height, mobile] of [[1440, 900, false], [390, 844, true], [320, 640, true]]) {
        page = await newPage({ colorScheme, viewport: { width, height }, ...(mobile ? { isMobile: true, hasTouch: true, reducedMotion: "reduce" } : {}) });
        for (const [name, hash, ready, full] of VIEWS) {
          await page.goto(url(hash));
          await page.locator(ready).first().waitFor();
          await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
          await noStyles(page, `${width} ${colorScheme} ${name}`);
          assert(await noHorizontalScroll(page), `${width} ${colorScheme} ${name}`);
          await shot(page, `${width}-${colorScheme}-${name}.png`, full);
        }
        // The folder chooser open in the sheet, and the removal question.
        await page.goto(url(SHARES_URL + "&yeni="));
        await sheetOf(page).getByTestId("share-folder-toggle").click();
        await sheetOf(page).getByTestId("share-folder-panel").locator(".folder-row").first().waitFor();
        await noStyles(page, `${width} ${colorScheme} klasor`);
        assert(await noHorizontalScroll(page));
        await shot(page, `${width}-${colorScheme}-klasor.png`);
        await page.goto(url(SHARES_URL));
        await card(page, B).getByRole("button", { name: "Ortak paylaşımını kaldır" }).click();
        await page.getByRole("dialog", { name: "“Ortak” paylaşımı kaldırılsın mı?" }).waitFor();
        await noStyles(page, `${width} ${colorScheme} kaldir`);
        await shot(page, `${width}-${colorScheme}-kaldir.png`);
        await page.keyboard.press("Escape");
        if (width === 390) {
          await page.goto(url(SHARES_URL + "&paylasim=" + A));
          const box = await page.getByRole("dialog", { name: "Filmler · paylaşımı düzenle" }).boundingBox();
          assert(Math.abs(box.y + box.height - height) <= 1 && box.width === width, "a bottom sheet on a phone");
        }
        await page.context().close();
      }
    }

    assert.deepEqual(h.errors, []);
    console.log("PASS: Konsol Paylaşımlar under the production CSP — the boundary notice (detail in the address), n/max, one card per share " +
      "in each state (Açık, Süresi doldu, Klasör bulunamadı, Kapalı, Kullanılamıyor) with the folder, the account copy, the switch, " +
      "permission and duration with renewal from today, expiry, reasons, the address copy and the Infuse fields, no address; the exact " +
      "flat bodies (enabled, permission with ack_write, days), the read/write question and declining it, a refused read/write, turning on " +
      "a share whose time is up, refusals in the server's words with a fresh read, one change at a time, a share off with its folder gone " +
      "that cannot be turned on, removal with the typed word and a refusal, the create sheet (folder chooser over the user area with " +
      "/api/list, hidden folders left out, shared ones marked, the user name and password rules, show/hide, the generator, copy, the " +
      "defaults on, read-only, seven days, the acknowledgement, the whole body, a refusal keeping the form, the password gone after " +
      "closing, an already shared folder), the edit sheet (only changed fields, moving the folder, removal from it), deep links (?yeni=, " +
      "?paylasim=, an unknown share, a hidden folder), empty / full / unreadable, the palette, 1440/390/320 in light and dark. " +
      "Screenshots: " + h.shots);
  } finally {
    await h.stop();
  }
})().catch((err) => {
  console.error(err);
  console.error("Screenshots: " + h.shots);
  process.exit(1);
});
