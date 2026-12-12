package hub

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// labelOf finds an agent's display label in GET /api/v1/agents.
func labelOf(t *testing.T, c *testClient, name string) (string, bool) {
	t.Helper()
	req, _ := http.NewRequest("GET", c.srv.URL+"/api/v1/agents", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: c.sid})
	resp, err := c.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var list []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	for _, a := range list {
		if a["name"] == name {
			l, _ := a["label"].(string)
			return l, true
		}
	}
	return "", false
}

// The display label is a panel-only name: the agent's internal name (identity,
// token, rules, its env file) is untouched, so nothing needs reinstalling.
func TestAgentLabelSetShownAndCleared(t *testing.T) {
	h := newTestHub(t, Config{LocalAgent: "hub"})
	c := newTestClient(t, h)
	c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	if code, out := c.do("PUT", "/api/v1/agents/w1/label", map[string]string{"label": "  İş bilgisayarı (Pardus)  "}); code != http.StatusNoContent {
		t.Fatalf("204 bekleniyordu: %d %v", code, out)
	}
	if l, ok := labelOf(t, c, "w1"); !ok || l != "İş bilgisayarı (Pardus)" {
		t.Fatalf("görünen ad kırpılmış olarak listede olmalı: %q %v", l, ok)
	}
	// The built-in agent can be labelled too.
	if code, _ := c.do("PUT", "/api/v1/agents/hub/label", map[string]string{"label": "VPS"}); code != http.StatusNoContent {
		t.Fatalf("yerleşik ajan adlandırılabilmeli: %d", code)
	}
	if l, _ := labelOf(t, c, "hub"); l != "VPS" {
		t.Fatalf("yerleşik ajanın görünen adı: %q", l)
	}
	// Internal name, token and rules stay as they were.
	var rec AgentRecord
	h.store.View(func(st *State) { rec = st.Agents[0] })
	if rec.Name != "w1" || rec.TokenHash == "" {
		t.Fatalf("iç ad ve token değişmemeli: %+v", rec)
	}
	// Empty clears.
	if code, _ := c.do("PUT", "/api/v1/agents/w1/label", map[string]string{"label": "   "}); code != http.StatusNoContent {
		t.Fatalf("boş ad temizlemeli: %d", code)
	}
	if l, _ := labelOf(t, c, "w1"); l != "" {
		t.Fatalf("görünen ad temizlenmeli: %q", l)
	}
	var labels map[string]string
	h.store.View(func(st *State) { labels = st.Labels })
	if _, ok := labels["w1"]; ok {
		t.Fatal("temizlenen ad durumda kalmamalı")
	}
}

func TestAgentLabelValidation(t *testing.T) {
	h := newTestHub(t, Config{LocalAgent: "hub"})
	c := newTestClient(t, h)
	c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	c.do("POST", "/api/v1/agents", map[string]string{"name": "w2"})
	if code, _ := c.do("PUT", "/api/v1/agents/yok/label", map[string]string{"label": "x"}); code != http.StatusNotFound {
		t.Fatalf("bilinmeyen ajan 404 olmalı: %d", code)
	}
	if code, _ := c.do("PUT", "/api/v1/agents/w1/label", map[string]string{"label": strings.Repeat("ş", 41)}); code != http.StatusBadRequest {
		t.Fatalf("40 karakterden uzun ad 400 olmalı: %d", code)
	}
	if code, _ := c.do("PUT", "/api/v1/agents/w1/label", map[string]string{"label": "a\nb"}); code != http.StatusBadRequest {
		t.Fatalf("kontrol karakteri 400 olmalı: %d", code)
	}
	c.do("PUT", "/api/v1/agents/w1/label", map[string]string{"label": "Ev Mac"})
	if code, _ := c.do("PUT", "/api/v1/agents/w2/label", map[string]string{"label": "ev mac"}); code != http.StatusBadRequest {
		t.Fatalf("başka ajanın adı (büyük/küçük harf farkıyla) 400 olmalı: %d", code)
	}
	if code, _ := c.do("PUT", "/api/v1/agents/w1/label", map[string]string{"label": "Ev Mac"}); code != http.StatusNoContent {
		t.Fatalf("ajanın kendi adını yeniden yazması kabul edilmeli: %d", code)
	}
}

// Deleting an agent drops its label, so a later agent with the same internal
// name does not inherit it.
func TestDeleteAgentDropsLabel(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	c.do("PUT", "/api/v1/agents/w1/label", map[string]string{"label": "Eski"})
	if code, _ := c.do("DELETE", "/api/v1/agents/w1", nil); code != http.StatusNoContent {
		t.Fatalf("silme: %d", code)
	}
	var labels map[string]string
	h.store.View(func(st *State) { labels = st.Labels })
	if _, ok := labels["w1"]; ok {
		t.Fatal("silinen ajanın görünen adı kalmamalı")
	}
}

// A state file written before labels existed loads, and one with labels
// round-trips (backups stay restorable in both directions).
func TestStateWithoutLabelsLoads(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "state.json")
	os.WriteFile(p, []byte(`{"admin":{"password_hash":"x"},"agents":[{"name":"w1","token_hash":"h","created_at":"2026-10-24T00:00:00Z"}],"rules":[]}`), 0o600)
	s, err := OpenStore(p)
	if err != nil {
		t.Fatalf("etiketsiz eski durum açılmalı: %v", err)
	}
	if err := s.Update(func(st *State) error { st.Labels = map[string]string{"w1": "İş"}; return nil }); err != nil {
		t.Fatal(err)
	}
	s2, err := OpenStore(p)
	if err != nil {
		t.Fatal(err)
	}
	s2.View(func(st *State) {
		if st.Labels["w1"] != "İş" || st.Agents[0].Name != "w1" {
			t.Fatalf("etiket kalıcı olmalı: %+v", st)
		}
	})
}

// Turkish dotted/dotless i must count as the same letter for the duplicate
// check: "İş" and "iş", "IŞIK" and "ışık" are the same name to a reader.
func TestAgentLabelDuplicateTurkishCase(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	c.do("POST", "/api/v1/agents", map[string]string{"name": "w2"})
	if code, _ := c.do("PUT", "/api/v1/agents/w1/label", map[string]string{"label": "İş bilgisayarı (Pardus)"}); code != http.StatusNoContent {
		t.Fatalf("ilk ad: %d", code)
	}
	for _, dup := range []string{"iş BİLGİSAYARI (pardus)", "IŞ BILGISAYARI (PARDUS)"} {
		if code, _ := c.do("PUT", "/api/v1/agents/w2/label", map[string]string{"label": dup}); code != http.StatusBadRequest {
			t.Fatalf("%q mevcut adla aynı sayılmalı (400), %d", dup, code)
		}
	}
}
