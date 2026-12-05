package client

import "testing"

func TestLastSentence(t *testing.T) {
	for in, want := range map[string]string{
		"The build fails. I pinned it and the tests pass.": "I pinned it and the tests pass.",
		"one line":                           "one line",
		"Done.\n\nRun make test to check.\n": "Run make test to check.",
		"See v1.2 for it":                    "See v1.2 for it",
		"Really? Yes!":                       "Yes!",
		"":                                   "",
	} {
		if got := LastSentence(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestLastLines(t *testing.T) {
	if got := LastLines("a\n\nb\n  \nc\n", 2); got != "b\nc" {
		t.Errorf("got %q", got)
	}
	if got := LastLines("a\nb", 5); got != "a\nb" {
		t.Errorf("got %q", got)
	}
}
