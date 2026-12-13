#!/usr/bin/env python3
"""Konsol's API description (DD-259): Konsol's routes and the shape of each reply.

The root backend dispatches these routes from this table. Tests check real replies against the
shapes, and generate from them the OpenAPI description (docs/konsol-api.json) and the interface's
TypeScript types (tools/konsol-ui/src/api/sema.ts); a committed copy that differs fails the tests.

    python3 panel/master_api.py openapi > docs/konsol-api.json
    python3 panel/master_api.py ts > tools/konsol-ui/src/api/sema.ts

Outside the table the backend answers only the device check Caddy asks (/cihaz-denetle). A path
segment written {name} is a parameter whose shape is in PATH_PARAMS (the WireGuard routes name a
network and a device).
Python standard library only.
"""
import json
import re
import sys
import urllib.parse

STR = {"type": "string"}
INT = {"type": "integer"}
NUM = {"type": "number"}
BOOL = {"type": "boolean"}


def obj(props, optional=()):
    return {"type": "object", "properties": props, "required": [k for k in props if k not in optional],
            "additionalProperties": False}


def open_obj(props):
    """An object whose listed fields are all optional and which may carry others: the shell reads what
    it knows and checks it at run time."""
    return {"type": "object", "properties": props, "required": [], "additionalProperties": True}


def arr(item):
    return {"type": "array", "items": item}


def one_of(*schemas):
    return {"anyOf": list(schemas)}


def null(schema):
    return {"anyOf": [schema, {"type": "null"}]}


def enum(*values):
    return {"type": "string", "enum": list(values)}


# The tunnel hub's agent names (its ValidAgentName).
TUNEL_AJAN = {"type": "string", "pattern": "^[a-z0-9][a-z0-9-]{0,31}$"}


def ref(name):
    return {"$ref": "#/components/schemas/" + name}


