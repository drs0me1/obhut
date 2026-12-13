#!/usr/bin/env python3
"""obhut (DD-268): the server's state and its recovery over SSH, as root.

It speaks to Konsol's root backend over its own Unix socket (the same routes the interface uses,
DD-259; the socket's caller is "yerel", DD-180) and to master-onar for checks and repairs (it works
while the backend is down). When the backend does not answer, `durum` reads the units from systemd and
says how to repair.

    sudo obhut durum [--json]
    sudo obhut denetle | onar
    sudo obhut guncelle [--evet]
    sudo obhut indirme durum | baslat | durdur | yeniden-baslat | torrent-ac | torrent-kapat
    sudo obhut geri-al
    sudo obhut genel-ad [AD | --kaldir]
    sudo obhut yedek | geri-yukle DOSYA | yedek-denetle

Python standard library only; operator text is Turkish.
"""
import argparse
import contextlib
import fcntl
import getpass
import http.client
import json
import os
import re
import shlex
import socket
import subprocess
import sys
import tempfile
import time

STATE = "/etc/master-stack/state.env"
SBIN = os.path.dirname(os.path.realpath(__file__))
UNITS = ("tailscaled", "caddy", "dnsmasq", "master-panel", "master-files-panel", "master-paylasim", "master-tunel")


class ObhutError(Exception):
    """A refusal or a failure the operator reads; the exit status is 1."""


def read_env(path):
    env = {}
    try:
        with open(path, encoding="utf-8") as fh:
            for line in fh:
                key, sep, value = line.strip().partition("=")
                if sep and key and not key.startswith("#"):
                    try:
                        parts = shlex.split(value)
                    except ValueError:
                        continue
                    env[key] = parts[0] if parts else ""
    except OSError as err:
        raise ObhutError("Kurulum kaydı okunamadı (%s): %s" % (path, err.strerror or err)) from err
    return env


class Socket(http.client.HTTPConnection):
    def __init__(self, path, timeout):
        super().__init__("localhost", timeout=timeout)
        self.socket_path = path

    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        self.sock.settimeout(self.timeout)
        self.sock.connect(self.socket_path)


class Konsol:
    """Konsol's root backend over its socket: JSON in and out, the backend's own message on a refusal."""

    def __init__(self, env, timeout=30):
        self.path = env.get("PANEL_SOCKET") or "/run/master-panel/api.sock"
        self.host = "panel.%s" % env.get("LOCAL_DOMAIN", "")
        self.timeout = timeout

    def call(self, method, route, data=None):
        conn = Socket(self.path, self.timeout)
        headers = {"Host": self.host, "X-Konsol": "1", "Connection": "close"}
        body = None
        if data is not None:
            body = json.dumps(data).encode("utf-8")
            headers["Content-Type"] = "application/json"
        try:
            conn.request(method, route, body=body, headers=headers)
            res = conn.getresponse()
            raw = res.read()
        except (OSError, http.client.HTTPException) as err:
            raise ObhutError("Konsol'un arka ucuna ulaşılamadı (%s): %s" % (self.path, err)) from err
        finally:
            conn.close()
        try:
            answer = json.loads(raw.decode("utf-8")) if raw else None
        except (ValueError, UnicodeDecodeError):
            answer = None
        if res.status >= 400:
            message = answer.get("error") if isinstance(answer, dict) else ""
            raise ObhutError(message or "Konsol isteği reddetti (HTTP %d)." % res.status)
        return answer

    def get(self, route):
        return self.call("GET", route)

    def post(self, route, data):
        return self.call("POST", route, data)


def run_tool(name, *args):
    """A root tool beside this one (master-onar); its output goes straight to the terminal."""
    path = os.path.join(SBIN, name)
    if not os.access(path, os.X_OK):
        raise ObhutError("%s bulunamadı; kurulumu yeniden çalıştırın." % path)
    return subprocess.call([path, *args])


