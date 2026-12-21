package dnsblock

import (
	"strings"
	"testing"
)

const sample = `
# hosts-style comment
0.0.0.0 doubleclick.net
127.0.0.1 ads.example.com tracker.example.com

||abpstyle.example^$script
plain.example.net
! adblock comment
not-a-domain
`

func TestParse(t *testing.T) {
	e := New()
	if err := e.Parse(strings.NewReader(sample)); err != nil {
		t.Fatal(err)
	}
	if got := e.Count(); got != 5 {
		t.Fatalf("Count() = %d, want 5", got)
	}
}

func TestBlocked(t *testing.T) {
	e := New()
	if err := e.Parse(strings.NewReader(sample)); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		host string
		want bool
	}{
		{"doubleclick.net", true},
		{"WWW.DoubleClick.net", true},
		{"www.doubleclick.net", true},
		{"ads.example.com", true},
		{"sub.plain.example.net", false}, // hosts semantics: exact match only
		{"plain.example.net", true},
		{"not-a-domain", false},
		{"", false},
	}
	for _, c := range cases {
		if got := e.Blocked(c.host); got != c.want {
			t.Errorf("Blocked(%q) = %v, want %v", c.host, got, c.want)
		}
	}
}