SCHEMAS = {
    "Hata": obj({"error": STR}),
    "Kaynaklar": obj({
        "host": STR, "version": STR, "surum": STR, "domain": STR, "os": STR, "kernel": STR, "uptime": INT, "cores": INT,
        "read_at": INT, "sampled_at": null(INT), "cpu": null(NUM),
        "mem": obj({"total": INT, "used": INT}),
        "net": obj({"wan": STR, "wan6": STR, "iface": STR, "tailscale": STR, "tailscale6": STR}),
        "root": STR, "disk": null(obj({"total": INT, "free": INT})),
    }),
    "SaglikDurumu": enum("ok", "warn", "bad"),
    "Saglik": obj({"status": ref("SaglikDurumu"),
                   "checks": arr(obj({"id": STR, "name": STR, "status": ref("SaglikDurumu"), "detail": STR})),
                   "read_at": INT}),
    "Islem": obj({"tur": enum("guncelleme", "onarim", "yedek"), "id": STR, "ad": STR,
                  "durum": enum("calisiyor", "tamam", "hata"), "adim": STR, "bitis": null(INT)}),
    "Islemler": obj({"items": arr(ref("Islem"))}),
    "BekleyenDegisiklik": obj({"id": STR, "phase": enum("applying", "awaiting", "committed", "rollback", "stuck"),
                               "seconds": INT, "attempts": INT, "error": STR, "retry_in": INT,
                               "domain": obj({"old": STR, "new": STR}),
                               "wireguard": obj({"eylem": ref("WireGuardEylemi"), "iface": null(STR)})},
                              optional=("attempts", "error", "retry_in", "domain", "wireguard")),
    "Bekleyen": obj({"bekleyen": null(ref("BekleyenDegisiklik"))}),
    "Kapat": obj({"neden": enum("sure")}),
    "OnarimAdimi": obj({"id": STR, "ad": STR, "durum": enum("ok", "onarildi", "sorun", "hata", "atlandi", "calisiyor"),
                        "detay": STR}),
    "Onarim": obj({"calisiyor": BOOL, "kurulu": BOOL,
                   "rapor": null(obj({"durum": enum("calisiyor", "tamam", "hata"), "kip": enum("onar", "denetle"), "kaynak": STR,
                                      "baslangic": INT, "bitis": null(INT), "adimlar": arr(ref("OnarimAdimi")), "yarida": BOOL},
                                     optional=("yarida",)))}),
    "OnarimIstegi": obj({"kip": enum("onar", "denetle")}, optional=("kip",)),
    "OnarimBasladi": obj({"kip": STR}),
    "GuncellemeIsi": obj({"durum": enum("yok", "calisiyor", "tamam", "hata"), "hedef": STR, "mesaj": STR,
                          "bitis": null(INT), "asama": STR}),
    "Guncelleme": obj({"kurulu": STR, "kurulu_surum": STR, "son": null(STR), "son_surum": null(STR), "commit": null(STR),
                       "yeni": BOOL, "denetlendi": null(INT), "hata": STR, "is": ref("GuncellemeIsi")}),
    # DD-265: the settings transaction's dry run, and its writes declared in the table.
    "DnsKaydi": obj({"name": STR, "target": STR, "enabled": BOOL}),
    "DnsTaslagi": obj({"records": arr(ref("DnsKaydi")), "forward": BOOL, "servers": arr(STR)}),
    # The settings transaction's requests, each a closed shape: the DNS records, the local domain, a WireGuard action.
    "AyarDns": obj({"revision": STR, "dns": ref("DnsTaslagi")}),
    "AyarAlanAdi": obj({"revision": STR, "domain": STR}),
    "AyarWireGuard": obj({"revision": STR, "wireguard": ref("WireGuardIstegi")}),
    "AyarIstegi": one_of(ref("AyarDns"), ref("AyarAlanAdi"), ref("AyarWireGuard")),
    "PlanDegisikligi": obj({"alan": enum("dns", "alan-adi", "wireguard"),
                            "islem": enum("ekle", "kaldir", "degistir", "ac", "kapat"), "nesne": STR,
                            "once": null(STR), "sonra": null(STR)}),
    "PlanUyarisi": obj({"seviye": enum("info", "warn", "bad"), "metin": STR}),
    "AyarPlani": obj({"revizyon": STR, "onay_sn": INT, "degisiklikler": arr(ref("PlanDegisikligi")), "etkiler": arr(STR),
                      "uyarilar": arr(ref("PlanUyarisi")), "uygulanabilir": BOOL}),
    "AyarSonucu": obj({"pending": null(ref("BekleyenDegisiklik")), "committed": BOOL}, optional=("committed",)),
    "IslemKimligi": open_obj({"id": STR, "confirm": STR}),
    "Tamam": open_obj({"ok": BOOL}),
    # DD-306: the backup (Sistem → Yedek): taking it and downloading it; restoring stays on the terminal.
    "YedekDosyasi": obj({"ad": STR, "boyut": INT, "tarih": INT, "sha256": STR}),
    "YedekIsi": obj({"durum": enum("calisiyor", "tamam", "hata"), "adim": STR, "mesaj": STR, "baslangic": INT,
                     "bitis": null(INT), "dosya": STR}),
    "Yedek": obj({"kurulu": BOOL, "calisiyor": BOOL, "is": null(ref("YedekIsi")), "dosyalar": arr(ref("YedekDosyasi")),
                  "tut": INT}),
    "YedekIstegi": obj({"parola": STR}),
    # DD-305: the public name (Bağlantı → Genel ad).
    "GenelAd": obj({"ad": STR, "wan": STR, "cozum": arr(STR), "dogru": BOOL}),
    "GenelAdSonucu": obj({"ad": STR, "wan": STR, "cozum": arr(STR), "dogru": BOOL, "degisti": BOOL, "profiller": INT}),
    "GenelAdIstegi": obj({"ad": STR}),
    # DD-295: the download service (qBittorrent).
    "Indirme": obj({"adres": STR, "durum": STR, "imaj": STR, "kanal": STR,
                    "torrent": obj({"acik": BOOL, "port": INT}), "guncelleniyor": BOOL,
                    # kullanim: the service's use while it runs (CPU from two reads of its cgroup; the speeds and session
                    # totals are qBittorrent's own, None when its interface does not answer).
                    "kullanim": null(obj({"islemci": null(NUM), "bellek": INT, "alinan": null(INT), "gonderilen": null(INT),
                                          "indirme_hizi": null(INT), "yukleme_hizi": null(INT)})),
                    "guncelleme": null(obj({"durum": enum("calisiyor", "tamam", "hata"), "mesaj": STR, "bitis": null(INT)}))}),
    "IndirmeEylemi": obj({"eylem": enum("baslat", "durdur", "yeniden-baslat", "torrent-ac", "torrent-kapat")}),
    "IndirmeImaji": obj({"durum": enum("guncel", "yeni", "denetlenemedi"), "hata": STR}),
    # DD-301: the Git server (Gitea). depolar: the repositories on disk, None when they cannot be read.
    "Git": obj({"adres": STR, "durum": STR, "imaj": STR, "surum": STR, "depolar": null(INT)}),
    "GitEylemi": obj({"eylem": enum("baslat", "durdur", "yeniden-baslat")}),
    # adlar: the managed names (the base's and the built-ins'), read-only.
    "Adlar": obj({
        "revizyon": STR, "alan": STR,
        "adlar": arr(obj({"ad": STR, "aile": null(INT), "hedef": STR, "kaynak": STR})),
        "kayitlar": arr(ref("DnsKaydi")), "yonlendirme": BOOL, "sunucular": arr(STR), "hatalar": arr(STR),
    }),
    # DD-266: Sistem.
    "Bos": obj({}),
    "YenidenBaslatma": obj({"sure": INT}),
    "GuncellemeIstegi": obj({"surum": STR, "commit": STR}),
    "GuncellemeBasladi": obj({"surum": STR}),
    # Dosyalar → Paylaşımlar: the share manager's own view and requests (one policy per folder, Tailscale only).
    "Paylasim": obj({"id": STR, "path": STR, "name": STR, "username": STR, "created": null(NUM), "changed": null(NUM),
                     "type": STR, "available": BOOL, "enabled": BOOL, "permission": enum("ro", "rw"),
                     "expires": null(NUM), "expired": BOOL, "active": BOOL, "reason": STR, "url": STR}),
    "Paylasimlar": obj({"host": STR, "items": arr(ref("Paylasim")), "max": INT, "limits": open_obj({})}),
    # The manager checks a save itself (allowed fields, acknowledgements); the table keeps it open.
    "PaylasimKaydi": open_obj({"id": STR, "path": STR, "username": STR, "password": STR, "enabled": BOOL,
                               "permission": enum("ro", "rw"), "days": INT, "ack_write": BOOL}),
    "PaylasimKimligi": obj({"id": STR}),
    # DD-267: which server folder a folder share uses (Dosyalar → Depolama), joined with the files backend's folders.
    "Depolama": obj({"read_at": INT, "kok": STR,
                     "kullananlar": arr(obj({"yol": STR, "id": STR, "ad": STR, "tur": enum("paylasim"),
                                             "hedef": STR, "yazilabilir": BOOL})),
                     "hatalar": arr(STR)}),
    # DD-271: WireGuard, a built-in (DD-133, DD-136, DD-137, DD-143, DD-229). Every change goes through master-wg.
    "WireGuardCihazi": obj({
        "name": STR, "ipv4": STR, "ipv6": STR, "handshake": INT, "rx": INT, "tx": INT, "profile": BOOL, "dns": STR,
        "provider": STR, "keepalive": INT, "mtu": INT, "enabled": BOOL, "online": BOOL, "active_at": null(INT),
    }),
    # revision guards the network's settings (a stale one is refused with 409).
    "WireGuardAgi": obj({
        "iface": STR, "port": INT, "server4": STR, "subnet4": STR, "server6": STR, "subnet6": STR, "dns": STR, "label": STR,
        "active": BOOL, "count": INT, "revision": STR, "peers": arr(ref("WireGuardCihazi")),
    }),
    # kurulu: master-wg works; durduruldu: WireGuard is stopped as a whole; max: how many networks there may be;
    # reserved: UDP ports a new network may not take; defaults.port: the UDP port offered for a new network
    # (WG_PORT_DEFAULT for the first, then the first free one from WG_PORT_NEXT; 0 when none is free);
    # revizyon: the settings revision a planned action sends (DD-275; "" when it cannot be read, and such a
    # request is refused).
    "WireGuard": obj({
        "kurulu": BOOL, "durduruldu": BOOL, "endpoint": STR, "max": INT, "reserved": arr(INT),
        "defaults": obj({"dns": STR, "keepalive": INT, "mtu": INT, "port": INT}),
        "now": INT, "active_window": INT, "networks": arr(ref("WireGuardAgi")), "revizyon": STR,
    }),
    # DD-275: the settings transaction's WireGuard section (AyarIstegi.wireguard): start or stop WireGuard,
    # add (ag), remove, open or close a network (iface) or regenerate its key. Removing and regenerating
    # need the typed word (onay) before they apply; an opening waits for the 60 s confirmation.
    "WireGuardEylemi": enum("baslat", "durdur", "ag-ekle", "ag-kaldir", "ag-ac", "ag-kapat", "yeniden-uret"),
    "WireGuardAgIstegi": obj({"port": INT, "dns": STR, "label": STR}, optional=("label",)),
    "WireGuardIstegi": obj({"eylem": ref("WireGuardEylemi"), "iface": STR, "ag": ref("WireGuardAgIstegi"), "onay": STR},
                           optional=("iface", "ag", "onay")),
    "WireGuardAgAyari": obj({"dns": STR, "revision": STR, "label": STR}, optional=("label",)),
    "WireGuardAgAyarSonucu": obj({"iface": STR, "dns": STR, "label": STR}, optional=("label",)),
    "WireGuardCihazIstegi": obj({"name": STR, "dns": STR, "keepalive": INT, "mtu": INT}),
    "WireGuardCihazEklendi": obj({"name": STR, "ipv4": STR}),
    "WireGuardDns": obj({"dns": STR}),
    "WireGuardKeepalive": obj({"keepalive": INT}),
    "Acik": obj({"on": BOOL}),
    # DD-299: Tüneller, the tunnel hub's management API passed through (its own field names). An agent
    # is a machine running Transmitter's agent; a rule (kural) is a tunnel from listen_agent:listen to
    # target_agent:target.
    "TunelMerkezi": obj({"version": STR, "hub_url": STR, "fingerprint": STR, "started_at": STR,
                         "dist_available": BOOL, "agents_registered": INT, "agents_online": INT,
                         # DD-301: the built-in target name for this server and the only addresses it reaches.
                         "server_agent": STR, "server_targets": arr(STR)}),
    "TunelServisi": obj({"proto": STR, "addr": STR, "process": STR, "container": STR, "kind": STR, "label": STR,
                         "probed": BOOL}, optional=("process", "container", "kind", "label", "probed")),
    "TunelAjani": obj({"name": STR, "label": STR, "online": BOOL, "os": STR, "version": STR,
                       "connected_at": STR, "last_seen": STR, "services": arr(ref("TunelServisi")),
                       "rule_errors": {"type": "object", "properties": {}, "additionalProperties": STR}, "via": STR, "scanned_at": STR},
                      optional=("label", "os", "version", "connected_at", "last_seen", "via", "scanned_at")),
    "TunelKurali": obj({"id": STR, "name": STR, "listen_agent": STR, "listen": STR, "target_agent": STR,
                        "target": STR, "enabled": BOOL}, optional=("name",)),
    "TunelKuralGorunumu": obj({"id": STR, "name": STR, "listen_agent": STR, "listen": STR, "target_agent": STR,
                               "target": STR, "enabled": BOOL, "listen_online": BOOL, "target_online": BOOL,
                               "error": STR}, optional=("name", "error")),
    "Tunel": obj({"merkez": ref("TunelMerkezi"), "ajanlar": arr(ref("TunelAjani")),
                  "kurallar": arr(ref("TunelKuralGorunumu"))}),
    # A new or reinstalled agent: the install commands with their one-time code (15 minutes); the
    # agent's token stays on the server.
    "TunelKurulum": obj({"name": STR, "hub_url": STR, "fingerprint": STR,
                         "install": obj({"code": STR, "expires_at": STR, "linux": STR, "windows": STR})}),
    "TunelAjanIstegi": obj({"name": TUNEL_AJAN}),
    "TunelEtiket": obj({"label": STR}),
    "TunelTanimaIstegi": obj({"addr": STR}),
    "TunelTanima": obj({"addr": STR, "kind": STR, "detail": STR}),
    "TunelKuralIstegi": obj({"name": STR, "listen_agent": TUNEL_AJAN, "listen": STR, "target_agent": TUNEL_AJAN, "target": STR,
                             "enabled": BOOL}),
}

