package agent

import (
	"net"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/drs0me1/transmitter/internal/proto"
)

// handleAccept serves a hub-initiated stream: dial the rule's target and
// pipe. The target must match a rule we were given, so a hub cannot make
// this agent connect to arbitrary addresses.
func (s *session) handleAccept(st *yamux.Stream) {
	str := proto.NewStream(st)
	st.SetReadDeadline(time.Now().Add(10 * time.Second))
	var hdr proto.Msg
	if err := str.Recv(&hdr); err != nil || hdr.T != proto.TAccept {
		str.Close()
		return
	}
	st.SetReadDeadline(time.Time{})
	if !s.allowedTarget(hdr.Rule, hdr.Target) {
		str.Send(proto.Msg{T: proto.TErr, Msg: "hedef bu ajanın kural listesinde yok"})
		str.Close()
		return
	}
	conn, err := net.DialTimeout("tcp", hdr.Target, 10*time.Second)
	if err != nil {
		str.Send(proto.Msg{T: proto.TErr, Msg: "hedefe bağlanılamadı: " + err.Error()})
		str.Close()
		return
	}
	if err := str.Send(proto.Msg{T: proto.TOK}); err != nil {
		conn.Close()
		str.Close()
		return
	}
	proto.Pipe(conn, str)
}

func (s *session) allowedTarget(ruleID, target string) bool {
	for _, r := range s.currentRules() {
		if r.ID == ruleID && r.Enabled && r.TargetAgent == s.cfg.Name && r.Target == target {
			return true
		}
	}
	return false
}
