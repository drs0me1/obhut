package hub

import (
	"regexp"
	"testing"
	"time"
)

func TestInstallCodeFormat(t *testing.T) {
	re := regexp.MustCompile(`^[a-z2-7]{16}$`)
	a, b := newInstallCode(), newInstallCode()
	if !re.MatchString(a) || !re.MatchString(b) {
		t.Fatalf("kod biçimi [a-z2-7]{16} olmalı: %q %q", a, b)
	}
	if a == b {
		t.Fatal("iki kod aynı olmamalı")
	}
}

func fixedClock(start time.Time) (func() time.Time, *time.Time) {
	now := start
	return func() time.Time { return now }, &now
}

func TestInstallCodesIssueLookup(t *testing.T) {
	clock, _ := fixedClock(time.Date(2026, 10, 25, 10, 0, 0, 0, time.UTC))
	c := newInstallCodes(15*time.Minute, clock)
	e := c.Issue("work", "tok-1")
	got, ok := c.Lookup(e.Code)
	if !ok || got.Agent != "work" || got.Token != "tok-1" || got.Code != e.Code {
		t.Fatalf("Lookup aynı kaydı vermeli: %+v %v", got, ok)
	}
	if want := clock().Add(15 * time.Minute); !got.Expires.Equal(want) {
		t.Fatalf("Expires = now+15m olmalı: %v", got.Expires)
	}
}

func TestInstallCodesExpire(t *testing.T) {
	clock, now := fixedClock(time.Date(2026, 10, 25, 10, 0, 0, 0, time.UTC))
	c := newInstallCodes(15*time.Minute, clock)
	e := c.Issue("work", "tok-1")
	*now = now.Add(15*time.Minute + time.Second)
	if _, ok := c.Lookup(e.Code); ok {
		t.Fatal("süresi dolan kod bulunmamalı")
	}
}

func TestInstallCodesReplace(t *testing.T) {
	clock, _ := fixedClock(time.Now())
	c := newInstallCodes(15*time.Minute, clock)
	first := c.Issue("work", "tok-1")
	second := c.Issue("work", "tok-2")
	if _, ok := c.Lookup(first.Code); ok {
		t.Fatal("ikinci Issue ilk kodu iptal etmeli")
	}
	if got, ok := c.Lookup(second.Code); !ok || got.Token != "tok-2" {
		t.Fatalf("ikinci kod geçerli olmalı: %+v %v", got, ok)
	}
}

func TestInstallCodesRevoke(t *testing.T) {
	clock, _ := fixedClock(time.Now())
	c := newInstallCodes(15*time.Minute, clock)
	e := c.Issue("work", "tok-1")
	c.Revoke("work")
	if _, ok := c.Lookup(e.Code); ok {
		t.Fatal("Revoke sonrası kod bulunmamalı")
	}
	c.Revoke("yok") // bilinmeyen ajan: panik yok
}