# Path parameters ({name} segments); a segment is percent-decoded before its shape is checked.
PATH_PARAMS = {
    "iface": {"type": "string", "pattern": "^wg[0-9]$"},
    "name": {"type": "string", "pattern": "^[A-Za-z0-9][A-Za-z0-9._-]{0,31}$"},
    "kural": {"type": "string", "pattern": "^r[0-9a-f]{8}$"},
    "yedek": {"type": "string", "pattern": "^obhut-yedek-[0-9]{8}-[0-9]{4}-[0-9A-Za-z.]{1,20}\\.tar\\.zst\\.gpg$"},
}
JSON = "application/json"


class Route:
    """content: the reply's media type; anything but JSON (a log, a device profile, a QR code) is sent as
    it is, its schema a string. params: the path's {name} segments, in order."""

    def __init__(self, method, path, name, summary, reply=None, events=None, request=None, query=None, status=200,
                 content=JSON):
        self.method, self.path, self.name, self.summary = method, path, name, summary
        self.reply, self.events, self.request, self.query, self.status = reply, events, request, query or {}, status
        self.content = content
        self.segments = path.split("/")
        self.params = [seg[1:-1] for seg in self.segments if seg.startswith("{") and seg.endswith("}")]


ROUTES = (
    Route("GET", "/api/konsol/olaylar", "olaylar",
          "Canlı olaylar (Server-Sent Events): değişen konu yeniden gönderilir, 15 sn'de bir yaşam satırı, "
          "yaklaşık 10 dakikada bir akış biter ve sayfa yeniden bağlanır",
          events={"kaynaklar": ref("Kaynaklar"), "saglik": ref("Saglik"), "islemler": ref("Islemler"),
                  "bekleyen": ref("Bekleyen"), "kapat": ref("Kapat")}),
    Route("GET", "/api/konsol/kaynaklar", "kaynaklar", "Sunucunun kaynakları", ref("Kaynaklar")),
    Route("GET", "/api/konsol/saglik", "saglik", "Sağlık kartı (30 sn önbellekli)", ref("Saglik")),
    Route("GET", "/api/konsol/etkinlik", "etkinlik", "Süren ve yeni biten işlemler (olay akışı yokken)", ref("Islemler")),
    Route("GET", "/api/konsol/bekleyen", "bekleyen", "Onay ya da geri alma bekleyen ayar değişikliği", ref("Bekleyen")),
    Route("GET", "/api/konsol/onarim", "onarim", "Son denetim ve onarım raporu (DD-239)", ref("Onarim")),
    Route("POST", "/api/konsol/onarim", "onarim_baslat", "Denetimi ya da onarımı başlatır; yalnız Tailscale'den",
          ref("OnarimBasladi"), request=ref("OnarimIstegi"), status=202),
    Route("GET", "/api/konsol/guncelleme", "guncelleme",
          "Kurulu ve GitHub'daki son sürüm (DD-233); ?yenile yeniden sorar", ref("Guncelleme")),
    # DD-265: the settings transaction (DD-156) with its dry run.
    Route("POST", "/api/konsol/ayarlar/plan", "ayarlar_plan",
          "Bir ayar değişikliğinin planı: ne değişir, ne yeniden başlar, süreli onay ister mi; hiçbir şey değişmez",
          ref("AyarPlani"), request=ref("AyarIstegi")),
    Route("POST", "/api/konsol/ayarlar/uygula", "ayarlar_uygula",
          "Ayar değişikliğini uygular; erişimi açan WireGuard işlemi 60 sn, alan adı 300 sn içinde onay bekler, "
          "DNS kayıtları ve yalnız kapatan işlem hemen kalıcı olur; sayfa eskiyse 409", ref("AyarSonucu"),
          request=ref("AyarIstegi")),
    Route("POST", "/api/konsol/ayarlar/onayla", "ayarlar_onayla", "Bekleyen değişikliği kalıcılaştırır; yalnız Tailscale'den",
          ref("Tamam"), request=ref("IslemKimligi")),
    Route("POST", "/api/konsol/ayarlar/geri-al", "ayarlar_geri_al", "Bekleyen değişikliği geri alır", ref("Tamam"),
          request=ref("IslemKimligi")),
    Route("POST", "/api/konsol/ayarlar/birak", "ayarlar_birak",
          "Geri alınamayan değişikliği bırakır (onayla yazılarak)", ref("Tamam"), request=ref("IslemKimligi")),
    Route("GET", "/api/konsol/adlar", "adlar", "Yerel DNS adları, kayıtlar ve dış ad yönlendirmesi", ref("Adlar")),
    # DD-266: the Sistem routes.
    Route("POST", "/api/konsol/guncelleme", "guncelleme_baslat",
          "Güncellemeyi başlatır (DD-233); yalnız Tailscale'den", ref("GuncellemeBasladi"), request=ref("GuncellemeIstegi"),
          status=202),
    Route("POST", "/api/konsol/yeniden-baslat", "yeniden_baslat", "Sunucuyu yeniden başlatır (DD-246); yalnız Tailscale'den",
          ref("YenidenBaslatma"), request=ref("Bos"), status=202),
    Route("GET", "/api/konsol/onarim/gunluk", "onarim_gunlugu", "Denetim ve onarım günlüğü (72s ya da 7g, düz metin)",
          STR, query={"sure": STR}, content="text/plain"),
    # DD-306: Sistem → Yedek.
    Route("GET", "/api/konsol/yedek", "yedek", "Sunucudaki yedekler ve son yedek işi", ref("Yedek")),
    Route("POST", "/api/konsol/yedek", "yedek_al",
          "Yedek alır (parolayla şifreli; Git sunucusu verisi okunurken durur)", ref("Tamam"), request=ref("YedekIstegi"),
          status=202),
    Route("GET", "/api/konsol/yedek/dosya/{yedek}", "yedek_dosya",
          "Yedeği indirir (bağlantıyla açılır: X-Konsol istemez, yalnız aynı kökenden)", STR,
          content="application/octet-stream"),
    # DD-295: İndirme.
    Route("GET", "/api/konsol/indirme", "indirme", "İndirme servisi: durumu, adresi, imajı, torrent portu, kullanımı", ref("Indirme")),
    Route("POST", "/api/konsol/indirme/eylem", "indirme_eylem",
          "Servisi başlatır, durdurur, yeniden başlatır; torrent portunu internete açar ya da kapatır", ref("Tamam"),
          request=ref("IndirmeEylemi")),
    Route("GET", "/api/konsol/indirme/imaj", "indirme_imaj",
          "İmajın kanalında yeni yapı var mı (DD-214; yalnız tanım okunur, katman indirilmez)", ref("IndirmeImaji")),
    Route("POST", "/api/konsol/indirme/imaj", "indirme_imaj_guncelle",
          "İmajı kanalındaki yapıya günceller ve servisi yeniden başlatır", ref("Tamam"), request=ref("Bos"), status=202),
    Route("GET", "/api/konsol/indirme/gunluk", "indirme_gunlugu", "Servisin son günlük satırları (düz metin)",
          STR, content="text/plain"),
    # DD-301: Git.
    Route("GET", "/api/konsol/git", "git", "Git sunucusu: durumu, adresi, sürümü, depo sayısı", ref("Git")),
    Route("POST", "/api/konsol/git/eylem", "git_eylem", "Git sunucusunu başlatır, durdurur ya da yeniden başlatır",
          ref("Tamam"), request=ref("GitEylemi")),
    # DD-267 (phase 4b): Dosyalar's shares and storage.
    Route("GET", "/api/konsol/paylasim", "paylasimlar", "Klasör paylaşımları (WebDAV, yalnız Tailscale)",
          ref("Paylasimlar")),
    Route("POST", "/api/konsol/paylasim/kaydet", "paylasim_kaydet",
          "Bir klasör paylaşımını oluşturur ya da değiştirir; WebDAV yeniden başlar", ref("Paylasimlar"),
          request=ref("PaylasimKaydi")),
    Route("POST", "/api/konsol/paylasim/kaldir", "paylasim_kaldir", "Bir klasör paylaşımını kaldırır", ref("Paylasimlar"),
          request=ref("PaylasimKimligi")),
    Route("GET", "/api/konsol/depolama", "depolama", "Sunucu klasörlerini kullanan paylaşımlar", ref("Depolama")),
    # DD-271: WireGuard (Konsol's WireGuard section, DD-291); every change through master-wg, the audit line wireguard-<verb>.
    # DD-275: starting, stopping, adding, removing, opening, closing and regenerating a network are settings
    # actions (ayarlar/plan, ayarlar/uygula with "wireguard"); devices and a network's DNS and name stay here.
    Route("GET", "/api/konsol/wireguard/state", "wireguard",
          "WireGuard: ağlar ve cihazları, yeni ağın varsayılanları, durdurulmuş mu", ref("WireGuard")),
    Route("POST", "/api/konsol/wireguard/nets/{iface}/peers", "wireguard_cihaz_ekle", "Ağa yeni cihaz ekler",
          ref("WireGuardCihazEklendi"), request=ref("WireGuardCihazIstegi"), status=201),
    Route("POST", "/api/konsol/wireguard/nets/{iface}/ayarlar", "wireguard_ag_ayarlar",
          "Ağın varsayılan DNS'i ve adı; revizyon eskiyse 409", ref("WireGuardAgAyarSonucu"), request=ref("WireGuardAgAyari")),
    Route("POST", "/api/konsol/wireguard/nets/{iface}/peers/{name}/remove", "wireguard_cihaz_kaldir", "Cihazı siler",
          ref("Tamam"), request=ref("Bos")),
    Route("POST", "/api/konsol/wireguard/nets/{iface}/peers/{name}/dns", "wireguard_cihaz_dns",
          "Cihaz profilindeki DNS; anahtarlar aynı kalır", ref("Tamam"), request=ref("WireGuardDns")),
    Route("POST", "/api/konsol/wireguard/nets/{iface}/peers/{name}/keepalive", "wireguard_cihaz_keepalive",
          "Cihaz profilindeki canlı tutma süresi (0 = kapalı)", ref("Tamam"), request=ref("WireGuardKeepalive")),
    Route("POST", "/api/konsol/wireguard/nets/{iface}/peers/{name}/durum", "wireguard_cihaz_durum",
          "Cihazı ağdan düşürür ya da geri koyar", ref("Tamam"), request=ref("Acik")),
    Route("GET", "/api/konsol/wireguard/nets/{iface}/peers/{name}/profile", "wireguard_profil",
          "Cihaz profili (indirme; gizli anahtarı taşır, yalnız açıkça istenince)", STR, content="text/plain"),
    Route("GET", "/api/konsol/wireguard/nets/{iface}/peers/{name}/qr.png", "wireguard_qr",
          "Cihaz profilinin QR kodu (PNG indirme; gizli anahtarı taşır, yalnız açıkça istenince)", STR, content="image/png"),
    # DD-305: Genel ad (Bağlantı): the name tunnel agents and WireGuard devices dial; "" removes it.
    Route("GET", "/api/konsol/genel-ad", "genel_ad", "Genel ad: kayıtlı ad, sunucunun genel IPv4'ü ve adın DNS'te gösterdiği adresler",
          ref("GenelAd")),
    Route("POST", "/api/konsol/genel-ad", "genel_ad_degistir",
          "Genel adı değiştirir ya da kaldırır (tünel merkezi yeniden başlar, WireGuard profilleri güncellenir)",
          ref("GenelAdSonucu"), request=ref("GenelAdIstegi")),
    # DD-299: Tüneller (Bağlantı); every change is the tunnel hub's, the audit line tunel-<verb>.
    Route("GET", "/api/konsol/tunel", "tunel", "Tünel merkezi: makineler (ajanlar) ve tüneller (kurallar)", ref("Tunel")),
    Route("POST", "/api/konsol/tunel/ajanlar", "tunel_ajan_ekle",
          "Yeni makine: kurulum komutları (15 dakikalık tek kullanımlık kodla)", ref("TunelKurulum"),
          request=ref("TunelAjanIstegi"), status=201),
    Route("POST", "/api/konsol/tunel/ajanlar/{name}/kur", "tunel_ajan_kur",
          "Makineyi yeniden kurar: yeni kod ve anahtar; eski anahtar yenisi bağlanınca geçersizleşir",
          ref("TunelKurulum"), request=ref("Bos"), status=201),
    Route("POST", "/api/konsol/tunel/ajanlar/{name}/kaldir", "tunel_ajan_kaldir",
          "Makineyi ve ona bağlı tünelleri siler", ref("Tamam"), request=ref("Bos")),
    Route("POST", "/api/konsol/tunel/ajanlar/{name}/etiket", "tunel_ajan_etiket",
          "Makinenin görünen adı (boş: kaldırır)", ref("Tamam"), request=ref("TunelEtiket")),
    Route("POST", "/api/konsol/tunel/ajanlar/{name}/tara", "tunel_ajan_tara",
          "Makinedeki dinleyen servisleri yeniden okur", ref("TunelAjani"), request=ref("Bos")),
    Route("POST", "/api/konsol/tunel/ajanlar/{name}/tani", "tunel_ajan_tani",
          "Makinedeki bir portun ne olduğunu sorar", ref("TunelTanima"), request=ref("TunelTanimaIstegi")),
    Route("POST", "/api/konsol/tunel/kurallar", "tunel_kural_ekle", "Yeni tünel", ref("TunelKurali"),
          request=ref("TunelKuralIstegi"), status=201),
    Route("POST", "/api/konsol/tunel/kurallar/{kural}", "tunel_kural_degistir",
          "Tüneli değiştirir, açar ya da kapatır", ref("TunelKurali"), request=ref("TunelKuralIstegi")),
    Route("POST", "/api/konsol/tunel/kurallar/{kural}/kaldir", "tunel_kural_kaldir", "Tüneli siler", ref("Tamam"),
          request=ref("Bos")),
)


