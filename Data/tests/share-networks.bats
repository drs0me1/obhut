#!/usr/bin/env bats

bats_require_minimum_version 1.5.0

setup() { V2_ROOT="$(cd -- "$BATS_TEST_DIRNAME/.." && pwd)"; }

@test "the tailnet site passes the client address for the failure budgets" {
    grep -qF 'header_up X-Share-Client-IP {http.request.remote.host}' "$V2_ROOT/templates/paylasim.caddy"
}

@test "installer wires the recovery of an interrupted share change" {
    # DD-304: a calendar timer, so a run the condition skips does not stop it; no process without a snapshot.
    grep -qx 'OnCalendar=\*:\*:0/30' "$V2_ROOT/systemd/master-share-network.timer"
    run ! grep -q '^OnUnit' "$V2_ROOT/systemd/master-share-network.timer"
    grep -qx 'ConditionPathExists=__SHARE_PENDING__' "$V2_ROOT/systemd/master-share-network.service"
    grep -qF 'SHARE_PENDING="$SHARE_STATE_FILE.pending"' "$V2_ROOT/install.sh"
    grep -qF 'master_shares.py --state __STATE_FILE__ guard' "$V2_ROOT/systemd/master-share-network.service"
    grep -q 'systemctl enable --now master-share-network.timer' "$V2_ROOT/install.sh"
}
