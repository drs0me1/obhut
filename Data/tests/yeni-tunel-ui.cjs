/* Konsol's Bağlantı → Tüneller (DD-299), in the committed build under Data/console/yeni with the production CSP and
   fixture replies (yeni-harness.cjs): the hub's address and counts, the machines with their state, last seen and
   services (scan, probe, "Tünel aç" filling the form), the tunnels with their route and state (on, off, an error,
   a machine offline), adding a machine (name rules, the install commands with copy, no token), a new install
   command, the display name, removing a machine with the typed word, adding, editing, switching and removing a
   tunnel with the exact request bodies, refusals in the server's words, the empty hub, Genel's row, 1440/390/320 in
   light and dark. Fails on any console error, CSP violation, page error or layout-audit finding (DD-270). Never
   contacts a server.
   PLAYWRIGHT_MODULE="$(npm root -g)/playwright" node Data/tests/yeni-tunel-ui.cjs */
const assert = require("node:assert/strict");

// ---- fixtures: documentation values only (RFC 5737 addresses, example names); shapes as in api/sema.ts
const NOW = Math.floor(Date.now() / 1000);  // the page counts "son görülme" from its own clock
const iso = (s) => new Date(s * 1000).toISOString();
const clone = (v) => JSON.parse(JSON.stringify(v));
const HUB = "203.0.113.7:443";
const svc = (addr, o = {}) => ({ proto: "tcp", addr, ...o });
const AGENTS = [
  { name: "ofis", label: "Ofis bilgisayarı", online: true, os: "linux", version: "79cf36f85b31", connected_at: iso(NOW - 3600),
    last_seen: iso(NOW - 5), via: "wss://" + HUB, scanned_at: iso(NOW - 120), rule_errors: {},
    services: [svc("127.0.0.1:22", { process: "sshd", kind: "ssh", label: "SSH" }), svc("0.0.0.0:5432", { process: "postgres", kind: "db", label: "PostgreSQL" })] },
  { name: "ev-nas", online: true, os: "linux", version: "79cf36f85b31", connected_at: iso(NOW - 600), last_seen: iso(NOW - 2),
    rule_errors: { r00000003: "dinlenemedi: 127.0.0.1:8080 kullanımda" }, services: [svc("127.0.0.1:8080", { process: "nginx" })] },
  { name: "laptop", online: false, os: "darwin", version: "4fc856339d68", last_seen: iso(NOW - 7200), services: [], rule_errors: {} },
];
const rule = (id, name, listen_agent, listen, target_agent, target, o = {}) =>
  ({ id, name, listen_agent, listen, target_agent, target, enabled: true, listen_online: true, target_online: true, ...o });
const RULES = [
  rule("r00000001", "Ofis SSH", "ev-nas", "127.0.0.1:2222", "ofis", "127.0.0.1:22"),
  rule("r00000002", "", "ofis", "127.0.0.1:5900", "laptop", "127.0.0.1:5900", { target_online: false }),
  rule("r00000003", "NAS web", "ev-nas", "127.0.0.1:8080", "ev-nas", "192.168.1.10:80", { error: "dinlenemedi: 127.0.0.1:8080 kullanımda" }),
  rule("r00000004", "Eski", "ofis", "127.0.0.1:3389", "ofis", "192.168.1.20:3389", { enabled: false }),
];
const MERKEZ = { version: "79cf36f85b31", hub_url: "wss://" + HUB, fingerprint: "sha256:" + "ab".repeat(32), started_at: iso(NOW - 86400),
  dist_available: true, agents_registered: 3, agents_online: 2, server_agent: "obhut", server_targets: ["127.0.0.1:62110"] };
const view = (o = {}) => ({ merkez: clone(MERKEZ), ajanlar: clone(AGENTS), kurallar: clone(RULES), ...o });
const INSTALL = (name) => ({ name, hub_url: "wss://" + HUB, fingerprint: MERKEZ.fingerprint, install: { code: "abcdefghjkmnpqrs", expires_at: iso(NOW + 900),
  linux: `curl -fsSLk --pinnedpubkey 'sha256//${"A".repeat(43)}=' https://${HUB}/install/abcdefghjkmnpqrs | sh`,
  windows: `$p='${"AB".repeat(32)}'; if (-not ('TxPin' -as [type])) { Add-Type -ReferencedAssemblies System.Net.Http -TypeDefinition 'kod' }; iex ([TxPin]::Client($p).GetStringAsync('https://${HUB}/install/abcdefghjkmnpqrs.ps1').GetAwaiter().GetResult())` } });

