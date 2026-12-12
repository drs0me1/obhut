package hub

import (
	"bufio"
	"net"
	"net/http"
	"time"
)

// rejectPlainHTTP wraps the agents' TLS listener: plain HTTP (a bare "ip:443"
// in a browser) gets a bare 404 instead of Go's "HTTP request to an HTTPS
// server" text. The first byte decides: 0x16 is a TLS ClientHello and is
// passed through untouched. Sniffing runs per connection in its own goroutine
// so a silent client never stalls Accept.
func rejectPlainHTTP(ln net.Listener) net.Listener {
	l := &plainRedirectListener{Listener: ln, conns: make(chan net.Conn), errs: make(chan error, 1)}
	go l.loop()
	return l
}

type plainRedirectListener struct {
	net.Listener
	conns chan net.Conn
	errs  chan error
}

func (l *plainRedirectListener) loop() {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			l.errs <- err
			return
		}
		go l.sniff(c)
	}
}

func (l *plainRedirectListener) sniff(c net.Conn) {
	br := bufio.NewReader(c)
	c.SetReadDeadline(time.Now().Add(10 * time.Second))
	b, err := br.Peek(1)
	c.SetReadDeadline(time.Time{})
	if err != nil {
		c.Close()
		return
	}
	if b[0] == 0x16 {
		l.conns <- &peekedConn{Conn: c, r: br}
		return
	}
	defer c.Close()
	if _, err := http.ReadRequest(br); err != nil {
		return
	}
	c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	resp := &http.Response{StatusCode: http.StatusNotFound, ProtoMajor: 1, ProtoMinor: 1, Header: http.Header{}, ContentLength: 0, Close: true}
	resp.Write(c)
}

func (l *plainRedirectListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case err := <-l.errs:
		l.errs <- err // keep returning the same error to later callers
		return nil, err
	}
}

// peekedConn replays the sniffed bytes before the rest of the stream.
type peekedConn struct {
	net.Conn
	r *bufio.Reader
}

func (p *peekedConn) Read(b []byte) (int, error) { return p.r.Read(b) }
