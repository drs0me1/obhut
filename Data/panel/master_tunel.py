"""Konsol's Tüneller (DD-299): the tunnel hub's management API, reached over its Unix socket.

The hub (Transmitter, the system service TUNEL_UNIT) has no login: only a process that can open
TUNEL_SOCKET (root) manages it. This module is that client for Konsol's root backend. It passes the
hub's shapes through, except that a new agent's token is never sent on to the browser: the install
commands carry a one-time code instead.
"""

import http.client
import json
import socket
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