const data = {
  kaynaklar: { host: "sunucu", version: "2026.12.12-v2-286", surum: "3.3.0", domain: "ev", os: "Debian GNU/Linux 13 (trixie)", kernel: "6.12.0", uptime: 432000,
    cores: 4, read_at: NOW, sampled_at: NOW, cpu: 2.0, mem: { total: 8375186227, used: 696254464 },
    net: { wan: "203.0.113.7", wan6: "", iface: "eth0", tailscale: "100.64.0.2", tailscale6: "" }, root: "/srv", disk: { total: 269186688614, free: 255550000000 } },
  saglik: { status: "ok", read_at: NOW - 60, checks: [{ id: "tailscale", name: "Tailscale", status: "ok", detail: "çalışıyor" }] },
  guncelleme: { kurulu: "2026.12.12-v2-286", kurulu_surum: "3.3.0", son: "2026.12.12-v2-286", son_surum: "3.3.0", commit: "0".repeat(40), yeni: false,
    denetlendi: NOW, hata: "", is: { durum: "tamam", hedef: "", mesaj: "", bitis: 0, asama: "" } },
  bekleyen: { bekleyen: null },
  etkinlik: { items: [] },
  paylasim: { host: "http://100.64.0.2:61010", items: [], max: 32, limits: {} },
  "wireguard/state": { kurulu: true, durduruldu: false, endpoint: "203.0.113.7", max: 10, reserved: [22, 53],
    defaults: { dns: "1.1.1.1, 1.0.0.1", keepalive: 21, mtu: 1420, port: 61001 }, now: NOW, active_window: 45, networks: [], revizyon: "rev-wg" },
  git: { adres: "http://git.ev", durum: "active", imaj: "registry.example/gitea@sha256:" + "c".repeat(64), surum: "1.0.0", depolar: 11 },
  indirme: { durum: "active", adres: "http://indir.ev", imaj: "", kanal: "", torrent: { acik: false, port: 6881 }, guncelleniyor: false, guncelleme: null, kullanim: null },
};

let expectedFailures = [];
const h = require("./yeni-harness.cjs").create({ name: "konsol-yeni-tunel-ui", url: process.env.KONSOL_URL || "http://127.0.0.1:8777", data,
  expected: () => expectedFailures });
const { base, newPage, posts, noHorizontalScroll, styleAttributes, shot } = h;

// ---- the hub: the view, and each change (a refusal may be queued for the next one)
let hub = view();
const refusals = {};  // path → { status, body } for the next request to it
const refusal = (path) => {
  const r = refusals[path];
  delete refusals[path];
  return r;
};
h.handlers["/api/konsol/tunel"] = () => ({ body: hub });
h.handlers["/api/konsol/tunel/ajanlar"] = ({ body }) => refusal("ajanlar") ?? { status: 201, body: INSTALL(body.name) };
h.handlers["/api/konsol/tunel/kurallar"] = ({ body }) => {
  const r = refusal("kurallar");
  if (r) return r;
  hub.kurallar.push(rule("r0000000a", body.name, body.listen_agent, body.listen, body.target_agent, body.target, { enabled: body.enabled }));
  return { status: 201, body: { id: "r0000000a", ...body } };
};
h.dynamic = [
  [/^\/api\/konsol\/tunel\/ajanlar\/([^/]+)\/(kur|kaldir|etiket|tara|tani)$/, (req, m) => {
    const name = decodeURIComponent(m[1]);
    const r = refusal(m[2]);
    if (r) return r;
    const agent = hub.ajanlar.find((a) => a.name === name);
    if (m[2] === "kur") return { status: 201, body: INSTALL(name) };
    if (m[2] === "kaldir") {
      hub.ajanlar = hub.ajanlar.filter((a) => a.name !== name);
      hub.kurallar = hub.kurallar.filter((x) => x.listen_agent !== name && x.target_agent !== name);
      return { body: { ok: true } };
    }
    if (m[2] === "etiket") {
      if (req.body.label) agent.label = req.body.label;
      else delete agent.label;
      return { body: { ok: true } };
    }
    if (m[2] === "tara") {
      agent.services.push(svc("127.0.0.1:631", { process: "cupsd", kind: "printer", label: "Yazıcı" }));
      return { body: agent };
    }
    return { body: { addr: req.body.addr, kind: "ssh", detail: "OpenSSH 9.2" } };
  }],
  [/^\/api\/konsol\/tunel\/kurallar\/(r[0-9a-f]{8})(\/kaldir)?$/, (req, m) => {
    const r = refusal(m[2] ? "kural-kaldir" : "kural");
    if (r) return r;
    if (m[2]) {
      hub.kurallar = hub.kurallar.filter((x) => x.id !== m[1]);
      return { body: { ok: true } };
    }
    Object.assign(hub.kurallar.find((x) => x.id === m[1]), req.body);
    return { body: { id: m[1], ...req.body } };
  }],
];