def unit_states():
    states = {}
    for unit in UNITS:
        try:
            out = subprocess.run(["systemctl", "is-active", unit + ".service"], capture_output=True, text=True, timeout=10).stdout
        except (OSError, subprocess.SubprocessError):
            out = ""
        states[unit] = out.strip() or "bilinmiyor"
    return states


def show(data, as_json, lines):
    if as_json:
        print(json.dumps(data, ensure_ascii=False, indent=2))
    else:
        for line in lines:
            print(line)


# -- commands
def cmd_durum(konsol, args):
    try:
        res = konsol.get("/api/konsol/kaynaklar")
        health = konsol.get("/api/konsol/saglik")
        pending = konsol.get("/api/konsol/bekleyen")
        update = konsol.get("/api/konsol/guncelleme")
    except ObhutError as err:
        states = unit_states()
        lines = ["Konsol yanıt vermiyor: %s" % err, "Servisler:"]
        lines += ["  %-20s %s" % (u, s) for u, s in states.items()]
        lines.append("Onarmak için: sudo obhut onar")
        show({"konsol": False, "hata": str(err), "servisler": states}, args.json, lines)
        return 1
    data = {"kaynaklar": res, "saglik": health, "bekleyen": pending, "guncelleme": update}
    net = res.get("net") or {}
    lines = ["Obhut %s (yapı %s) · %s" % (res.get("surum") or "?", res.get("version") or "?", res.get("host") or "?"),
             "Konsol: http://panel.%s (Tailscale)" % (res.get("domain") or "?"),
             "Adresler: Tailscale %s · internet %s" % (net.get("tailscale") or "yok", net.get("wan") or "yok")]
    if update.get("yeni"):
        lines.append("Yeni sürüm var: %s (sudo obhut guncelle)" % (update.get("son_surum") or update.get("son")))
    word = {"ok": "sorunsuz", "warn": "dikkat", "bad": "sorun var"}
    lines.append("Sağlık: %s" % word.get(health.get("status"), health.get("status")))
    for check in health.get("checks") or []:
        if check.get("status") != "ok":
            lines.append("  ! %s: %s" % (check.get("name"), check.get("detail")))
    if pending.get("bekleyen"):
        lines.append("Onay bekleyen bir ayar değişikliği var (geri almak için: sudo obhut geri-al).")
    show(data, args.json, lines)
    return 0 if health.get("status") != "bad" else 1


def cmd_denetle(konsol, args):
    return run_tool("master-onar", "--denetle")


def cmd_onar(konsol, args):
    return run_tool("master-onar")


def cmd_guncelle(konsol, args):
    update = konsol.get("/api/konsol/guncelleme?yenile=1")
    job = update.get("is") or {}
    if job.get("durum") == "calisiyor":
        print("Güncelleme zaten sürüyor: %s" % (job.get("asama") or ""))
        return 0
    if not update.get("son") or not update.get("commit"):
        raise ObhutError(update.get("hata") or "En son sürüm okunamadı; ağ bağlantısını denetleyin.")
    if not update.get("yeni"):
        # The backend compares the builds (DD-233); a test build newer than GitHub's is not an update.
        print("Güncel: %s (yapı %s); en yeni yayın %s." % (update.get("kurulu_surum") or "?", update.get("kurulu"), update.get("son")))
        return 0
    print("Kurulu %s, en yeni %s (commit %s)." % (update.get("kurulu"), update.get("son"), update["commit"][:7]))
    print("Kod GitHub'dan indirilir, sistem paketleri de güncellenir; Konsol ve servisler yeniden başlar.")
    if not args.evet:
        if not sys.stdin.isatty():
            raise ObhutError("Onay için --evet ekleyin.")
        if input("Güncellensin mi? [e/H] ").strip().lower() not in ("e", "evet"):
            print("Vazgeçildi.")
            return 0
    started = konsol.post("/api/konsol/guncelleme", {"surum": update["son"], "commit": update["commit"]})
    print("Güncelleme başladı (%s); günlük: journalctl -u master-guncelle -f" % started.get("surum"))
    return 0


