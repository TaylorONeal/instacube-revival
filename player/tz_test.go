package main

import (
	"testing"
	"time"
)

func TestInDST(t *testing.T) {
	ts := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	cases := []struct {
		rule string
		off  int
		at   string
		want bool
	}{
		// US Eastern (UTC-5): DST 2026-03-08 07:00Z to 2026-11-01 06:00Z
		{"us", -300, "2026-03-08T06:59:00Z", false},
		{"us", -300, "2026-03-08T07:00:00Z", true},
		{"us", -300, "2026-11-01T05:59:00Z", true},
		{"us", -300, "2026-11-01T06:00:00Z", false},
		// EU: 2026-03-29 01:00Z to 2026-10-25 01:00Z
		{"eu", 60, "2026-03-29T00:59:00Z", false},
		{"eu", 60, "2026-03-29T01:00:00Z", true},
		{"eu", 60, "2026-10-25T00:59:00Z", true},
		{"eu", 60, "2026-10-25T01:00:00Z", false},
		{"none", 0, "2026-07-01T00:00:00Z", false},
	}
	for _, c := range cases {
		if got := inDST(ts(c.at), c.rule, c.off); got != c.want {
			t.Errorf("inDST(%s, %s) = %v, want %v", c.at, c.rule, got, c.want)
		}
	}
}

func TestValidName(t *testing.T) {
	good := []string{"card-a.jpg", "p-123.jpg", "audio/x.ogg"}
	bad := []string{"", "../x", "/etc/passwd", "a/b.jpg", "audio/../x", "audio/a/b.ogg", `a\b`}
	for _, n := range good {
		if !validName(n) {
			t.Errorf("validName(%q) = false", n)
		}
	}
	for _, n := range bad {
		if validName(n) {
			t.Errorf("validName(%q) = true", n)
		}
	}
}
