#!/usr/bin/env bats

setup() { V2_ROOT="$(cd -- "$BATS_TEST_DIRNAME/.." && pwd)"; }

@test "the tailnet site passes the client address for the failure budgets" {
    grep -qF 'header_up X-Share-Client-IP {http.request.remote.host}' "$V2_ROOT/templates/paylasim.caddy"
}

@test "installer wires the recovery of an interrupted share change" {
    grep -qx 'OnUnitInactiveSec=30s' "$V2_ROOT/systemd/master-share-network.timer"
    grep -qF 'master_shares.py --state __STATE_FILE__ guard' "$V2_ROOT/systemd/master-share-network.service"
    grep -q 'systemctl enable --now master-share-network.timer' "$V2_ROOT/install.sh"
}