def cmd_indirme(konsol, args):
    if args.eylem != "durum":
        konsol.timeout = 300  # a start waits for the container
        konsol.post("/api/konsol/indirme/eylem", {"eylem": args.eylem})
    view = konsol.get("/api/konsol/indirme")
    print("İndirme: %s · %s · torrent portu %d %s" % (view["durum"], view["adres"], view["torrent"]["port"],
                                                     "açık" if view["torrent"]["acik"] else "kapalı"))
    return 0


def cmd_geri_al(konsol, args):
    pending = (konsol.get("/api/konsol/bekleyen") or {}).get("bekleyen")
    if not pending:
        print("Onay bekleyen bir ayar değişikliği yok.")
        return 0
    konsol.post("/api/konsol/ayarlar/geri-al", {"id": pending["id"]})
    print("Bekleyen değişiklik geri alınıyor; önceki ayarlar yükleniyor.")
    return 0


# DD-305: a public DNS name of the server, letters, digits and hyphens in at least two labels.
PUBLIC_NAME = re.compile(r"^(?=.{4,253}$)([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$")


def resolve4(name):
    try:
        return sorted({info[4][0] for info in socket.getaddrinfo(name, None, socket.AF_INET, socket.SOCK_STREAM)})
    except OSError:
        return []


def write_config(path, name):
    """config.env with GENEL_AD replaced (or removed); the installer's other keys stay as they are."""
    with open(path, encoding="utf-8") as fh:
        lines = [line for line in fh.read().splitlines() if not line.startswith("GENEL_AD=")]
    if name:
        lines.append("GENEL_AD=%s" % name)
    fd, tmp = tempfile.mkstemp(dir=os.path.dirname(path), prefix=".config-")
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            fh.write("\n".join(lines) + "\n")
        os.chmod(tmp, 0o600)
        os.replace(tmp, path)
    except BaseException:
        with contextlib.suppress(OSError):
            os.unlink(tmp)
        raise


def cmd_genel_ad(konsol, args):
    """DD-305: the name tunnel agents and WireGuard devices use instead of the WAN address."""
    env = read_env(STATE)
    config, wan = env.get("CONFIG_FILE", ""), env.get("WAN_IPV4", "")
    current = read_env(config).get("GENEL_AD", "") if config and os.path.exists(config) else ""
    if not args.ad and not args.kaldir:
        print("Genel ad: %s" % (current or "yok (ajanlar ve WireGuard genel IP'yi kullanıyor)"))
        return 0
    name = "" if args.kaldir else args.ad.strip().lower().rstrip(".")
    if name:
        if not PUBLIC_NAME.match(name):
            raise ObhutError("Geçersiz ad: %s (ör. tunel.example.com)." % args.ad)
        found = resolve4(name)
        if wan not in found:
            raise ObhutError("%s bu sunucunun genel IPv4 adresini göstermiyor (%s). DNS'te A kaydını %s yapın; "
                             "proxy kapalı olmalı." % (name, ", ".join(found) or "kayıt yok", wan))
    if not config or not os.path.exists(config):
        raise ObhutError("config.env bulunamadı (%s); kurulumu yeniden çalıştırın." % (config or "state.env'de yok"))
    if name == current:
        print("Genel ad zaten %s." % (name or "yok"))
        return 0
    with open(os.path.join(env.get("RUNTIME_DIR", "/run/master-stack"), "install.lock"), "a") as lock:
        for _ in range(20):
            try:
                fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
                break
            except BlockingIOError:
                time.sleep(0.5)
        else:
            raise ObhutError("Kurulum ya da başka bir işlem sürüyor; biraz sonra yeniden deneyin.")
        write_config(config, name)
    subprocess.run(["systemctl", "restart", env.get("TUNEL_UNIT", "master-tunel") + ".service"], check=False, timeout=60)
    print("Genel ad: %s. Tünel merkezi yeniden başladı; bağlanan her ajan bu adı yedek adres olarak alır."
          % (name or "kaldırıldı, genel IP kullanılıyor"))
    wg = subprocess.run([os.path.join(SBIN, "master-wg"), "endpoint"], capture_output=True, text=True, timeout=60)
    if wg.returncode != 0:
        raise ObhutError("WireGuard profilleri güncellenemedi: %s" % (wg.stderr.strip() or "master-wg %d" % wg.returncode))
    count = wg.stdout.strip().rpartition("\t")[2] or "0"
    print("WireGuard: sunucudaki %s profilin uç noktası güncellendi; cihazlara profili yeniden verin." % count)
    return 0


