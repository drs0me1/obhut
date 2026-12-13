/* Konsol's Sistem (DD-258, DD-266; rebuild phase 5, A7; generation 3, docs/nesil-3.md): Sağlık with "Denetle ve
   onar" and its Onarım kaydı, Güncellemeler with Obhut's own version and the update run, Sunucu with the facts
   and the reboot, and Yedek (DD-306) with the backups, their download links and a backup run, in the committed build under Data/console/yeni, with the production CSP and fixture replies for
   every endpoint they read or post to (yeni-harness.cjs). Also the top bar's problem count leading here and the
   palette's entries. Fails on any console error, CSP violation or page error. Never contacts a server.
   PLAYWRIGHT_MODULE="$(npm root -g)/playwright" node Data/tests/yeni-sistem-ui.cjs */
const assert = require("node:assert/strict");

// ---- fixtures: documentation values only (RFC 5737/6598 addresses, example names); shapes as in api/sema.ts
const NOW = 1791845000;
const DAY = 86400;
const CHECKS = [
  { id: "firewall", name: "Güvenlik duvarı", status: "ok", detail: "Kurallar beklendiği gibi" },
  { id: "units", name: "Servisler", status: "bad", detail: "Çalışmayan: master-files-panel.service" },
  { id: "tailscale", name: "Tailscale", status: "ok", detail: "çalışıyor · 100.64.0.2" },
  { id: "disk", name: "Disk", status: "warn", detail: "/srv %91 dolu" },
];
const STEPS = [
  { id: "firewall", ad: "Güvenlik duvarı", durum: "ok", detay: "Kurallar yerinde" },
  { id: "units", ad: "Servisler", durum: "onarildi", detay: "Yeniden başlatıldı: master-files-panel.service" },
  { id: "tailscale", ad: "Tailscale", durum: "sorun", detay: "Durum: NeedsLogin; giriş gerekiyorsa sunucuda: sudo tailscale up" },
  { id: "ssh", ad: "SSH", durum: "atlandi", detay: "ssh.service kurulu değil" },
];
const REPORT = { durum: "tamam", kip: "onar", kaynak: "terminal", baslangic: NOW - 3 * 3600, bitis: NOW - 3 * 3600 + 40, adimlar: STEPS };
const repairState = (o = {}) => ({ calisiyor: false, kurulu: true, rapor: JSON.parse(JSON.stringify(REPORT)), ...o });
const update = (o = {}) => ({ kurulu: "2026.08.06-v2-248", kurulu_surum: "1.1.0", son: "2026.10.12-v2-252", son_surum: "1.2.0", commit: "abcdef1" + "0".repeat(33),
  yeni: true, denetlendi: NOW - 3600, hata: "", is: { durum: "tamam", hedef: "", mesaj: "", bitis: 0, asama: "" }, ...o });
const LOG72 = Array.from({ length: 80 }, (_, i) => `2026-10-13T0${Math.floor(i / 20)}:${String(i % 60).padStart(2, "0")}:00+03:00 master-onar[9${i}]: adım ${i + 1} tamam`).join("\n") + "\n";
const LOG7 = "2026-10-07T03:10:00+03:00 refresh-tailnet-config[401]: adres değişmedi\n2026-10-08T03:12:00+03:00 master-onar[402]: güvenlik duvarı denetlendi\n";

const data = {
  kaynaklar: { host: "sunucu", version: "2026.08.06-v2-248", surum: "1.1.0", domain: "ev", os: "Debian GNU/Linux 13 (trixie)", kernel: "6.12.0-1-amd64", uptime: 5 * DAY + 3600,
    cores: 4, read_at: NOW, sampled_at: NOW, cpu: 2.0, mem: { total: 8375186227, used: 696254464 },
    net: { wan: "203.0.113.10", wan6: "", iface: "eth0", tailscale: "100.64.0.2", tailscale6: "fd7a:115c:a1e0::2" }, root: "/srv", disk: { total: 269186688614, free: 255550000000 } },
  saglik: { status: "bad", read_at: NOW - 120, checks: CHECKS },
  guncelleme: update(),
  bekleyen: { bekleyen: null },
  etkinlik: { items: [] },
  onarim: repairState(),
};
const B1 = "obhut-yedek-20261213-0300-3.8.0.tar.zst.gpg", B0 = "obhut-yedek-20261212-0300-3.8.0.tar.zst.gpg";
const backups = (o = {}) => ({ kurulu: true, calisiyor: false, is: null, tut: 2, dosyalar: [
  { ad: B1, boyut: 5368709120, tarih: NOW - 3600, sha256: "ab".repeat(32) },
  { ad: B0, boyut: 5100000000, tarih: NOW - DAY - 3600, sha256: "" }], ...o });
data.yedek = backups();

let expectedFailures = [];
const h = require("./yeni-harness.cjs").create({ name: "konsol-yeni-sistem-ui", url: process.env.KONSOL_URL || "http://127.0.0.1:8773", data,
  expected: () => expectedFailures });
const { base, push, waitFor, newPage, posts, noHorizontalScroll, styleAttributes, shot } = h;

// ---- dynamic replies
const repairReplies = [];
h.handlers["/api/konsol/onarim"] = ({ method, body }) => (method === "POST" ? repairReplies.shift() ?? { status: 202, body: { kip: body.kip } } : undefined);
const logReplies = [];
h.handlers["/api/konsol/onarim/gunluk"] = ({ query }) =>
  logReplies.shift() ?? { contentType: "text/plain; charset=utf-8", body: query.get("sure") === "7g" ? LOG7 : LOG72 };
