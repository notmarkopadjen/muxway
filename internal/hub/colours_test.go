package hub

import (
	"strings"
	"testing"

	"github.com/notmarkopadjen/muxway/internal/colour"
)

func TestValidColours(t *testing.T) {
	good := Colours{Colours: map[string]string{
		"/home/alice/src/app": "mint",
		"/home/alice/tmp":     colour.None,
		"/":                   "gold",
	}}
	if code := validColours(&good); code != "" {
		t.Fatalf("a good map refused: %s", code)
	}
	if code := validColours(&Colours{}); code != "" {
		t.Fatalf("an empty map refused: %s", code)
	}
	bad := map[string]Colours{
		"a relative path":   {Colours: map[string]string{"home/alice": "mint"}},
		"a path with ..":    {Colours: map[string]string{"/home/../etc": "mint"}},
		"a path with a NUL": {Colours: map[string]string{"/home/\x00alice": "mint"}},
		"a path too long":   {Colours: map[string]string{"/" + strings.Repeat("a", 1024): "mint"}},
		"an empty path":     {Colours: map[string]string{"": "mint"}},
		"a colour unknown":  {Colours: map[string]string{"/home/alice": "crimson"}},
		"a colour empty":    {Colours: map[string]string{"/home/alice": ""}},
		"a colour of hex":   {Colours: map[string]string{"/home/alice": "#ffc247"}},
	}
	for name, c := range bad {
		if code := validColours(&c); code == "" {
			t.Errorf("%s: taken", name)
		}
	}
	many := Colours{Colours: map[string]string{}}
	for i := 0; i <= coloursEntries; i++ {
		many.Colours["/home/alice/d"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+string(rune('a'+i/26))] = "mint"
	}
	if len(many.Colours) <= coloursEntries {
		t.Fatalf("the fixture holds %d entries", len(many.Colours))
	}
	if code := validColours(&many); code != "too_many" {
		t.Errorf("%d entries taken: %s", len(many.Colours), code)
	}
}

// The revision is what keeps one device's pick from throwing another's
// entries away.
func TestSetColoursRevision(t *testing.T) {
	st := &Store{path: t.TempDir() + "/hub.json"}
	if c := st.colours(""); c.Rev != 0 || len(c.Colours) != 0 {
		t.Fatalf("a fresh hub has %+v", c)
	}
	first, fresh, err := st.setColours("", Colours{Colours: map[string]string{"/home/alice/src/app": "mint"}})
	if err != nil || !fresh || first.Rev != 1 {
		t.Fatalf("first write: %+v %v %v", first, fresh, err)
	}
	stale, fresh, err := st.setColours("", Colours{Colours: map[string]string{"/home/alice/src/other": "cyan"}})
	if err != nil || fresh {
		t.Fatalf("a stale write was taken: %+v %v %v", stale, fresh, err)
	}
	if stale.Rev != 1 || stale.Colours["/home/alice/src/app"] != "mint" {
		t.Fatalf("a stale write changed the map: %+v", stale)
	}
	second, fresh, err := st.setColours("", Colours{Rev: 1, Colours: map[string]string{"/home/alice/src/other": "cyan"}})
	if err != nil || !fresh || second.Rev != 2 || second.Colours["/home/alice/src/app"] != "" {
		t.Fatalf("second write: %+v %v %v", second, fresh, err)
	}
	// The map answered is a copy: a client's map is never the hub's.
	got := st.colours("")
	got.Colours["/home/alice/src/other"] = "pink"
	if st.colours("").Colours["/home/alice/src/other"] != "cyan" {
		t.Error("the stored map was changed from outside")
	}
	// It survives a restart.
	if err := st.save(); err != nil {
		t.Fatal(err)
	}
	again, err := openStore(strings.TrimSuffix(st.path, "/hub.json"))
	if err != nil {
		t.Fatal(err)
	}
	if c := again.colours(""); c.Rev != 2 || c.Colours["/home/alice/src/other"] != "cyan" {
		t.Fatalf("after a restart: %+v", c)
	}
}

func TestTextColour(t *testing.T) {
	pins := map[string]string{
		"/home/alice/src/app": "mint",
		"/home/alice/tmp":     colour.None,
		"/home/alice/odd":     "crimson",
		"/srv/www/":           "pink",
	}
	for _, c := range []struct{ cwd, want string }{
		// No directory, no colour.
		{"", ""},
		// The guideline's worked examples, unpinned.
		{"/home/alice/src/muxway", "cyan"},
		{"/home/alice/src/muxway/web", "violet"},
		{"/home/alice", "azure"},
		{"/", "lime"},
		{"/home/bob/notes", "blue"},
		// A pin, and none.
		{"/home/alice/src/app", "mint"},
		{"/home/alice/tmp", colour.None},
		// The pin is found under the normalised path, then as it stands,
		// as web/src/term/colour.ts finds it.
		{"/home/alice/src/app/", "mint"},
		{"/srv/www/", "pink"},
		{"/srv/www", "tan"},
		// A stored name that is not of the table is no pin: the formula.
		{"/home/alice/odd", colour.Of("/home/alice/odd")},
	} {
		if got := textColour(c.cwd, pins); got != c.want {
			t.Errorf("textColour(%q) = %q, want %q", c.cwd, got, c.want)
		}
	}
	if got := textColour("/home/alice/src/app", nil); got != "green" {
		t.Errorf("without a map: %q", got)
	}
}
