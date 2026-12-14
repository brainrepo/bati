package main

import "testing"

func TestSlugify(t *testing.T) {
	if got := slugify("Example-feat/Login UI"); got != "example-feat-login-ui" {
		t.Fatal(got)
	}
}