def match(method, path):
    """(route, path parameters) for a request path, or (None, None). A parameter that does not have its
    shape matches nothing."""
    segments = path.split("/")
    for route in ROUTES:
        if route.method != method or len(route.segments) != len(segments):
            continue
        params = {}
        for want, got in zip(route.segments, segments):
            if want.startswith("{") and want.endswith("}"):
                value = urllib.parse.unquote(got)
                try:
                    check(PATH_PARAMS[want[1:-1]], value)
                except SchemaError:
                    break
                params[want[1:-1]] = value
            elif want != got:
                break
        else:
            return route, params
    return None, None


# -- validation (request bodies, path parameters and tests)
class SchemaError(ValueError):
    pass


def check(schema, value, path="$"):
    """Raises SchemaError when value does not have the shape; a subset of JSON Schema 2020-12."""
    if "$ref" in schema:
        return check(SCHEMAS[schema["$ref"].rsplit("/", 1)[1]], value, path)
    if "anyOf" in schema:
        errors = []
        for option in schema["anyOf"]:
            try:
                return check(option, value, path)
            except SchemaError as err:
                errors.append(str(err))
        raise SchemaError("; ".join(errors))
    kind = schema["type"]
    ok = {"null": value is None, "string": isinstance(value, str), "boolean": isinstance(value, bool),
          "integer": isinstance(value, int) and not isinstance(value, bool),
          "number": isinstance(value, (int, float)) and not isinstance(value, bool),
          "array": isinstance(value, list), "object": isinstance(value, dict)}[kind]
    if not ok:
        raise SchemaError("%s: %s bekleniyordu, %s geldi" % (path, kind, type(value).__name__))
    if "enum" in schema and value not in schema["enum"]:
        raise SchemaError("%s: %r izinli değerlerden değil" % (path, value))
    if "pattern" in schema and not re.fullmatch(schema["pattern"], value):
        raise SchemaError("%s: biçimi geçersiz" % path)
    if kind == "array":
        for i, item in enumerate(value):
            check(schema["items"], item, "%s[%d]" % (path, i))
    if kind == "object":
        props = schema.get("properties", {})
        extra = schema.get("additionalProperties")
        for key in schema.get("required", []):
            if key not in value:
                raise SchemaError("%s: %s eksik" % (path, key))
        for key, item in value.items():
            if key in props:
                check(props[key], item, "%s.%s" % (path, key))
            elif extra is False:
                raise SchemaError("%s: bilinmeyen alan %s" % (path, key))
            elif isinstance(extra, dict):
                check(extra, item, "%s.%s" % (path, key))