# -- backup (DD-306)
def human(size):
    for unit in ("B", "KB", "MB", "GB"):
        if size < 1024 or unit == "GB":
            return "%.1f %s" % (size, unit) if unit != "B" else "%d B" % size
        size /= 1024


def ask_passphrase(twice):
    if not sys.stdin.isatty():
        raise ObhutError("Parola terminalden sorulur; komutu bir terminalde çalıştırın (ssh -t).")
    first = getpass.getpass("Yedek parolası: ")
    if twice and getpass.getpass("Parola (yeniden): ") != first:
        raise ObhutError("Parolalar aynı değil.")
    return first


def show_rows(rows):
    for name, ok, text in rows:
        print("  %s %s: %s" % ("✓" if ok else "✗", name, text))
    return 0 if all(ok for _, ok, _ in rows) else 1


def cmd_yedek(konsol, args):
    import master_yedek
    env = read_env(STATE)
    print("Yedek parolası en az %d karakter olmalı; parola olmadan yedek açılmaz, saklayın." % master_yedek.MIN_PASSPHRASE)
    passphrase = ask_passphrase(True)
    print("Yedek alınıyor; Git sunucusu verisi okunurken birkaç dakika durur…")
    try:
        path, size, digest = master_yedek.yedek(env, passphrase)
    except master_yedek.YedekError as err:
        raise ObhutError(str(err)) from err
    print("Yedek: %s (%s)" % (path, human(size)))
    print("SHA-256: %s" % digest)
    return 0


def cmd_geri_yukle(konsol, args):
    import master_yedek
    env = read_env(STATE)
    passphrase = ask_passphrase(False)

    def ask(info):
        git, hub, wg = info["git"], info["tunel"], info["wireguard"]
        print("Yedek: %s · Obhut %s · alan adı %s · genel ad %s" % (info["olusturma"], info["obhut"]["surum"],
              info["alan_adi"], info.get("genel_ad") or "yok"))
        print("  Git %s, %d depo · tünel %d ajan, %d tünel · WireGuard açık ağlar: %s"
              % (git["kanal"].rsplit(":", 1)[-1], git["depolar"], hub["ajanlar"], hub["kurallar"], ", ".join(wg["acik"]) or "yok"))
        return input("Bu yedek bu sunucuya yüklensin mi? [e/H]: ").strip().lower() in ("e", "evet")

    print("Yedek açılıyor ve denetleniyor…")
    try:
        info = master_yedek.geri_yukle(env, args.dosya, passphrase, ask)
    except master_yedek.YedekError as err:
        raise ObhutError(str(err)) from err
    if info is None:
        print("Vazgeçildi; hiçbir şey değişmedi.")
        return 0
    installer = os.path.join(env.get("KURULUM_DIR", ""), "install.sh")
    if not os.path.isfile(installer):
        raise ObhutError("Dosyalar yerleşti ama kurulum ağacı bulunamadı; kurulumu yeniden çalıştırın (kur.sh), "
                         "ardından: sudo obhut yedek-denetle")
    print("Dosyalar yerleşti. Kurulum yeniden çalışıp ayarları uygulayacak; onay sorusuna E yanıtı verin.")
    if subprocess.call(["bash", installer]) != 0:
        raise ObhutError("Kurulum hatayla bitti; günlüğüne bakın, sonra: sudo obhut yedek-denetle")
    print("Denetim:")
    code = show_rows(master_yedek.denetle(env, info))
    if info.get("genel_ad"):
        print("Genel ad %s: DNS'teki A kaydını bu sunucunun genel IP'sine çevirin; ajanlar ve WireGuard cihazları "
              "sonra kendiliğinden bağlanır." % info["genel_ad"])
    print("Tailscale yönetim panelinde: bu sunucuyu exit node olarak onaylayın ve '%s' adlarının DNS sunucusunu "
          "yeni Tailscale adresine çevirin." % info["alan_adi"])
    return code


