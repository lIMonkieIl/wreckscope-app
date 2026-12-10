package app

import "testing"

func TestBadgeLabel(t *testing.T) {
	cases := map[int]string{
		-1: "",
		0:  "",
		1:  "1",
		9:  "9",
		10: "9+",
		99: "9+",
	}
	for n, want := range cases {
		if got := badgeLabel(n); got != want {
			t.Fatalf("badgeLabel(%d)=%q want %q", n, got, want)
		}
	}
}