# -- generated descriptions
def openapi():
    paths = {}
    for route in ROUTES:
        if route.events:
            content = {"text/event-stream": {"schema": STR}}
        elif route.content == JSON:
            content = {JSON: {"schema": route.reply}}
        else:
            content = {route.content: {"schema": STR if route.content.startswith("text/") else {}}}
        responses = {str(route.status): {"description": "Başarılı", "content": content},
                     "403": {"description": "Host, köken ya da X-Konsol denetimi",
                             "content": {"application/json": {"schema": ref("Hata")}}}}
        if route.events:
            responses["503"] = {"description": "Bu kanaldaki akış sınırı dolu; sayfa yenilemeye geçer",
                                "content": {"application/json": {"schema": ref("Hata")}}}
        op = {"operationId": route.name, "summary": route.summary,
              "parameters": [{"name": "X-Konsol", "in": "header", "required": True, "schema": enum("1")}]
              + [{"name": key, "in": "path", "required": True, "schema": PATH_PARAMS[key]} for key in route.params]
              + [{"name": key, "in": "query", "required": False, "schema": schema} for key, schema in route.query.items()],
              "responses": responses}
        if route.request:
            op["requestBody"] = {"required": True, "content": {"application/json": {"schema": route.request}}}
            responses["400"] = {"description": "İstek biçimi geçersiz", "content": {"application/json": {"schema": ref("Hata")}}}
        if route.events:
            op["x-olaylar"] = dict(route.events)
        paths.setdefault(route.path, {})[route.method.lower()] = op
    return {"openapi": "3.1.0",
            "info": {"title": "Konsol API", "version": "1",
                     "description": "Konsol'un root arka ucu; yalnız Caddy'nin cihaz denetiminin arkasından (DD-180)."},
            "paths": paths, "components": {"schemas": SCHEMAS}}