// ---- helpers
const url = (hash) => new URL("/" + hash, base).href;
const TUNNELS = "#/baglanti?sekme=tuneller";
const machine = (page, name) => page.locator(`[data-makine="${name}"]`);
const tunnel = (page, id) => page.locator(`[data-tunel="${id}"]`);
const dialog = (page, name) => page.getByRole("dialog", { name });
const noteIs = (page, text) => page.getByTestId("tunnel-note").filter({ hasText: text }).waitFor();
async function noStyles(page, where) {
  assert.deepEqual(await styleAttributes(page), [], "no style attributes: " + where);
}
async function openTunnels(page) {
  await page.goto(url(TUNNELS));
  await page.getByTestId("tunnel-hub").locator("dl").waitFor();
}

(async () => {
  h.checkBuild();
  await h.start();
  try {
    // ================= the hub, the machines, the tunnels
    let page = await newPage({ permissions: ["clipboard-read", "clipboard-write"] });
    await openTunnels(page);
    assert.equal(await page.getByRole("tab", { name: "Tüneller" }).getAttribute("aria-selected"), "true");
    const facts = await page.getByTestId("tunnel-hub").locator("dd").allInnerTexts();
    assert.deepEqual(facts, [HUB, "2/3 çevrimiçi", "4", "79cf36f85b31"]);
    assert.deepEqual(await page.locator("[data-makine] .col-main strong").allInnerTexts(), ["Ofis bilgisayarı", "ev-nas", "laptop"]);
    assert.match(await machine(page, "ofis").locator(".cell-sub").innerText(), /^ofis · linux · sürüm 79cf36f85b31$/);
    assert.deepEqual(await page.locator("[data-makine] .pill").allInnerTexts(), ["Çevrimiçi", "Çevrimiçi", "Çevrimdışı"]);
    assert.equal(await machine(page, "laptop").locator('td[data-label="Son görülme"]').innerText(), "2 saat önce");
    assert.deepEqual(await page.locator("[data-tunel] .col-main strong").allInnerTexts(), ["Ofis SSH", "127.0.0.1:5900", "NAS web", "Eski"]);
    assert.equal(await tunnel(page, "r00000001").locator(".cell-sub").innerText(), "ev-nas 127.0.0.1:2222 → Ofis bilgisayarı 127.0.0.1:22");
    assert.deepEqual(await page.locator("[data-tunel] .pill").allInnerTexts(), ["Çalışıyor", "Hedef çevrimdışı", "Hata", "Kapalı"]);
    assert.equal(await tunnel(page, "r00000003").locator(".cell-note").innerText(), "dinlenemedi: 127.0.0.1:8080 kullanımda");
    assert.equal(await page.getByTestId("tunnels").getByText(/token|GIZLI/).count(), 0);

    // ================= adding a machine: the name rules, the install commands, no token
    await page.getByTestId("tunnel-add-agent").click();
    let d = dialog(page, "Makine ekle");
    await d.getByLabel("Makinenin adı").fill("Ofis 2");
    await d.getByTestId("tunnel-agent-go").click();
    await d.getByText("Küçük harf, rakam ve tire; en çok 32 karakter.").waitFor();
    assert.equal(posts("tunel/ajanlar").length, 0, "a bad name is not sent");
    refusals.ajanlar = { status: 409, body: { error: "bu adda bir ajan zaten var" } };
    expectedFailures = ["/api/konsol/tunel/ajanlar"];
    await d.getByLabel("Makinenin adı").fill("ofis");
    await d.getByTestId("tunnel-agent-go").click();
    await d.getByText("bu adda bir ajan zaten var").waitFor();
    await d.getByLabel("Makinenin adı").fill("depo-1");
    await d.getByTestId("tunnel-agent-go").click();
    d = dialog(page, "depo-1: kurulum");
    await d.getByTestId("install-linux").waitFor();
    assert.deepEqual(posts("tunel/ajanlar").at(-1), { name: "depo-1" });
    assert.match(await d.getByTestId("install-linux").innerText(), /\/install\/abcdefghjkmnpqrs \| sh$/);
    assert.match(await d.getByTestId("install-windows").innerText(), /\.ps1'\)/);
    await d.getByRole("button", { name: "Linux ve macOS komutu" }).click();
    assert.match(await page.evaluate(() => navigator.clipboard.readText()), /^curl -fsSLk --pinnedpubkey /);
    await shot(page, "1440-light-kurulum.png");
    await d.getByRole("button", { name: "Kapat" }).first().click();
    await noteIs(page, "depo-1 eklendi");

    // ================= a new install command, the display name, the services
    await machine(page, "ev-nas").locator('[data-eylem="kur"]').click();
    d = dialog(page, "ev-nas: kurulum");
    await d.getByText("eski anahtarı, yeni kurulum bağlanınca geçersiz olur").waitFor();
    assert.equal(posts("tunel/ajanlar/ev-nas/kur").length, 1);
    await d.getByRole("button", { name: "Kapat" }).first().click();
    await machine(page, "ev-nas").locator('[data-eylem="etiket"]').click();
    d = dialog(page, "ev-nas: görünen ad");
    await d.getByLabel("Görünen ad").fill("NAS");
    await d.getByRole("button", { name: "Kaydet" }).click();
    await noteIs(page, "ev-nas artık “NAS” olarak görünüyor.");
    assert.deepEqual(posts("tunel/ajanlar/ev-nas/etiket").at(-1), { label: "NAS" });
    await machine(page, "ev-nas").locator(".col-main strong").filter({ hasText: "NAS" }).waitFor();

    await machine(page, "ofis").locator('[data-eylem="servisler"]').click();
    d = dialog(page, "Ofis bilgisayarı: servisler");
    assert.deepEqual(await d.locator(".service-list .mono").allInnerTexts(), ["tcp 127.0.0.1:22", "tcp 0.0.0.0:5432"]);
    await d.locator(".service-list li").first().getByRole("button", { name: "Tanı" }).click();
    await d.getByText("ssh · OpenSSH 9.2").waitFor();
    assert.deepEqual(posts("tunel/ajanlar/ofis/tani").at(-1), { addr: "127.0.0.1:22" });
    await d.getByRole("button", { name: "Yeniden oku" }).click();
    await d.getByText("tcp 127.0.0.1:631").waitFor();
    await shot(page, "1440-light-servisler.png");
    // "Tünel aç" fills the form with the service's machine and port.
    await d.locator(".service-list li").first().getByRole("button", { name: "Tünel aç" }).click();
    d = dialog(page, "Tünel ekle");
    assert.equal(await d.getByLabel(/^Ad( |$)/).inputValue(), "SSH");
    assert.equal(await d.getByLabel("Hedef makine").inputValue(), "ofis");
    assert.equal(await d.getByLabel("Hedef adresi").inputValue(), "127.0.0.1:22");
    await d.getByLabel("Dinleyen makine").selectOption("ev-nas");
    await d.getByLabel("Dinleme adresi").fill("2223");
    refusals.kurallar = { status: 400, body: { error: "dinleme adresi: port 1-65535 olmalı" } };
    expectedFailures = ["/api/konsol/tunel/kurallar"];
    await d.getByLabel("Dinleme adresi").fill("99999");
    await d.getByTestId("tunnel-rule-go").click();
    await d.getByText("dinleme adresi: port 1-65535 olmalı").waitFor();
    await d.getByLabel("Dinleme adresi").fill("2223");
    await d.getByTestId("tunnel-rule-go").click();
    await noteIs(page, "SSH tüneli eklendi.");
    assert.deepEqual(posts("tunel/kurallar").at(-1),
      { name: "SSH", listen_agent: "ev-nas", listen: "2223", target_agent: "ofis", target: "127.0.0.1:22", enabled: true });

    // ================= a tunnel: switched, edited, removed
    await tunnel(page, "r00000004").getByRole("switch").click();
    await noteIs(page, "Eski tüneli açıldı.");
    assert.deepEqual(posts("tunel/kurallar/r00000004").at(-1),
      { name: "Eski", listen_agent: "ofis", listen: "127.0.0.1:3389", target_agent: "ofis", target: "192.168.1.20:3389", enabled: true });
    await tunnel(page, "r00000001").locator('[data-eylem="duzenle"]').click();
    d = dialog(page, "Tüneli düzenle");
    await d.getByLabel("Hedef adresi").fill("127.0.0.1:2200");
    await d.getByTestId("tunnel-rule-go").click();
    await noteIs(page, "Ofis SSH tüneli kaydedildi.");
    assert.equal(posts("tunel/kurallar/r00000001").at(-1).target, "127.0.0.1:2200");
    await tunnel(page, "r00000002").locator('[data-eylem="kaldir"]').click();
    d = dialog(page, "“127.0.0.1:5900” tüneli kaldırılsın mı?");
    await d.getByRole("button", { name: "Tüneli kaldır" }).click();
    await noteIs(page, "127.0.0.1:5900 tüneli kaldırıldı.");
    await tunnel(page, "r00000002").waitFor({ state: "detached" });

    // ================= removing a machine takes the typed word
    await machine(page, "laptop").locator('[data-eylem="kaldir"]').click();
    d = dialog(page, "“laptop” kaldırılsın mı?");
    assert.equal(await d.getByTestId("tunnel-agent-remove").isDisabled(), true);
    await d.getByRole("textbox").fill("onayla");
    await d.getByTestId("tunnel-agent-remove").click();
    await noteIs(page, "laptop ve tünelleri kaldırıldı.");
    await machine(page, "laptop").waitFor({ state: "detached" });
    assert.deepEqual(posts("tunel/ajanlar/laptop/kaldir").at(-1), {});

    // ================= Genel's row
    await page.goto(url("#/"));
    await page.getByTestId("genel-tuneller").filter({ hasText: "2 / 2 makine çevrimiçi" }).waitFor();
    await page.getByTestId("genel-baglanti").getByRole("link", { name: "Tüneller" }).click();
    await page.waitForURL((u) => u.hash === TUNNELS);
    await page.context().close();

    // ================= the empty hub and an unreadable one
    hub = view({ ajanlar: [], kurallar: [], merkez: { ...MERKEZ, agents_registered: 0, agents_online: 0 } });
    page = await newPage();
    await openTunnels(page);
    await page.getByTestId("tunnel-empty").getByText("Henüz makine yok").waitFor();
    assert.equal(await page.getByTestId("tunnel-rules").count(), 0);
    expectedFailures = ["/api/konsol/tunel"];
    h.status["/api/konsol/tunel"] = 503;
    await page.goto(url(TUNNELS));
    await page.getByTestId("tunnel-load-error").waitFor();
    delete h.status["/api/konsol/tunel"];
    expectedFailures = [];
    await page.context().close();

    // ================= 1440, 390 and 320 in both themes
    hub = view();
    for (const colorScheme of ["light", "dark"]) {
      for (const [width, height, mobile] of [[1440, 900, false], [390, 844, true], [320, 640, true]]) {
        page = await newPage({ colorScheme, viewport: { width, height }, ...(mobile ? { isMobile: true, hasTouch: true, reducedMotion: "reduce" } : {}) });
        await openTunnels(page);
        await tunnel(page, "r00000003").waitFor();
        await noStyles(page, `${width} ${colorScheme} liste`);
        assert(await noHorizontalScroll(page), `${width} ${colorScheme} liste`);
        await shot(page, `${width}-${colorScheme}-liste.png`, true);
        await page.getByTestId("tunnel-add-rule").click();
        await dialog(page, "Tünel ekle").waitFor();
        await noStyles(page, `${width} ${colorScheme} kural`);
        await shot(page, `${width}-${colorScheme}-kural.png`);
        await page.keyboard.press("Escape");
        await machine(page, "ofis").locator('[data-eylem="kur"]').click();
        await dialog(page, "ofis: kurulum").getByTestId("install-windows").waitFor();
        assert(await noHorizontalScroll(page), `${width} ${colorScheme} kurulum`);
        await shot(page, `${width}-${colorScheme}-kurulum.png`);
        await page.context().close();
      }
    }

    assert.deepEqual(h.errors, []);
    console.log("PASS: Konsol Tüneller under the production CSP — the hub's address and counts, machines with state, last seen and " +
      "services (probe, scan, a tunnel from a service), tunnels with route and state (Çalışıyor, Hedef çevrimdışı, Hata, Kapalı), adding a " +
      "machine (name rules, a refusal, install commands with copy, no token), a new install command, the display name, removing a machine " +
      "with the typed word, adding (a refusal kept in the form), switching, editing and removing a tunnel with the exact bodies, Genel's " +
      "row and link, the empty and unreadable hub, 1440/390/320 in light and dark. Screenshots: " + h.shots);
  } finally {
    await h.stop();
  }
})().catch((err) => {
  console.error(err);
  console.error("Screenshots: " + h.shots);
  process.exit(1);
});