const updateReplies = [];
h.handlers["/api/konsol/guncelleme"] = ({ method, body }) => (method === "POST" ? updateReplies.shift() ?? { status: 202, body: { surum: body.surum } } : undefined);
const backupReplies = [];
h.handlers["/api/konsol/yedek"] = ({ method }) => (method === "POST" ? backupReplies.shift() ?? { status: 202, body: { ok: true } } : undefined);
h.unsigned = (p) => p.startsWith("/api/konsol/yedek/dosya/");
for (const name of [B1, B0]) h.handlers["/api/konsol/yedek/dosya/" + name] = () => ({ contentType: "application/octet-stream", body: "sifreli" });
const rebootReplies = [];
h.handlers["/api/konsol/yeniden-baslat"] = ({ method }) => (method === "POST" ? rebootReplies.shift() ?? { status: 202, body: { sure: 5 } } : undefined);

// ---- helpers
const url = (hash) => new URL("/" + hash, base).href;
const hashOf = (page) => page.evaluate(() => location.hash);
const queryOf = async (page) => new URLSearchParams((await hashOf(page)).split("?")[1] ?? "");
const lastPost = (key) => posts(key).at(-1);
const gets = (key) => h.requests.filter((r) => r.method === "GET" && r.path === "/api/konsol/" + key);
const job = (o) => ({ tur: "onarim", id: "onarim", ad: "İş", durum: "calisiyor", adim: "", bitis: null, ...o });
const dateTime = (s) => new Intl.DateTimeFormat("tr-TR", { day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" }).format(new Date(s * 1000));
const activeText = (page) => page.evaluate(() => {
  const e = document.activeElement;
  return e ? (e.getAttribute("aria-label") || e.textContent || "").trim().replace(/\s+/g, " ") : "";
});
async function noStyles(page, where) {
  assert.deepEqual(await styleAttributes(page), [], "no style attributes: " + where);
}
/** Marks the current document; `reloaded` is true once the page has loaded again. */
const mark = (page) => page.evaluate(() => (window.__eski = true));
const reloaded = (page) => page.evaluate(() => window.__eski !== true).catch(() => false);

(async () => {
  h.checkBuild();
  await h.start();
  try {
    // ================= Sistem → Sağlık (DD-293): what needs attention, everything behind the toggles; Denetle, Onar, the log
    let page = await newPage({ permissions: ["clipboard-read", "clipboard-write"] });
    await page.goto(url("#/sistem"));
    assert.equal(await page.locator("main h1").innerText(), "Sistem");
    const tabs = page.getByRole("tablist", { name: "Sistem bölümleri" }).getByRole("tab");
    assert.deepEqual(await tabs.allInnerTexts(), ["Sağlık", "Güncellemeler", "Sunucu", "Yedek"], "no Görünüm: the theme is the top bar's");
    assert.equal(await page.getByTestId("page-desc").innerText(), "Obhut'un kendisi: sağlık, sürüm, sunucu ve yedek.");
    assert.deepEqual(await page.locator('.sidebar .nav-item[aria-current="page"] .nav-label').allInnerTexts(), ["Sistem"]);
    // Only the checks that need attention are listed under the counts; the healthy ones wait behind the toggle.
    const checks = page.getByTestId("checks");
    const problems = checks.getByTestId("check-problems");
    await problems.waitFor();
    assert.deepEqual(await problems.locator(".health-item").evaluateAll((rows) => rows.map((r) => r.dataset.denetim)), ["units", "disk"], "problems first");
    assert.deepEqual(await problems.locator(".pill").allInnerTexts(), ["Sorun var", "Dikkat"]);
    assert.equal(await problems.locator('[data-denetim="units"] .cell-note').innerText(), "Çalışmayan: master-files-panel.service");
    assert.equal(await checks.locator(".card-actions .pill").innerText(), "Sorun var");
    assert.match(await page.getByTestId("checks-read").innerText(), /^1 sorun · 1 uyarı · 2 sorunsuz · son denetim \d\d:\d\d \(\d+ dakika önce\)$/);
    assert.equal(await checks.locator("table").count(), 0);
    const checksToggle = page.getByTestId("checks-toggle");
    assert.equal(await checksToggle.innerText(), "Tüm denetimler (4)");
    assert.equal(await checksToggle.getAttribute("aria-expanded"), "false");
    // The last report in one line (run over SSH), its state and counts, and only the steps repaired or with a problem.
    const repair = page.getByTestId("repair");
    await page.getByTestId("repair-summary").waitFor();
    assert.equal(await page.getByTestId("repair-head").innerText(), `Son onarım: ${dateTime(REPORT.bitis)} · SSH (sudo master-onar)`);
    assert.equal(await repair.locator(".repair-summary .pill").innerText(), "Tamamlandı · 1 sorun");
    assert.equal(await page.getByTestId("repair-line").innerText(), "4 adım · 1 sorunsuz · 1 onarıldı · 1 atlandı");
    const openSteps = page.getByTestId("repair-problems");
    assert.deepEqual(await openSteps.locator(".health-item").evaluateAll((rows) => rows.map((r) => r.dataset.adim)), ["units", "tailscale"]);
    assert.deepEqual(await openSteps.locator(".pill").allInnerTexts(), ["Onarıldı", "Sorun var"]);
    assert.equal(await openSteps.locator('[data-adim="units"] .cell-note').innerText(), STEPS[1].detay);
    assert.equal(await page.getByTestId("repair-facts").count(), 0);
    assert.equal(await page.getByTestId("repair-lock").count(), 0, "nothing locks it");
    await shot(page, "1440-light-saglik.png", true);
    // The toggles show everything: every check in a table, problems first; every step with the run's facts.
    await checksToggle.click();
    assert.equal(await checksToggle.getAttribute("aria-expanded"), "true");
    assert.equal(await checksToggle.innerText(), "Daha az göster");
    assert.deepEqual(await checks.locator("tbody tr").evaluateAll((rows) => rows.map((r) => r.dataset.denetim)), ["units", "disk", "firewall", "tailscale"], "problems first");
    assert.deepEqual(await checks.locator("tbody tr .pill").allInnerTexts(), ["Sorun var", "Dikkat", "Sorunsuz", "Sorunsuz"]);
    assert.equal(await checks.locator('tr[data-denetim="units"] td[data-label="Ayrıntı"]').innerText(), "Çalışmayan: master-files-panel.service");
    assert.equal(await problems.count(), 0, "the table takes the short list's place");
    const stepsToggle = page.getByTestId("repair-toggle");
    assert.equal(await stepsToggle.innerText(), "Tüm adımlar (4)");
    await stepsToggle.click();
    assert.equal(await stepsToggle.getAttribute("aria-expanded"), "true");
    assert.deepEqual(await page.getByTestId("repair-facts").locator("dd").allInnerTexts(), ["Denetim ve onarım", "SSH (sudo master-onar)", dateTime(REPORT.baslangic), dateTime(REPORT.bitis)]);
    assert.deepEqual(await page.getByTestId("repair-steps").locator(".health-item .pill").allInnerTexts(), ["Sorunsuz", "Onarıldı", "Sorun var", "Atlandı"]);
    assert.equal(await openSteps.count(), 0);
    await shot(page, "1440-light-saglik-tumu.png", true);
    await checksToggle.click();
    await stepsToggle.click();
    await problems.waitFor();
    await openSteps.waitFor();

    // Denetle starts at once (a check changes nothing); the report is read every 2 s while it runs.
    data.onarim = repairState({ calisiyor: true, rapor: { durum: "calisiyor", kip: "denetle", kaynak: "konsol", baslangic: NOW + 10, bitis: null, adimlar: [STEPS[0]] } });
    await page.getByTestId("repair-check").click();
    await waitFor(() => posts("onarim").length === 1, "the check's POST");
    assert.deepEqual(lastPost("onarim"), { kip: "denetle" });
    await page.getByTestId("repair-note").filter({ hasText: "Denetim başladı." }).waitFor();
    await page.getByTestId("repair-head").filter({ hasText: "Denetim sürüyor…" }).waitFor();
    assert(await page.getByTestId("repair-check").isDisabled() && await page.getByTestId("repair-fix").isDisabled(), "one run at a time");
    assert.equal(await repair.getAttribute("aria-busy"), "true");
    // The line says how far the run got; a step with nothing to attend to is not listed.
    await page.getByTestId("repair-line").filter({ hasText: /^1 adım bitti$/ }).waitFor();
    assert.equal(await repair.locator(".repair-summary .pill").innerText(), "Sürüyor");
    assert.equal(await openSteps.count(), 0);
    const reads = gets("onarim").length;
    data.onarim.rapor.adimlar.push({ id: "units", ad: "Servisler", durum: "calisiyor", detay: "" });
    await page.getByTestId("repair-line").filter({ hasText: "1 adım bitti · şimdi: Servisler" }).waitFor({ timeout: 5000 });
    assert(gets("onarim").length > reads, "read again while it runs");
    push("islemler", { items: [job({ tur: "onarim", id: "onarim", ad: "Denetle", adim: "Servisler" })] });
    data.onarim = repairState({ rapor: { durum: "tamam", kip: "denetle", kaynak: "konsol", baslangic: NOW + 10, bitis: NOW + 30,
      adimlar: [STEPS[0], { id: "units", ad: "Servisler", durum: "sorun", detay: "Çalışmayan: master-files-panel.service" }] } });
    push("islemler", { items: [job({ tur: "onarim", id: "onarim", ad: "Denetle", durum: "tamam", bitis: NOW + 30 })] });
    await page.getByTestId("repair-head").filter({ hasText: `Son denetim: ${dateTime(NOW + 30)} · Konsol` }).waitFor();
    assert.equal(await page.getByTestId("repair-line").innerText(), "2 adım · 1 sorunsuz");
    assert.deepEqual(await openSteps.locator(".health-item").evaluateAll((rows) => rows.map((r) => r.dataset.adim)), ["units"]);
    await stepsToggle.click();
    assert.deepEqual(await page.getByTestId("repair-facts").locator("dd").allInnerTexts(), ["Yalnız denetim", "Konsol", dateTime(NOW + 10), dateTime(NOW + 30)]);
    await stepsToggle.click();
    assert(await page.getByTestId("repair-fix").isEnabled());
    // Onar asks first; Esc keeps everything as it was and focus returns to Onar.
    await page.getByTestId("repair-fix").click();
    let dialog = page.getByRole("dialog", { name: "Denetim ve onarım başlasın mı?" });
    await dialog.waitFor();
    assert.equal(await activeText(page), "Vazgeç", "the safe choice has focus");
    await shot(page, "1440-light-onar-sor.png");
    await page.keyboard.press("Escape");
    await dialog.waitFor({ state: "detached" });
    assert(await page.getByTestId("repair-fix").evaluate((el) => el === document.activeElement), "focus returns to Onar");
    assert.equal(posts("onarim").length, 1, "nothing started");
    // A refusal stays in the dialog with the backend's words.
    expectedFailures = ["/api/konsol/onarim"];
    repairReplies.push({ status: 409, body: { error: "Onarım zaten sürüyor." } });
    await page.getByTestId("repair-fix").click();
    await dialog.waitFor();
    await dialog.getByTestId("repair-go").click();
    await dialog.getByTestId("repair-dialog-error").filter({ hasText: "Onarım zaten sürüyor." }).waitFor();
    data.onarim = repairState({ calisiyor: true, rapor: null });
    await dialog.getByTestId("repair-go").click();
    await dialog.waitFor({ state: "detached" });
    assert.deepEqual(posts("onarim"), [{ kip: "denetle" }, { kip: "onar" }, { kip: "onar" }]);
    await page.getByTestId("repair-note").filter({ hasText: "Denetim ve onarım başladı." }).waitFor();
    await page.getByTestId("repair-head").filter({ hasText: "Denetim ve onarım sürüyor…" }).waitFor();
    data.onarim = repairState();
    push("islemler", { items: [job({ tur: "onarim", id: "onarim", ad: "Denetle ve onar", durum: "tamam", bitis: NOW + 60 })] });
    await page.getByTestId("repair-head").filter({ hasText: "Son onarım:" }).waitFor();
    expectedFailures = [];

    // Onarım kaydı (A7): plain text in a sheet, at its newest line, copyable; the span is in the address.
    assert.equal(await page.getByTestId("repair-log").innerText(), "Onarım kaydı");
    await page.getByTestId("repair-log").click();
    let sheet = page.getByRole("dialog", { name: "Onarım kaydı" });
    await sheet.waitFor();
    assert.equal((await queryOf(page)).get("kayit"), "72s");
    assert.equal(await sheet.locator(".modal-desc").innerText(), "Son 72 saat");
    const logText = sheet.getByTestId("repair-log-text");
    await logText.waitFor();
    assert.equal(await logText.innerText(), LOG72.trim());
    assert.equal(gets("onarim/gunluk").at(-1).query, "?sure=72s");
    assert(await logText.evaluate((el) => el.scrollHeight > el.clientHeight && el.scrollTop + el.clientHeight >= el.scrollHeight - 2), "scrolled to the newest line");
    assert.equal(await sheet.locator('[data-sure="72s"]').getAttribute("aria-pressed"), "true");
    await sheet.getByRole("button", { name: "Onarım kaydı kopyala" }).click();
    await sheet.getByRole("status").filter({ hasText: "Onarım kaydı kopyalandı." }).waitFor();
    assert.equal(await page.evaluate(() => navigator.clipboard.readText()), LOG72.trim(), "the whole text is copied");
    await shot(page, "1440-light-onarim-gunlugu.png");
    await sheet.locator('[data-sure="7g"]').click();
    await page.waitForURL((u) => new URLSearchParams(u.hash.split("?")[1]).get("kayit") === "7g");
    await logText.filter({ hasText: "refresh-tailnet-config" }).waitFor();
    assert.equal(await sheet.locator(".modal-desc").innerText(), "Son 1 hafta");
    assert.equal(gets("onarim/gunluk").at(-1).query, "?sure=7g");
    // A reload opens the same sheet; a failed read says so; Esc closes it and the address forgets it.
    expectedFailures = ["/api/konsol/onarim/gunluk"];
    logReplies.push({ status: 502, body: { error: "Günlük okunamadı." } });
    await page.reload();
    sheet = page.getByRole("dialog", { name: "Onarım kaydı" });
    await sheet.getByTestId("repair-log-error").filter({ hasText: "Günlük okunamadı." }).waitFor();
    expectedFailures = [];
    logReplies.push({ contentType: "text/plain; charset=utf-8", body: "\n" });
    await sheet.locator('[data-sure="72s"]').click();
    await sheet.getByTestId("repair-log-text").filter({ hasText: "Bu sürede kayıt yok." }).waitFor();
    await page.keyboard.press("Escape");
    await sheet.waitFor({ state: "detached" });
    assert.equal(await hashOf(page), "#/sistem");
    // Keyboard: the tabs move with the arrows and the choice is in the address.
    await tabs.filter({ hasText: "Sağlık" }).focus();
    await page.keyboard.press("ArrowRight");
    await page.waitForURL((u) => u.hash === "#/sistem?sekme=guncellemeler");
    assert.equal(await activeText(page), "Güncellemeler");
    await page.keyboard.press("End");
    await page.waitForURL((u) => u.hash === "#/sistem?sekme=yedek");
    await page.keyboard.press("Home");
    await page.waitForURL((u) => u.hash === "#/sistem");
    await page.context().close();

    // All well: each card is its line of counts and its state, with nothing listed.
    const health = data.saglik;
    data.saglik = { status: "ok", read_at: NOW - 120, checks: CHECKS.map((c) => ({ ...c, status: "ok" })) };
    data.onarim = repairState({ rapor: { ...REPORT, kip: "denetle", kaynak: "konsol", adimlar: STEPS.map((x) => ({ ...x, durum: "ok" })) } });
    page = await newPage();
    await page.goto(url("#/sistem"));
    await page.getByTestId("repair-line").filter({ hasText: "4 adımın hepsi sorunsuz" }).waitFor();
    assert.equal(await page.getByTestId("checks").locator(".card-actions .pill").innerText(), "Sağlıklı");
    assert.match(await page.getByTestId("checks-read").innerText(), /^4 sorunsuz · son denetim /);
    assert.equal(await page.getByTestId("repair").locator(".repair-summary .pill").innerText(), "Tamamlandı");
    assert.equal(await page.getByTestId("check-problems").count() + await page.getByTestId("repair-problems").count(), 0, "nothing to attend to");
    assert.deepEqual(await page.locator("[data-testid=checks-toggle], [data-testid=repair-toggle]").allInnerTexts(), ["Tüm denetimler (4)", "Tüm adımlar (4)"]);
    await shot(page, "1440-light-saglik-sorunsuz.png", true);
    await page.context().close();
    data.saglik = health;
    data.onarim = repairState();

    // ================= Güncellemeler: versions, Yeniden denetle, the confirmation, the run, the reload
    page = await newPage();
    await page.goto(url("#/sistem?sekme=guncellemeler"));
    const facts = page.getByTestId("update-facts");
    await facts.waitFor();
    assert.deepEqual(await facts.locator("dd").allInnerTexts(), ["1.1.0 yapı 2026.08.06-v2-248", "1.2.0 yapı 2026.10.12-v2-252 · abcdef1",
      `${dateTime(NOW - 3600)} (60 dakika önce)`]);
    assert.equal(await page.getByTestId("update-state").innerText(), "Yeni sürüm var");
    assert.equal(await page.locator("#surum-baslik").innerText(), "Obhut");
    assert.equal(await page.getByTestId("app-updates").count(), 0, "the download service's image is updated on İndirme");
    await shot(page, "1440-light-guncellemeler.png", true);
    data.guncelleme = update({ denetlendi: NOW });
    await page.getByTestId("update-check").click();
    await page.getByTestId("update-note").filter({ hasText: "Yeni sürüm var: 1.2.0" }).waitFor();
    assert.equal(gets("guncelleme").at(-1).query, "?yenile=1", "past the server's cache");
    // The confirmation says what happens; a refusal stays in it.
    await page.getByTestId("update-start").click();
    dialog = page.getByRole("dialog", { name: "Sunucu 1.2.0 sürümüne güncellensin mi?" });
    await dialog.waitFor();
    assert.equal(await dialog.locator(".modal-desc").innerText(), "Kurulu: 1.1.0 → 1.2.0");
    assert.deepEqual(await dialog.locator(".modal-list li").allInnerTexts(), ["Kod GitHub'dan indirilir (commit abcdef1).",
      "Sistem paketleri de güncellenir; birkaç dakika sürebilir.", "Konsol ve servisler yeniden başlar; bitince sayfa kendini yeniler."]);
    await shot(page, "1440-light-guncelle-sor.png");
    expectedFailures = ["/api/konsol/guncelleme"];
    updateReplies.push({ status: 409, body: { error: "Bir onarım sürüyor; bitince yeniden deneyin." } });
    await dialog.getByTestId("update-go").click();
    await dialog.getByTestId("update-dialog-error").filter({ hasText: "Bir onarım sürüyor; bitince yeniden deneyin." }).waitFor();
    expectedFailures = [];
    await dialog.getByTestId("update-go").click();
    await dialog.waitFor({ state: "detached" });
    assert.deepEqual(posts("guncelleme"), [{ surum: "2026.10.12-v2-252", commit: "abcdef1" + "0".repeat(33) }, { surum: "2026.10.12-v2-252", commit: "abcdef1" + "0".repeat(33) }]);
    const run = page.getByTestId("update-run");
    await run.getByTestId("update-stage").filter({ hasText: "İndiriliyor" }).waitFor();
    // The server now reports the run (its unit is active).
    data.guncelleme = update({ is: { durum: "calisiyor", hedef: "2026.10.12-v2-252", mesaj: "", bitis: null, asama: "İndiriliyor" } });
    assert(await page.getByTestId("update-check").isDisabled(), "no check while it runs");
    // An earlier run's end, still listed, does not count.
    push("islemler", { items: [job({ tur: "guncelleme", id: "guncelleme", ad: "Güncelleme · 1.1.0", durum: "tamam", bitis: NOW - 3000 })] });
    await page.waitForTimeout(300);
    assert.equal(await run.getByTestId("update-stage").innerText(), "İndiriliyor");
    push("islemler", { items: [job({ tur: "guncelleme", id: "guncelleme", ad: "Güncelleme · 2026.10.12-v2-252", adim: "Paketler kuruluyor" })] });
    await run.getByTestId("update-stage").filter({ hasText: "Paketler kuruluyor" }).waitFor();
    await shot(page, "1440-light-guncelleniyor.png");
    await mark(page);
    data.guncelleme = update({ kurulu: "2026.10.12-v2-252", kurulu_surum: "1.2.0", yeni: false, is: { durum: "tamam", hedef: "2026.10.12-v2-252", mesaj: "", bitis: NOW + 900, asama: "" } });
    push("islemler", { items: [job({ tur: "guncelleme", id: "guncelleme", ad: "Güncelleme · 2026.10.12-v2-252", durum: "tamam", bitis: NOW + 900 })] });
    await page.getByTestId("update-done").filter({ hasText: "Güncelleme tamamlandı: 1.2.0. Sayfa yenileniyor…" }).waitFor();
    await page.waitForEvent("load", { timeout: 6000 });
    assert(await reloaded(page), "the page loaded Konsol's new files");
    await page.getByTestId("update-state").filter({ hasText: "Güncel" }).waitFor();
    await page.context().close();
    // A failed run: its message, no reload.
    data.guncelleme = update();
    page = await newPage();
    await page.goto(url("#/sistem?sekme=guncellemeler"));
    await page.getByTestId("update-start").click();
    await page.getByRole("dialog").getByTestId("update-go").click();
    await page.getByTestId("update-run").waitFor();
    await mark(page);
    push("islemler", { items: [job({ tur: "guncelleme", id: "guncelleme", ad: "Güncelleme", durum: "hata", adim: "İndirme başarısız: ağ hatası", bitis: NOW + 900 })] });
    await page.getByTestId("update-failed").filter({ hasText: "Güncelleme başarısız: İndirme başarısız: ağ hatası" }).waitFor();
    await page.waitForTimeout(3000);
    assert(!(await reloaded(page)), "a failed run does not reload");
    assert.equal(await page.getByTestId("update-run").count(), 0);
    assert(await page.getByTestId("update-start").isEnabled(), "may be tried again");
    await page.context().close();
    // A check that failed.
    data.guncelleme = update({ yeni: false, son: null, son_surum: null, commit: null, hata: "GitHub'a ulaşılamadı.", is: { durum: "hata", hedef: "", mesaj: "imza doğrulanamadı", bitis: NOW - 50, asama: "" } });
    page = await newPage();
    await page.goto(url("#/sistem?sekme=guncellemeler"));
    await page.getByTestId("update-state").filter({ hasText: "Denetlenemedi" }).waitFor();
    assert.equal(await page.getByTestId("update-error").innerText(), "Sürüm denetlenemedi: GitHub'a ulaşılamadı.");
    assert.equal(await page.getByTestId("update-last-failure").innerText(), "Son deneme başarısız: imza doğrulanamadı");
    assert.equal(await page.getByTestId("update-start").count(), 0, "nothing to update to");
    await page.context().close();
    // DD-292: a newer build that kept the installed version is offered by its build too, not as the same version.
    data.guncelleme = update({ kurulu: "2026.08.06-v2-279", kurulu_surum: "2.0.0", son: "2026.08.06-v2-280", son_surum: "2.0.0" });
    page = await newPage();
    await page.goto(url("#/sistem?sekme=guncellemeler"));
    await page.getByTestId("update-start").filter({ hasText: "2.0.0 · v2-280 sürümüne güncelle" }).waitFor();
    assert.deepEqual((await page.getByTestId("update-facts").locator("dd").allInnerTexts()).slice(0, 2),
      ["2.0.0 yapı 2026.08.06-v2-279", "2.0.0 yapı 2026.08.06-v2-280 · abcdef1"]);
    await page.getByTestId("update-start").click();
    await page.getByRole("dialog", { name: "Sunucu 2.0.0 · v2-280 sürümüne güncellensin mi?" }).locator(".modal-desc").filter({ hasText: "Kurulu: 2.0.0 → 2.0.0 · v2-280" }).waitFor();
    await page.context().close();
    data.guncelleme = update();

    // ================= Sunucu: the facts; the reboot with the typed word, the wait and the reconnect
    page = await newPage();
    await page.goto(url("#/sistem?sekme=sunucu"));
    const server = page.getByTestId("server-facts");
    await server.locator("dd").first().waitFor();
    const fact = (id) => server.locator(`[data-bilgi="${id}"]`).innerText();
    assert.deepEqual(await server.locator("dd").evaluateAll((dds) => dds.map((d) => d.dataset.bilgi)),
      ["host", "os", "kernel", "version", "build", "uptime", "tailscale", "wan", "panel", "root"], "the facts in their order");
    assert.deepEqual(await Promise.all(["host", "os", "kernel", "version", "build", "uptime", "tailscale", "wan", "panel", "root"].map(fact)), [
      "sunucu", "Debian GNU/Linux 13 (trixie)", "6.12.0-1-amd64", "1.1.0", "2026.08.06-v2-248", "5 gün", "100.64.0.2 · fd7a:115c:a1e0::2",
      "203.0.113.10 (eth0)", "panel.ev", "/srv"]);
    assert.equal(await page.getByTestId("reboot").locator(".card-text").innerText(),
      "Tüm servisler durur; sunucu birkaç dakika içinde geri gelir. Süren indirmeler, aktarımlar ve WebDAV bağlantıları kesilir.");
    await page.getByTestId("reboot-open").click();
    sheet = page.getByRole("dialog", { name: "Sunucu yeniden başlatılsın mı?" });
    await sheet.waitFor();
    assert.equal(await sheet.locator(".modal-desc").innerText(), "sunucu");
    const go = sheet.getByTestId("reboot-go");
    assert(await go.isDisabled(), "the typed word first");
    const word = sheet.getByLabel("Onaylamak için onayla yazın");
    assert(await word.evaluate((el) => el === document.activeElement), "the field has focus");
    await word.fill("onay");
    assert(await go.isDisabled());
    await word.fill(" ONAYLA ");
    assert(await go.isEnabled(), "Turkish case rules, spaces ignored");
    await shot(page, "1440-light-yeniden-baslat.png");
    expectedFailures = ["/api/konsol/yeniden-baslat"];
    rebootReplies.push({ status: 409, body: { error: "Güncelleme sürüyor; bitince yeniden deneyin." } });
    await go.click();
    await sheet.getByTestId("reboot-error").filter({ hasText: "Güncelleme sürüyor; bitince yeniden deneyin." }).waitFor();
    expectedFailures = ["/api/konsol/kaynaklar"];
    await go.click();
    await sheet.waitFor({ state: "detached" });
    assert.deepEqual(posts("yeniden-baslat"), [{}, {}]);
    const wait = page.getByTestId("reboot-wait");
    await wait.filter({ hasText: "Sunucu 5 saniye içinde yeniden başlıyor; Konsol birkaç dakika ulaşılamaz." }).waitFor();
    assert(await page.getByTestId("reboot-open").isDisabled(), "asked once");
    await mark(page);
    h.status["/api/konsol/kaynaklar"] = 503;
    await page.locator('[data-testid="reboot-wait"][data-asama="kapali"]').waitFor({ timeout: 6000 });
    await shot(page, "1440-light-yeniden-basliyor.png");
    delete h.status["/api/konsol/kaynaklar"];
    data.kaynaklar = { ...data.kaynaklar, uptime: 40 };
    await page.locator('[data-testid="reboot-wait"][data-asama="acildi"]').waitFor({ timeout: 6000 });
    await page.waitForEvent("load", { timeout: 6000 });
    assert(await reloaded(page), "the page reconnects by loading again");
    expectedFailures = [];
    data.kaynaklar = { ...data.kaynaklar, uptime: 5 * DAY + 3600 };
    await page.context().close();

    // ================= Yedek (DD-306): the backups newest first, a plain download link, the passphrase twice, the run
    page = await newPage();
    await page.goto(url("#/sistem?sekme=yedek"));
    const list = page.getByTestId("backup-list");
    await list.locator(".backup-item").first().waitFor();
    assert.deepEqual(await list.locator(".backup-item").evaluateAll((rows) => rows.map((r) => r.dataset.yedek)), [B1, B0]);
    assert.match(await list.locator(`[data-yedek="${B1}"] .cell-note`).first().innerText(), /^.+ \(60 dakika önce\) · 5,0 GB$/);
    assert.equal(await list.locator(`[data-yedek="${B1}"] .backup-digest`).innerText(), "ab".repeat(32));
    assert.equal(await list.locator(`[data-yedek="${B0}"] .backup-digest`).innerText(), "—", "no digest beside it");
    assert.match(await page.getByTestId("backup").locator(".card-text").innerText(), /İndirilenler ve paylaşımlar yedeğe girmez\. Sunucuda en yeni 2 yedek tutulur\./);
    const [download] = await Promise.all([page.waitForEvent("download"), list.getByRole("link", { name: "İndir: " + B1 }).click()]);
    assert.equal(download.suggestedFilename(), B1);
    assert.equal(gets("yedek/dosya/" + B1).length, 1, "a plain link the backend streams");
    await page.getByTestId("backup-open").click();
    sheet = page.getByRole("dialog", { name: "Yedek alınsın mı?" });
    await sheet.waitFor();
    assert(await sheet.getByTestId("backup-pass").evaluate((el) => el === document.activeElement), "the passphrase has focus");
    await sheet.getByTestId("backup-go").click();
    await sheet.locator(".field-error").filter({ hasText: "Parola en az 12 karakter olmalı." }).waitFor();
    await sheet.getByTestId("backup-pass").fill("on-iki-karakter");
    await sheet.getByTestId("backup-pass2").fill("on-iki-karakteR");
    await sheet.getByTestId("backup-go").click();
    await sheet.locator(".field-error").filter({ hasText: "İki parola aynı değil." }).waitFor();
    assert.equal(posts("yedek").length, 0, "nothing is sent before the form is right");
    await sheet.getByTestId("backup-pass2").fill("on-iki-karakter");
    expectedFailures = ["/api/konsol/yedek"];
    backupReplies.push({ status: 409, body: { error: "Onarım sürüyor; bitince yeniden deneyin." } });
    await sheet.getByTestId("backup-go").click();
    await sheet.getByTestId("backup-error").filter({ hasText: "Onarım sürüyor; bitince yeniden deneyin." }).waitFor();
    expectedFailures = [];
    data.yedek = backups({ calisiyor: true, is: { durum: "calisiyor", adim: "Git verisi okunuyor (Git sunucusu duruyor)", mesaj: "", baslangic: NOW, bitis: null, dosya: "" } });
    await sheet.getByTestId("backup-go").click();
    await sheet.waitFor({ state: "detached" });
    assert.deepEqual(posts("yedek"), [{ parola: "on-iki-karakter" }, { parola: "on-iki-karakter" }]);
    await page.getByTestId("backup-stage").filter({ hasText: "Git verisi okunuyor (Git sunucusu duruyor)" }).waitFor();
    assert(await page.getByTestId("backup-open").isDisabled(), "one run at a time");
    // The run's end: the list is read again (every 5 s while it runs) and shows the new backup first.
    const B2 = "obhut-yedek-20261213-0900-3.8.0.tar.zst.gpg";
    data.yedek = backups({ is: { durum: "tamam", adim: "", mesaj: B2 + " yazıldı", baslangic: NOW, bitis: NOW + 300, dosya: B2 } });
    data.yedek.dosyalar = [{ ad: B2, boyut: 5400000000, tarih: NOW + 300, sha256: "cd".repeat(32) }, data.yedek.dosyalar[0]];
    await list.locator(`[data-yedek="${B2}"]`).waitFor({ timeout: 8000 });
    await page.getByTestId("backup-stage").waitFor({ state: "detached" });
    assert(await page.getByTestId("backup-open").isEnabled());
    await page.context().close();
    // A failed run is said in its words; a backup not installed locks the button.
    data.yedek = backups({ is: { durum: "hata", adim: "", mesaj: "Yedek yarıda kaldı; yeniden alın.", baslangic: NOW, bitis: NOW + 60, dosya: "" } });
    page = await newPage();
    await page.goto(url("#/sistem?sekme=yedek"));
    await page.getByTestId("backup-failed").filter({ hasText: "Son yedek alınamadı: Yedek yarıda kaldı; yeniden alın." }).waitFor();
    data.yedek = backups({ kurulu: false, dosyalar: [] });
    await page.reload();
    await page.getByTestId("backup-missing").waitFor();
    assert(await page.getByTestId("backup-open").isDisabled());
    assert.equal(await page.getByTestId("backup-list").locator(".empty-title").innerText(), "Henüz yedek yok");
    await page.context().close();
    data.yedek = backups();

    // ================= no Görünüm: an old tab address shows Sağlık; the theme is the top bar's (yeni-ui.cjs)
    page = await newPage();
    await page.goto(url("#/sistem?sekme=gorunum"));
    await page.getByTestId("checks").waitFor();
    assert.equal(await page.getByRole("tab", { selected: true }).innerText(), "Sağlık");
    assert.equal(await page.getByRole("radio", { name: "Koyu" }).count(), 0);
    await page.context().close();

    // ================= the repair tool missing: a lock in words, both buttons off, the log still readable
    data.onarim = repairState({ kurulu: false, rapor: null });
    page = await newPage();
    await page.goto(url("#/sistem"));
    await page.getByTestId("repair-lock").filter({ hasText: "Onarım aracı kurulu değil; kurulumu bir kez yeniden çalıştırın." }).waitFor();
    assert(await page.getByTestId("repair-check").isDisabled() && await page.getByTestId("repair-fix").isDisabled());
    assert.equal(await page.getByTestId("repair-check").getAttribute("aria-describedby"), "onarim-kilit");
    assert(await page.getByTestId("repair-log").isEnabled(), "the log is read anyway");
    await page.context().close();
    data.onarim = repairState();

    // ================= the shell: the top bar's count leads to Sağlık, the palette knows the tabs
    page = await newPage();
    await page.goto(url("#/baglanti"));
    const chip = page.locator("[data-testid=problems]:visible");
    await chip.filter({ hasText: "2 konu" }).waitFor();
    assert.equal(await chip.getAttribute("href"), "#/sistem");
    await chip.click();
    await page.waitForURL((u) => u.hash === "#/sistem");
    await page.getByTestId("checks").waitFor();
    await page.keyboard.press("Control+K");
    const palette = page.getByRole("dialog", { name: "Komut paleti" });
    const input = palette.getByRole("combobox");
    const labels = () => palette.locator(".palette-option .palette-label").allInnerTexts();
    await input.fill("onarım kaydı");
    assert.deepEqual(await labels(), ["Sistem"], "Sağlık is the section's own page");
    await input.fill("görünüm");
    assert.deepEqual(await labels(), ["Tema: sistem", "Tema: açık", "Tema: koyu"], "no Görünüm tab");
    await input.fill("reboot");
    assert.deepEqual(await labels(), ["Sistem → Sunucu"]);
    for (const gone of ["hesap", "işlem geçmişi", "podman", "gelişmiş"]) {
      await input.fill(gone);
      assert(!(await labels()).some((l) => /Hesap|İşlem geçmişi|Podman|Gelişmiş/.test(l)), "the removed views are gone: " + gone);
    }
    await input.fill("sürüm");
    assert.deepEqual(await labels(), ["Sistem", "Sistem → Güncellemeler"], "the first tab is the section itself");
    await page.keyboard.press("ArrowDown");
    await page.keyboard.press("Enter");
    await page.waitForURL((u) => u.hash === "#/sistem?sekme=guncellemeler");
    await page.getByTestId("update-facts").waitFor();
    // Old tab addresses show the section's first tab.
    for (const old of ["hesap", "gecmis"]) {
      await page.goto(url("#/sistem?sekme=" + old));
      await page.getByTestId("checks").waitFor();
      assert.equal(await page.getByRole("tab", { selected: true }).innerText(), "Sağlık", old);
    }
    await page.context().close();

    // ================= 1440, 390 and 320 in both themes: no style attribute, no horizontal scroll
    const VIEWS = [
      ["saglik", "#/sistem", "[data-testid=repair-problems]"],
      ["guncellemeler", "#/sistem?sekme=guncellemeler", "[data-testid=update-facts]"],
      ["sunucu", "#/sistem?sekme=sunucu", "[data-bilgi=root]"],
      ["yedek", "#/sistem?sekme=yedek", "[data-testid=backup-download]"],
    ];
    const SHEETS = [["onarim-kaydi", "#/sistem?kayit=72s", "[data-testid=repair-log-text]"]];
    for (const colorScheme of ["light", "dark"]) {
      for (const [width, height, mobile] of [[1440, 900, false], [390, 844, true], [320, 640, true]]) {
        page = await newPage({ colorScheme, viewport: { width, height }, ...(mobile ? { isMobile: true, hasTouch: true, reducedMotion: "reduce" } : {}) });
        for (const [name, hash, ready] of [...VIEWS, ...SHEETS]) {
          await page.goto(url(hash));
          await page.locator(ready).first().waitFor();
          await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
          await noStyles(page, `${width} ${colorScheme} ${name}`);
          assert(await noHorizontalScroll(page), `${width} ${colorScheme} ${name}`);
          await shot(page, `${width}-${colorScheme}-${name}.png`, !SHEETS.some((s) => s[0] === name));
        }
        // Sağlık with both toggles open: every check and every step with the run's facts.
        await page.goto(url("#/sistem"));
        await page.reload();
        await page.getByTestId("checks-toggle").click();
        await page.getByTestId("repair-toggle").click();
        await page.getByTestId("repair-steps").waitFor();
        await noStyles(page, `${width} ${colorScheme} saglik-tumu`);
        assert(await noHorizontalScroll(page), `${width} ${colorScheme} saglik-tumu`);
        await shot(page, `${width}-${colorScheme}-saglik-tumu.png`, true);
        if (width === 390) {
          assert.equal(await page.getByTestId("checks-all").locator("tbody tr").first().evaluate((el) => getComputedStyle(el).display), "grid", "cards on a phone");
          await page.goto(url("#/sistem?kayit=72s"));
          const box = await page.getByRole("dialog", { name: "Onarım kaydı" }).boundingBox();
          assert(Math.abs(box.y + box.height - height) <= 1 && box.width === width, "a bottom sheet on a phone");
        }
        await page.context().close();
      }
    }

    assert.deepEqual(h.errors, []);
    console.log("PASS: Konsol's Sistem under the production CSP — Sağlık (only the checks and steps that need attention, the last repair " +
      "report in one line with its source and counts, every check and step behind the toggles, all well with nothing listed, Denetle at once, " +
      "Onar after a confirmation, a refusal, the report read every 2 s while a run goes on, its end through islemler, Onarım kaydı as plain " +
      "text in a sheet: 72 h / 1 week in the address, newest line, copy, a failed read, an empty log; the repair tool missing), " +
      "Güncellemeler (Obhut's versions and builds, no application images, Yeniden denetle with ?yenile=1, the confirmation's words, a " +
      "refusal, the run's stage through islemler, an earlier run ignored, the reload after success, a failed run without reload, a failed " +
      "check, a newer build with the same version named by its build), Sunucu (the facts in order, the reboot's typed word, a refusal, the " +
      "wait, the server going away and coming back, the reload), Yedek (the backups with size and digest, the download link, the " +
      "passphrase twice, a refusal, the run's stage, its end, a failed run, not installed), no Görünüm, old tab addresses, the top bar's count, the palette, keyboard " +
      "and focus, 1440/390/320 in light and dark. Screenshots: " + h.shots);
  } finally {
    await h.stop();
  }
})().catch((err) => {
  console.error(err);
  console.error("Screenshots: " + h.shots);
  process.exit(1);
});