def ts_type(schema, indent=""):
    if "$ref" in schema:
        return schema["$ref"].rsplit("/", 1)[1]
    if "anyOf" in schema:
        return " | ".join(ts_type(option, indent) for option in schema["anyOf"])
    kind = schema["type"]
    if "enum" in schema:
        return " | ".join(json.dumps(v, ensure_ascii=False) for v in schema["enum"])
    if kind == "array":
        inner = ts_type(schema["items"], indent)
        return "(%s)[]" % inner if " | " in inner else inner + "[]"
    if kind == "object":
        return ts_object(schema, indent)
    return {"string": "string", "integer": "number", "number": "number", "boolean": "boolean", "null": "null"}[kind]


def ts_object(schema, indent):
    inner = indent + "  "
    lines = ["{"]
    required = set(schema.get("required", []))
    for key, prop in schema["properties"].items():
        lines.append("%s%s%s: %s;" % (inner, key, "" if key in required else "?", ts_type(prop, inner)))
    extra = schema.get("additionalProperties")
    if extra is True:
        lines.append("%s[key: string]: unknown;" % inner)
    elif isinstance(extra, dict):
        lines.append("%s[key: string]: %s;" % (inner, ts_type(extra, inner)))
    lines.append(indent + "}")
    return "\n".join(lines)


