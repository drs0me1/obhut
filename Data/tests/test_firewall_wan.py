"""Exercise firewall shell functions with helper/iptables fixtures; no host changes."""
import os
from pathlib import Path
import shlex
import subprocess
import tempfile
import unittest


DATA = Path(__file__).resolve().parents[1]
# Load the real definitions, stopping before locks or host policy are applied.
SOURCE, _ = (DATA / "scripts/firewall.sh").read_text().split(
    'if [[ -n "${RUNTIME_DIR:-}" ]]; then', 1)
FIXTURES = r'''
python3() {
    case "$*" in
        *tailnet-ports)
            if [[ -n "${PORTS:-}" ]]; then printf '%s\n' "$PORTS"
            else printf '4 tcp %s\n4 tcp %s\n6 tcp %s\n' "$SSH_PUBLIC_PORT" "$SHARE_PORT" "$SSH_PUBLIC_PORT"; fi
            return "${HELPER_RC:-0}" ;;
        *) return 99 ;;
    esac
}
fixture_table() {
    local bin="$1" op args
    shift
    [[ "$1" != -w ]] || shift 2
    op="$1"; shift
    case "$op" in
        -S) printf '%s\n' "$LISTING" ;;
        -L)
            [[ "$HEALTHY" == 1 ]] || return 1
            printf '1 %s\n' "$CHAIN_SETTINGS"
            ;;
        -C)
            [[ "$HEALTHY" != 1 ]] || return 0
            args="$*"
            args="${args//ESTABLISHED,RELATED/RELATED,ESTABLISHED}"
            grep -qxF -- "-A $args" <<<"$LISTING"
            ;;
        *)
            [[ -z "${FAIL_CALL:-}" || "$bin $op $*" != *"$FAIL_CALL"* ]] || return 1
            printf '%s %s %s\n' "$bin" "$op" "$*" >>"$CALLS"
            ;;
    esac
}
iptables() { fixture_table iptables "$@"; }
ip6tables() { fixture_table ip6tables "$@"; }
create_staging() { printf 'fixture\n'; }
activate_named() { :; }
check_jump_exactly_one() { :; }
check_no_staging_artifacts() { :; }
check_ts_input_precedence() { :; }
input_line() { printf '1\n'; }
VPN_IFACES=(wg0) VPN_PORTS=(61001) VPN_NET4=(10.8.0.0/24) VPN_NET6=(fd00:3::/112)
'''


class FirewallWANTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory(prefix="firewall-wan-")
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.calls = self.root / "calls"
        self.state = self.root / "state.env"
        self.state.write_text(
            "source " + shlex.quote(str(DATA / "config/defaults.env")) + "\n"
            "WAN_INTERFACE=eth0\nSBIN_DIR=fixture-bin\n")
        self.env = dict(os.environ, STATE_FILE=str(self.state), CALLS=str(self.calls), HELPER_RC="0",
                        PORTS="", LISTING="", HEALTHY="0", LC_ALL="C")

    def shell(self, body, **env):
        self.calls.write_text("")
        return subprocess.run(["bash", "-c", SOURCE + FIXTURES + body],
                              env=dict(self.env, **env), text=True, capture_output=True, timeout=10)

    def ok(self, body, **env):
        result = self.shell(body, **env)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        return result.stdout

    def input_listing(self):
        self.ok("apply_input4")
        return "\n".join(line.replace("iptables -A fixture", "-A MASTER-INPUT").replace(
            "ESTABLISHED,RELATED", "RELATED,ESTABLISHED")
            for line in self.calls.read_text().splitlines())

    def test_wan_opens_only_ssh_tailscale_the_tunnel_and_wireguard(self):
        # Generation 3: no WebDAV, HTTPS or other TCP port on the WAN; DD-299: the tunnel hub's port, IPv4 only.
        listing = self.input_listing()
        accepts = sorted(line for line in listing.splitlines() if line.startswith("-A MASTER-INPUT -i eth0 -p "))
        self.assertEqual(accepts, ["-A MASTER-INPUT -i eth0 -p tcp --dport 22 -j ACCEPT",
                                   "-A MASTER-INPUT -i eth0 -p tcp --dport 443 -j ACCEPT",
                                   "-A MASTER-INPUT -i eth0 -p udp --dport 41641 -j ACCEPT",
                                   "-A MASTER-INPUT -i eth0 -p udp --dport 61001 -j ACCEPT"])
        self.assertTrue(listing.endswith("-A MASTER-INPUT -j DROP"))
        self.assertLess(listing.index("-i wg0 -j DROP"), listing.index("--ctstate"))
        self.ok("check_input_chain iptables v4", LISTING=listing)
        self.assertEqual(self.ok("wan_allow_pairs v4").split("\n"), ["udp 41641", "tcp 22", "tcp 443", "udp 61001", ""])
        self.assertEqual(self.ok("wan_allow_pairs v6").split("\n"), ["udp 41641", "tcp 22", ""])

    def test_check_rejects_a_stale_wan_tcp_accept(self):
        valid = self.input_listing()
        for port in ("8443", "61010"):
            stale = "-A MASTER-INPUT -i eth0 -p tcp --dport %s -j ACCEPT" % port
            for listing in (valid.replace("-A MASTER-INPUT -i eth0 -j DROP", stale + "\n-A MASTER-INPUT -i eth0 -j DROP"),
                            valid + "\n" + stale):
                with self.subTest(listing=listing):
                    result = self.shell("check_input_chain iptables v4", LISTING=listing)
                    self.assertNotEqual(result.returncode, 0)
                    self.assertEqual(self.calls.read_text(), "")

    def test_tailnet_allowlist_holds_only_the_base_entries(self):
        output = self.ok('load_settings_rules\nprintf "%s\\n" "$SETTINGS4"')
        lines = output.splitlines()
        self.assertNotIn("connlimit", output)
        self.assertNotIn("-i eth0", output)
        self.assertEqual([line.split("--comment ")[1].split()[0] for line in lines],
                         ["konsol-base:tail-tcp-22", "konsol-base:tail-tcp-61010", "konsol-base:wg-61001",
                          "konsol-base:icmp", "konsol-base:tail-drop"])
        rules = ["-A MASTER-SETTINGS -i wg0 -j DROP", "-A MASTER-SETTINGS -i lo -j RETURN",
                 "-A MASTER-SETTINGS -m conntrack --ctstate RELATED,ESTABLISHED -j RETURN"]
        rules += ["-A MASTER-SETTINGS " + line for line in lines]
        body = 'load_settings_rules\ncheck_settings_rules iptables "$SETTINGS4"'
        self.ok(body, LISTING="\n".join(rules))
        rules[3], rules[4] = rules[4], rules[3]
        self.assertNotEqual(self.shell(body, LISTING="\n".join(rules)).returncode, 0)
        # An operator rule from generation 2 left in the chain fails the exact count.
        rules[3], rules[4] = rules[4], rules[3]
        rules.insert(3, "-A MASTER-SETTINGS -i eth0 -p tcp --dport 443 -m comment --comment konsol:deny -j DROP")
        self.assertNotEqual(self.shell(body, LISTING="\n".join(rules)).returncode, 0)

    def test_invalid_helper_preserves_existing_rules_or_installs_cold_rescue(self):
        for ports, rc in (("4 tcp 22;true", "0"), ("4 tcp 0", "0"), ("", "1")):
            for healthy, mode in (("1", "apply"), ("0", "--check"), ("0", "apply")):
                with self.subTest(ports=ports, healthy=healthy, mode=mode):
                    body = "MODE=" + ("check" if mode == "--check" else mode)
                    result = self.shell(body + "\ntrap startup_failure EXIT\nload_settings_rules",
                                        PORTS=ports, HELPER_RC=rc, HEALTHY=healthy)
                    self.assertNotEqual(result.returncode, 0)
                    calls = self.calls.read_text()
                    if healthy == "1" or mode == "--check":
                        self.assertEqual(calls, "")
                    else:
                        for binary in ("iptables", "ip6tables"):
                            self.assertIn(binary + " -I INPUT 1 -j MASTER-NEXT-SAFE", calls)
                            self.assertIn(binary + " -A MASTER-NEXT-SAFE -i wg+ -j DROP", calls)
                            self.assertIn(binary + " -A MASTER-NEXT-SAFE -p tcp --dport 22 -j ACCEPT", calls)
                            self.assertIn(binary + " -A MASTER-NEXT-SAFE -j DROP", calls)
                            self.assertIn(binary + " -I FORWARD 1 -j MASTER-NEXT-SAFE-FW", calls)
                        self.assertNotIn("--dport 443", calls)
                        self.assertNotIn("--dport 61010", calls)

    def test_incomplete_rescue_input_is_not_attached_but_forward_guard_still_is(self):
        # A failed ICMPv6 accept must neither abort the remaining families nor attach a
        # partial INPUT chain (DD-193); the independent FORWARD guard is still installed.
        result = self.shell("MODE=apply\ntrap startup_failure EXIT\nload_settings_rules",
                            HELPER_RC="1", FAIL_CALL="ip6tables -A MASTER-NEXT-SAFE -p ipv6-icmp --icmpv6-type packet-too-big")
        self.assertNotEqual(result.returncode, 0)
        calls = self.calls.read_text()
        self.assertIn("iptables -I INPUT 1 -j MASTER-NEXT-SAFE", calls)
        self.assertIn("iptables -I FORWARD 1 -j MASTER-NEXT-SAFE-FW", calls)
        self.assertNotIn("ip6tables -I INPUT 1 -j MASTER-NEXT-SAFE", calls)
        self.assertNotIn("ip6tables -A MASTER-NEXT-SAFE -j DROP", calls)
        self.assertIn("ip6tables -I FORWARD 1 -j MASTER-NEXT-SAFE-FW", calls)
        self.assertIn("ip6tables kurtarma girişi kurulamadı", result.stderr)
        self.assertIn("iptables yalnız kurtarma erişiminde", result.stderr)


if __name__ == "__main__":
    unittest.main()
