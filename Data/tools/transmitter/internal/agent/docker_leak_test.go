package agent

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// Each scan used to leave one idle keep-alive connection on docker.sock
// forever (tens of thousands after weeks). Count them on the server side.
func TestListDockerServicesClosesConnection(t *testing.T) {
	dir, err := os.MkdirTemp("", "txs") // t.TempDir is too long for a unix socket path on macOS
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	sock := filepath.Join(dir, "d.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var open, total atomic.Int64
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte(`[{"Names":["/pano"],"Image":"pano","State":"running","Ports":[{"IP":"127.0.0.1","PrivatePort":8000,"PublicPort":13003,"Type":"tcp"}]}]`))
		}),
		ConnState: func(c net.Conn, s http.ConnState) {
			switch s {
			case http.StateNew:
				open.Add(1)
				total.Add(1)
			case http.StateClosed, http.StateHijacked:
				open.Add(-1)
			}
		},
	}
	go srv.Serve(ln)
	defer srv.Close()

	const n = 20
	for i := range n {
		items, err := ListDockerServices(context.Background(), sock)
		if err != nil || len(items) != 1 {
			t.Fatalf("çağrı %d: items=%v err=%v", i, items, err)
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for open.Load() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if open.Load() != 0 {
		t.Fatalf("%d çağrıda %d bağlantı açıldı, %d tanesi açık kaldı", n, total.Load(), open.Load())
	}
}