def typescript():
    out = ["// Generated by Data/panel/master_api.py (DD-259); do not edit.",
           "// python3 panel/master_api.py ts > tools/konsol-ui/src/api/sema.ts", ""]
    for name, schema in SCHEMAS.items():
        if schema.get("type") == "object" and "enum" not in schema:
            out.append("export interface %s %s" % (name, ts_object(schema, "")))
        else:
            out.append("export type %s = %s;" % (name, ts_type(schema)))
        out.append("")
    events = [r for r in ROUTES if r.events]
    for route in events:
        out.append("export interface Olaylar {")
        for event, schema in route.events.items():
            out.append("  %s: %s;" % (event, ts_type(schema)))
        out.append("}")
        out.append("")
    out.append("export const YOLLAR = {")
    for route in ROUTES:
        out.append("  %s: %s," % (route.name, json.dumps(route.path)))
    out.append("} as const;")
    return "\n".join(out) + "\n"


def main():
    if sys.argv[1:] == ["openapi"]:
        sys.stdout.write(json.dumps(openapi(), ensure_ascii=False, indent=2) + "\n")
    elif sys.argv[1:] == ["ts"]:
        sys.stdout.write(typescript())
    else:
        sys.stderr.write("kullanım: master_api.py openapi|ts\n")
        sys.exit(2)


if __name__ == "__main__":
    main()