def cmd_yedek_denetle(konsol, args):
    import master_yedek
    return show_rows(master_yedek.denetle(read_env(STATE)))


def parser():
    p = argparse.ArgumentParser(prog="obhut", description="Sunucunun durumu ve kurtarma (root).")
    sub = p.add_subparsers(dest="komut", required=True, metavar="komut")
    s = sub.add_parser("durum", help="sürüm, sağlık ve bekleyen değişiklik")
    s.add_argument("--json", action="store_true")
    s.set_defaults(run=cmd_durum)
    sub.add_parser("denetle", help="denetim (master-onar --denetle)").set_defaults(run=cmd_denetle)
    sub.add_parser("onar", help="onarım (master-onar)").set_defaults(run=cmd_onar)
    s = sub.add_parser("guncelle", help="yeni sürüm varsa güncellemeyi başlatır")
    s.add_argument("--evet", action="store_true", help="sormadan başlat")
    s.set_defaults(run=cmd_guncelle)
    s = sub.add_parser("indirme", help="indirme servisi (qBittorrent): durum, başlat, durdur, torrent portu")
    s.add_argument("eylem", choices=("durum", "baslat", "durdur", "yeniden-baslat", "torrent-ac", "torrent-kapat"))
    s.set_defaults(run=cmd_indirme)
    sub.add_parser("geri-al", help="onay bekleyen ayar değişikliğini geri alır").set_defaults(run=cmd_geri_al)
    s = sub.add_parser("genel-ad", help="tünel ajanlarının ve WireGuard'ın kullandığı genel ad (DNS)")
    s.add_argument("ad", nargs="?", help="ör. tunel.example.com; boş: geçerli adı gösterir")
    s.add_argument("--kaldir", action="store_true", help="adı kaldırır; genel IP kullanılır")
    s.set_defaults(run=cmd_genel_ad)
    sub.add_parser("yedek", help="ayarların, Git'in, tünellerin ve WireGuard'ın şifreli yedeği").set_defaults(run=cmd_yedek)
    s = sub.add_parser("geri-yukle", help="yedeği temiz bir kuruluma yükler ve kurulumu yeniden çalıştırır")
    s.add_argument("dosya")
    s.set_defaults(run=cmd_geri_yukle)
    sub.add_parser("yedek-denetle", help="Git depolarını, veritabanını ve LFS dosyalarını denetler").set_defaults(run=cmd_yedek_denetle)
    return p


def main(argv=None):
    args = parser().parse_args(argv)
    if os.geteuid() != 0:
        print("obhut: root olarak çalıştırın: sudo obhut %s" % " ".join(argv if argv is not None else sys.argv[1:]), file=sys.stderr)
        return 2
    try:
        konsol = Konsol(read_env(STATE))
        return args.run(konsol, args)
    except ObhutError as err:
        print("obhut: %s" % err, file=sys.stderr)
        return 1
    except KeyboardInterrupt:
        return 130


if __name__ == "__main__":
    sys.exit(main())
