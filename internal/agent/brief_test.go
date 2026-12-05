package agent

import (
	"strings"
	"testing"
	"time"
)

func TestBriefSumIgnoresTheWhiteSpaceAtEitherEnd(t *testing.T) {
	want := BriefSum("why did the build fail")
	for _, p := range []string{"  why did the build fail", "why did the build fail  ", "\n why did the build fail\t\n"} {
		if BriefSum(p) != want {
			t.Errorf("%q hashes differently", p)
		}
	}
	// A pasted prompt keeps its newlines and what stands inside it.
	pasted := "first line\n  second line\nthird"
	if BriefSum(pasted+"\n") != BriefSum(pasted) || BriefSum(pasted) == BriefSum("first line\nsecond line\nthird") {
		t.Error("a pasted prompt is not hashed as it stands")
	}
	if !briefSum.MatchString(want) {
		t.Errorf("sum %q is not 64 hex digits", want)
	}
}

func TestClaudePrompt(t *testing.T) {
	if p := ClaudePrompt([]byte(`{"hook_event_name":"UserPromptSubmit","prompt":"hello\nthere"}`)); p != "hello\nthere" {
		t.Errorf("prompt %q", p)
	}
	if p := ClaudePrompt([]byte(`not json`)); p != "" {
		t.Errorf("prompt %q from no JSON", p)
	}
}

func TestBriefDraftAndPending(t *testing.T) {
	now := time.Unix(1767225600, 0)
	var b briefs

	// Typed in two pieces, then Enter: one prompt, told once.
	b.typed("%1", "why did the ", now)
	b.typed("%1", "build fail", now)
	b.entered("%1", now)
	sum := BriefSum("why did the build fail")
	if b.take("%2", sum, now) {
		t.Fatal("another pane took the hint")
	}
	if !b.take("%1", sum, now) {
		t.Fatal("no hint for the joined prompt")
	}
	if b.take("%1", sum, now) {
		t.Fatal("the hint was given twice")
	}
	if len(b.panes) != 0 {
		t.Fatalf("a pane with nothing left is still held: %v", b.panes)
	}

	// Another key, a click or a text without the wish drops the draft.
	b.typed("%1", "one", now)
	b.other("%1", now)
	b.entered("%1", now)
	if b.take("%1", BriefSum("one"), now) {
		t.Fatal("a draft that was typed over was filed")
	}
	// What is typed after that is a draft of its own.
	b.typed("%1", "two", now)
	b.entered("%1", now)
	if !b.take("%1", BriefSum("two"), now) {
		t.Fatal("no hint for the draft after a dropped one")
	}

	// Enter with no draft, or a blank one, files nothing.
	b.entered("%1", now)
	b.typed("%1", "   ", now)
	b.entered("%1", now)
	if len(b.panes) != 0 {
		t.Fatalf("an empty prompt was filed: %v", b.panes)
	}
}

func TestBriefPendingRunsOutAndIsBounded(t *testing.T) {
	now := time.Unix(1767225600, 0)
	var b briefs
	b.typed("%1", "old", now)
	b.entered("%1", now)
	if !b.take("%1", BriefSum("old"), now.Add(briefPendingFor-time.Second)) {
		t.Fatal("a prompt that waited in the queue lost its hint")
	}
	b.typed("%1", "old", now)
	b.entered("%1", now)
	if b.take("%1", BriefSum("old"), now.Add(briefPendingFor)) {
		t.Fatal("a hint outlived its hour")
	}
	if len(b.panes) != 0 {
		t.Fatalf("what ran out is still held: %v", b.panes)
	}

	// A ninth prompt pushes the first out.
	for i := 0; i <= briefPendingMax; i++ {
		b.typed("%1", strings.Repeat("x", i+1), now)
		b.entered("%1", now)
	}
	if n := len(b.panes["%1"].pending); n != briefPendingMax {
		t.Fatalf("%d pending, want %d", n, briefPendingMax)
	}
	if b.take("%1", BriefSum("x"), now) {
		t.Fatal("the oldest prompt was kept past the bound")
	}
	if !b.take("%1", BriefSum("xx"), now) || !b.take("%1", BriefSum(strings.Repeat("x", briefPendingMax+1)), now) {
		t.Fatal("a prompt within the bound lost its hint")
	}
}

func TestBriefDraftOutgrowsItsRoom(t *testing.T) {
	now := time.Unix(1767225600, 0)
	var b briefs
	chunk := strings.Repeat("y", 4096)
	for i := 0; i < briefDraftMax/len(chunk)+1; i++ {
		b.typed("%1", chunk, now)
	}
	if p := b.panes["%1"]; p.draft != "" || !p.spoiled {
		t.Fatal("a draft past its room is still held")
	}
	// What follows before Enter belongs to the same, lost, prompt.
	b.typed("%1", "tail", now)
	b.entered("%1", now)
	if b.take("%1", BriefSum("tail"), now) || len(b.panes) != 0 {
		t.Fatal("the tail of a draft that outgrew its room was filed")
	}
	// The next prompt starts clean.
	b.typed("%1", "next", now)
	b.entered("%1", now)
	if !b.take("%1", BriefSum("next"), now) {
		t.Fatal("no hint for the prompt after one that outgrew its room")
	}
}
