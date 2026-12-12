package hub

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// reach learns the hub's public IP and turns agent state into a human
// warning for the panel. Without a relay there is no independent probe, so
// "a remote agent is connected" is the reachability signal.
type reach struct {
	url string

	mu        sync.Mutex
	publicIP  string
	checkedAt time.Time
	lastErr   string
}

func (r *reach) run(ctx context.Context) {
	if r.url == "" {
		return
	}
	client := &http.Client{Timeout: 6 * time.Second}
	tick := time.NewTicker(10 * time.Minute)
	defer tick.Stop()
	for {
		r.check(ctx, client)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (r *reach) check(ctx context.Context, client *http.Client) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, r.url, nil)
	resp, err := client.Do(req)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.checkedAt = time.Now()
	if err != nil {
		r.lastErr = err.Error()
		return
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64))
	ip := strings.TrimSpace(string(b))
	if net.ParseIP(ip) == nil {
		r.lastErr = fmt.Sprintf("beklenmeyen yanıt: %q", ip)
		return
	}
	r.publicIP, r.lastErr = ip, ""
}

func (r *reach) snapshot() (ip, lastErr string, at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.publicIP, r.lastErr, r.checkedAt
}

// warning builds the panel's reachability message.
func warning(registeredRemote int, ever bool, lastSeen time.Time, onlineRemote int, hubURL string, configured bool, lan string, port int) (level, text string) {
	switch {
	case registeredRemote == 0:
		return "info", "Henüz uzak makine tanımlı değil. Makineler sayfasındaki \"Yeni makine\" ile ekleyin; kurulum komutu üretilir."
	case onlineRemote > 0:
		return "", ""
	case !ever && configured:
		return "error", fmt.Sprintf("Dışarıdan erişim yok: hiçbir uzak ajan bağlanmadı. Ajanda TRANSMITTER_HUB_URL=%s yazdığını ve bu adresin dışarıdan ulaşılabilir olduğunu (DNS, ters vekil, 443) kontrol edin.", hubURL)
	case !ever:
		lanTxt := lan
		if lanTxt == "" {
			lanTxt = "<bu-makinenin-LAN-ip>"
		}
		return "error", fmt.Sprintf("Dışarıdan erişim yok: hiçbir uzak ajan bağlanmadı. Yönlendiricinizde WAN TCP 443 → %s:%d yönlendirmesi olduğunu ve ajanda TRANSMITTER_HUB_URL=%s yazdığını kontrol edin.", lanTxt, port, hubURL)
	case configured:
		return "warn", fmt.Sprintf("Uzak ajanların hiçbiri bağlı değil (son görülme %s). Ajan makinesi kapalı ya da %s dışarıdan ulaşılamıyor olabilir.", lastSeen.Format("02.01.2006 15:04"), hubURL)
	default:
		return "warn", fmt.Sprintf("Uzak ajanların hiçbiri bağlı değil (son görülme %s). Ev IP'si değişmiş ya da 443 yönlendirmesi bozulmuş olabilir.", lastSeen.Format("02.01.2006 15:04"))
	}
}
