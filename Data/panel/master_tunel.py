"""Konsol's Tüneller (DD-299): the tunnel hub's management API, reached over its Unix socket.

The hub (Transmitter, the system service TUNEL_UNIT) has no login: only a process that can open
TUNEL_SOCKET (root) manages it. This module is that client for Konsol's root backend. It passes the
hub's shapes through, except that a new agent's token is never sent on to the browser: the install
commands carry a one-time code instead.
"""

import contextlib
import fcntl
import http.client
import json
import os
import re
import socket
import subprocess
import tempfile
import time
import urllib.parse

# The hub waits up to 15 s for an agent's scan and 6 s for a probe; the client waits longer.
TIMEOUT = 25


class TunelError(Exception):
    def __init__(self, status, message):
        super().__init__(message)
        self.status = status


class _UnixConnection(http.client.HTTPConnection):
    def __init__(self, path, timeout):
        super().__init__("tunel", timeout=timeout)
        self.socket_path = path

    def connect(self):
        sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        sock.settimeout(self.timeout)
        try:
            sock.connect(self.socket_path)
        except OSError:
            sock.close()
            raise
        self.sock = sock


def call(env, method, path, body=None):
    """One request to the hub; the decoded JSON reply ({} for 204). A hub refusal keeps its status
    (400, 404, 409) and its Turkish message; anything else is 502, a missing hub 503."""
    conn = _UnixConnection(env["TUNEL_SOCKET"], TIMEOUT)
    try:
        conn.request(method, "/api/v1" + path, body=None if body is None else json.dumps(body),
                     headers={"Content-Type": "application/json"})
        resp = conn.getresponse()
        raw = resp.read()
    except (FileNotFoundError, ConnectionRefusedError) as err:
        raise TunelError(503, "Tünel merkezi çalışmıyor.") from err
    except (OSError, http.client.HTTPException) as err:
        raise TunelError(502, "Tünel merkezine ulaşılamadı (%s)." % err.__class__.__name__) from err
    finally:
        conn.close()
    try:
        data = json.loads(raw) if raw else {}
    except ValueError as err:
        raise TunelError(502, "Tünel merkezinin yanıtı okunamadı.") from err
    if resp.status >= 400:
        message = data.get("error") if isinstance(data, dict) else None
        status = resp.status if resp.status in (400, 404, 409) else 502
        raise TunelError(status, message or "Tünel merkezi isteği reddetti (%d)." % resp.status)
    return data


def segment(value):
    return urllib.parse.quote(value, safe="")


def state(env):
    """Everything the tab shows: the hub, its agents (machines) and its rules (tunnels)."""
    return {"merkez": call(env, "GET", "/status"), "ajanlar": call(env, "GET", "/agents"),
            "kurallar": call(env, "GET", "/rules")}


def issued(reply):
    """A created or reinstalled agent without its token: the browser gets the install commands."""
    return {"name": reply["name"], "hub_url": reply["hub_url"], "fingerprint": reply["fingerprint"],
            "install": reply["install"]}


def add_agent(env, data):
    return issued(call(env, "POST", "/agents", {"name": data["name"]}))


def reinstall_agent(env, name):
    return issued(call(env, "POST", "/agents/%s/install" % segment(name)))


def remove_agent(env, name):
    call(env, "DELETE", "/agents/" + segment(name))
    return {"ok": True}


def label_agent(env, name, data):
    call(env, "PUT", "/agents/%s/label" % segment(name), {"label": data["label"]})
    return {"ok": True}


def scan_agent(env, name):
    return call(env, "POST", "/agents/%s/scan" % segment(name))


def probe_agent(env, name, data):
    return call(env, "POST", "/agents/%s/probe" % segment(name), {"addr": data["addr"]})


RULE_KEYS = ("name", "listen_agent", "listen", "target_agent", "target", "enabled")


def add_rule(env, data):
    return call(env, "POST", "/rules", {key: data[key] for key in RULE_KEYS})


def update_rule(env, rule, data):
    return call(env, "PUT", "/rules/" + segment(rule), {key: data[key] for key in RULE_KEYS})


def remove_rule(env, rule):
    call(env, "DELETE", "/rules/" + segment(rule))
    return {"ok": True}


# -- DD-305: the public name agents and WireGuard devices dial instead of the WAN address. `sudo obhut genel-ad`
# and Konsol's Bağlantı → Genel ad both set it here.
PUBLIC_NAME = re.compile(r"^(?=.{4,253}$)([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$")


def resolve4(name):
    try:
        return sorted({info[4][0] for info in socket.getaddrinfo(name, None, socket.AF_INET, socket.SOCK_STREAM)})
    except OSError:
        return []


def public_name(env):
    """GENEL_AD in config.env, "" when there is none."""
    try:
        with open(env.get("CONFIG_FILE", ""), encoding="utf-8") as fh:
            for line in fh:
                if line.startswith("GENEL_AD="):
                    return line.rstrip("\n").split("=", 1)[1].strip('"')
    except OSError:
        pass
    return ""


def public_view(env):
    name, wan = public_name(env), env.get("WAN_IPV4", "")
    found = resolve4(name) if name else []
    return {"ad": name, "wan": wan, "cozum": found, "dogru": bool(name) and wan in found}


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


def set_public_name(env, raw, sbin):
    """Sets ("" removes) the name: it must point at this server's WAN IPv4. Then the hub restarts (every agent
    that connects receives it as its fallback) and the server's WireGuard profiles get it as their endpoint.
    (name, changed, profiles updated)."""
    config, wan = env.get("CONFIG_FILE", ""), env.get("WAN_IPV4", "")
    name = raw.strip().lower().rstrip(".") if isinstance(raw, str) else ""
    if name:
        if not PUBLIC_NAME.match(name):
            raise TunelError(400, "Geçersiz ad: %s (ör. tunel.example.com)." % raw.strip()[:80])
        found = resolve4(name)
        if wan not in found:
            raise TunelError(400, "%s bu sunucunun genel IPv4 adresini göstermiyor (%s). DNS'te A kaydını %s yapın; "
                                  "proxy kapalı olmalı." % (name, ", ".join(found) or "kayıt yok", wan))
    if not config or not os.path.exists(config):
        raise TunelError(503, "config.env bulunamadı (%s); kurulumu yeniden çalıştırın." % (config or "state.env'de yok"))
    if name == public_name(env):
        return name, False, 0
    with open(os.path.join(env.get("RUNTIME_DIR", "/run/master-stack"), "install.lock"), "a") as lock:
        for _ in range(20):
            try:
                fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
                break
            except BlockingIOError:
                time.sleep(0.5)
        else:
            raise TunelError(409, "Kurulum ya da başka bir işlem sürüyor; biraz sonra yeniden deneyin.")
        write_config(config, name)
    subprocess.run(["systemctl", "restart", env.get("TUNEL_UNIT", "master-tunel") + ".service"], check=False, timeout=60)
    wg = subprocess.run([os.path.join(sbin, "master-wg"), "endpoint"], capture_output=True, text=True, timeout=60)
    if wg.returncode != 0:
        raise TunelError(502, "Ad kaydedildi, ama WireGuard profilleri güncellenemedi: %s"
                         % (wg.stderr.strip() or "master-wg %d" % wg.returncode))
    count = wg.stdout.strip().rpartition("\t")[2]
    return name, True, int(count) if count.isdigit() else 0
