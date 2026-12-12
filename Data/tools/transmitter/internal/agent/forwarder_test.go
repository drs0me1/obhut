package agent

import (
	"errors"
	"strings"
	"syscall"
	"testing"
)

type permErr struct{}

func (permErr) Error() string   { return "listen tcp 127.0.0.1:22: bind: permission denied" }
func (permErr) Unwrap() error   { return syscall.EACCES }
func (permErr) Timeout() bool   { return false }
func (permErr) Temporary() bool { return false }

func TestListenErrorTextSuggestsHighPort(t *testing.T) {
	msg := listenErrorText("127.0.0.1:22", permErr{})
	for _, want := range []string{"1024 altı", "kök", "127.0.0.1:10022", "permission denied"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("mesajda %q yok: %q", want, msg)
		}
	}
	// high port: plain error, no advice
	if msg := listenErrorText("127.0.0.1:8081", errors.New("address already in use")); strings.Contains(msg, "1024") || !strings.Contains(msg, "already in use") {
		t.Fatalf("1024 üstü portta öneri olmamalı: %q", msg)
	}
	// low port but a different error (busy): no privilege advice
	if msg := listenErrorText("127.0.0.1:80", errors.New("address already in use")); strings.Contains(msg, "kök") {
		t.Fatalf("meşgul portta yetki önerisi olmamalı: %q", msg)
	}
}
