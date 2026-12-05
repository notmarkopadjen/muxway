package hub

import "testing"

func TestLastLinesAndPlainText(t *testing.T) {
	if got := lastLines("a  \n\n\nb\nc\n\n", 2); got != "b\nc" {
		t.Errorf("got %q", got)
	}
	if got := plainText("a\x1b[2Jb\tc\nd\x00\u009b"); got != "a[2Jb\tc\nd" {
		t.Errorf("got %q", got)
	}
}
