package main

import "testing"

func TestPickPortAvoidsUsed(t *testing.T) {
	used := map[int]bool{}
	seen := map[int]bool{}
	for range 20 {
		p, err := pickPort("same-seed", used) // same seed forces the collision path
		if err != nil {
			t.Fatal(err)
		}
		if seen[p] || !used[p] || p < portBase || p >= portBase+portRange {
			t.Fatalf("bad port %d (dup=%v marked=%v)", p, seen[p], used[p])
		}
		seen[p] = true
	}
	// deterministic: fresh state, same seed -> same port
	a, _ := pickPort("example-feat-a/postgres/5432", map[int]bool{})
	b, _ := pickPort("example-feat-a/postgres/5432", map[int]bool{})
	if a != b {
		t.Fatalf("not deterministic: %d != %d", a, b)
	}
}
