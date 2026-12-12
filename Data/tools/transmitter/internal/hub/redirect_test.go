package hub

import (
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// A plain HTTP request on the TLS port is answered with a redirect to the same
// address over https (so a bare "ip:443" typed into a browser just works).
func TestPlainHTTPOnTLSPortRedirectsToHTTPS(t *testing.T) {
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := redirectPlainHTTP(raw)
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close() // the TLS side is not exercised here
		}
	}()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Timeout: 5 * time.Second}
	for _, path := range []string{"/", "/agents?x=1"} {
		resp, err := client.Get("http://" + raw.Addr().String() + path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusPermanentRedirect {
			t.Fatalf("%s: durum %d, 308 bekleniyordu", path, resp.StatusCode)
		}
		if want := "https://" + raw.Addr().String() + path; resp.Header.Get("Location") != want {
			t.Fatalf("%s: Location %q, %q bekleniyordu", path, resp.Header.Get("Location"), want)
		}
	}
}

// A TLS ClientHello (first byte 0x16) is handed through untouched, including
// the byte that was peeked.
func TestTLSBytesPassThroughRedirectListener(t *testing.T) {
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := redirectPlainHTTP(raw)
	defer ln.Close()
	got := make(chan string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			got <- "accept: " + err.Error()
			return
		}
		defer c.Close()
		b, _ := io.ReadAll(c)
		got <- string(b)
	}()
	c, err := net.Dial("tcp", raw.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	c.Write([]byte("\x16\x03\x01hello"))
	c.Close()
	select {
	case s := <-got:
		if s != "\x16\x03\x01hello" {
			t.Fatalf("sunucu %q aldı", s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("zaman aşımı")
	}
}

// A connection that sends nothing must not block other clients: a second,
// well-formed client is served while the silent one is still open.
func TestSilentConnectionDoesNotBlockAccept(t *testing.T) {
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := redirectPlainHTTP(raw)
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	silent, err := net.Dial("tcp", raw.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + raw.Addr().String() + "/")
	if err != nil {
		t.Fatalf("sessiz bağlantı diğerlerini tıkadı: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusPermanentRedirect || !strings.HasPrefix(resp.Header.Get("Location"), "https://") {
		t.Fatalf("durum %d Location %q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

// On the agent-only port plain HTTP is not redirected (that would advertise
// the panel); it is answered 404 and closed.
func TestPlainHTTPOnAgentPortIs404(t *testing.T) {
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := rejectPlainHTTP(raw)
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Get("http://" + raw.Addr().String() + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound || resp.Header.Get("Location") != "" {
		t.Fatalf("durum %d Location %q; 404 ve Location'sız bekleniyordu", resp.StatusCode, resp.Header.Get("Location"))
	}
}
