package tmux

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

func TestLayoutRoundTrip(t *testing.T) {
	// Both strings are tmux's own, checksums included.
	for _, s := range []string{
		"a87d,100x30,0,0,0",
		"dddb,200x50,0,0{100x50,0,0[100x25,0,0,1,100x24,0,26,3],99x50,101,0,2}",
	} {
		root, err := parseLayout(s)
		if err != nil {
			t.Fatalf("%s: %v", s, err)
		}
		if got := root.String(); got != s {
			t.Fatalf("round trip:\n%s\n%s", s, got)
		}
	}
	for _, bad := range []string{"", "a87d", "a87d,100x30", "a87d,100x30,0,0", "a87d,100x30,0,0{50x30,0,0,3", "a87d,100x30,0,0,1,junk", "100x30,0,0,1"} {
		if _, err := parseLayout(bad); err == nil {
			t.Fatalf("%q parsed", bad)
		}
	}
}

func TestLayoutPanes(t *testing.T) {
	ids, err := LayoutPanes("dddb,200x50,0,0{100x50,0,0[100x25,0,0,1,100x24,0,26,3],99x50,101,0,2}")
	if err != nil || strings.Join(ids, " ") != "%1 %2 %3" {
		t.Fatalf("%v %v", ids, err)
	}
	if _, err := LayoutPanes("junk"); err == nil {
		t.Fatal("junk parsed")
	}
}

func TestScaleLayoutKeepsProportions(t *testing.T) {
	// Two stacked panes on the left, one on the right, in a 200x50 window.
	s := "dddb,200x50,0,0{100x50,0,0[100x25,0,0,1,100x24,0,26,3],99x50,101,0,2}"
	got, err := ScaleLayout(s, 90, 25)
	if err != nil {
		t.Fatal(err)
	}
	root, err := parseLayout(got)
	if err != nil {
		t.Fatalf("%s: %v", got, err)
	}
	left, right := root.children[0], root.children[1]
	if left.w+1+right.w != 90 || left.w < 44 || left.w > 46 {
		t.Fatalf("widths %d and %d", left.w, right.w)
	}
	top, bottom := left.children[0], left.children[1]
	if top.h+1+bottom.h != 25 || top.h != 12 || bottom.h != 12 || bottom.y != 13 {
		t.Fatalf("heights %d at %d and %d at %d", top.h, top.y, bottom.h, bottom.y)
	}
	if right.x != left.w+1 || right.h != 25 || top.id != 1 || bottom.id != 3 || right.id != 2 {
		t.Fatalf("scaled: %s", got)
	}
	if _, err := ScaleLayout(s, 90, 2); err == nil {
		t.Fatal("two stacked panes fit in two rows")
	}
}

func TestLeastAndScaleFloor(t *testing.T) {
	// Four panes in a row above one.
	s := "0000,200x50,0,0[200x30,0,0{50x30,0,0,1,49x30,51,0,2,49x30,101,0,3,49x30,151,0,4},200x19,0,31,5]"
	if w, h, err := LeastLayout(s); err != nil || w != 4*floorCols+3 || h != 2*floorRows+1 {
		t.Fatalf("least: %d×%d %v", w, h, err)
	}
	// Scaled to 100 columns, a plain scale leaves the row's panes near 24
	// each, above the floor; at 70 it would leave them 16: the floor
	// scale cannot help within the row, every pane is at the floor, so
	// the row is laid out as a scale would and the caller sizes the
	// window to least first.
	root, _ := parseLayout(s)
	if err := root.scaleFloor(100, 50, 0, 0); err != nil {
		t.Fatal(err)
	}
	for _, c := range root.children[0].children {
		if c.w < floorCols {
			t.Fatalf("a pane under the floor at 100 columns: %s", root.String())
		}
	}
	// The row shorter than the floor allows (3 rows of 50): the bottom
	// pane, with room, gives the rows.
	s = "0000,200x50,0,0[200x3,0,0{50x3,0,0,1,49x3,51,0,2,49x3,101,0,3,49x3,151,0,4},200x46,0,4,5]"
	root, _ = parseLayout(s)
	if err := root.scaleFloor(200, 50, 0, 0); err != nil {
		t.Fatal(err)
	}
	if row, bottom := root.children[0], root.children[1]; row.h != floorRows || bottom.h != 50-floorRows-1 || bottom.y != floorRows+1 {
		t.Fatalf("the floor was not taken from the pane with room: %s", root.String())
	}
	// A zoomed pane's cell underneath is a pane like any other: a row of
	// one wide pane and one narrow gives the narrow one its floor from
	// the wide one, the window as asked.
	s = "0000,100x20,0,0{90x20,0,0,1,9x20,91,0,2}"
	root, _ = parseLayout(s)
	if err := root.scaleFloor(100, 20, 0, 0); err != nil {
		t.Fatal(err)
	}
	if a, b := root.children[0], root.children[1]; b.w != floorCols || a.w != 100-floorCols-1 || root.w != 100 {
		t.Fatalf("the narrow pane did not get its floor from the wide one: %s", root.String())
	}
}

// sizesOf reads a layout's panes as "%id:WxH", sorted, for a test to
// name what every pane of a fit became.
func sizesOf(t *testing.T, layout string) map[string]string {
	t.Helper()
	root, err := parseLayout(layout)
	if err != nil {
		t.Fatalf("%s: %v", layout, err)
	}
	out := map[string]string{}
	var walk func(c *layoutCell)
	walk = func(c *layoutCell) {
		if c.kind == 0 {
			out["%"+strconv.Itoa(c.id)] = fmt.Sprintf("%dx%d", c.w, c.h)
			return
		}
		for _, child := range c.children {
			walk(child)
		}
	}
	walk(root)
	return out
}

// The window a fit asks for is what the asks need, not what the window
// was: the issue's five panes, three of them tiles asking 83 columns,
// gave a window of 1374 columns when every fit grew it by what its own
// pane lacked. The same asks now give the same window whatever the order
// and however often they are sent.
func TestFitLayoutIsTheSameWhateverTheOrder(t *testing.T) {
	// %1 above a row of %4 and %5 on the left, %6 over %7 on the right —
	// the shape of the window in the issue, at the size it ran away to.
	s := "0000,1374x55,0,0{126x55,0,0[126x27,0,0,1,126x27,0,28{1x27,0,28,4,124x27,2,28,5}],1247x55,127,0[1247x27,127,0,6,1247x27,127,28,7]}"
	asks := map[string]Size{"%1": {83, 57}, "%6": {83, 57}, "%7": {83, 57}}
	var first string
	var fw, fh int
	for _, last := range []string{"%1", "%6", "%7", "%1"} {
		got, w, h, err := FitLayout(s, asks, last)
		if err != nil {
			t.Fatalf("fit last=%s: %v", last, err)
		}
		if w > 200 || h > 200 {
			t.Fatalf("the window ran away: %dx%d (last=%s)", w, h, last)
		}
		if first == "" {
			first, fw, fh = got, w, h
		} else if got != first || w != fw || h != fh {
			t.Fatalf("fit last=%s gave %s %dx%d, want %s %dx%d", last, got, w, h, first, fw, fh)
		}
		// And again from what it gave: the fit is where it settles.
		again, aw, ah, err := FitLayout(got, asks, last)
		if err != nil || again != got || aw != w || ah != h {
			t.Fatalf("a second fit moved it: %s %dx%d → %s %dx%d (%v)", got, w, h, again, aw, ah, err)
		}
	}
	sizes := sizesOf(t, first)
	if sizes["%1"] != "83x57" {
		t.Fatalf("the pane asked for is %s, want 83x57: %v", sizes["%1"], sizes)
	}
	// The two panes nobody asked for keep the floor, which the runaway
	// window broke (a pane one column wide).
	for _, id := range []string{"%4", "%5"} {
		var w, h int
		fmt.Sscanf(sizes[id], "%dx%d", &w, &h)
		if w < floorCols || h < floorRows {
			t.Fatalf("%s is %s, under the floor: %v", id, sizes[id], sizes)
		}
	}
}

// Every pane keeps the floor, whatever is asked: a fit that cannot be
// had squeezes nobody out of sight.
func TestFitLayoutKeepsTheFloor(t *testing.T) {
	s := "0000,100x30,0,0{25x30,0,0,1,24x30,26,0,2,24x30,51,0,3,24x30,76,0,4}"
	for _, ask := range []Size{{500, 300}, {20, 5}, {60, 30}} {
		got, w, h, err := FitLayout(s, map[string]Size{"%1": ask}, "%1")
		if err != nil {
			t.Fatalf("fit %v: %v", ask, err)
		}
		for id, size := range sizesOf(t, got) {
			var cw, ch int
			fmt.Sscanf(size, "%dx%d", &cw, &ch)
			if cw < floorCols || ch < floorRows {
				t.Fatalf("ask %v left %s at %s in %dx%d: %s", ask, id, size, w, h, got)
			}
		}
	}
}

// A fit moves nothing: the same splits, the same panes in the same
// places. Moving panes needs a write grant on every one of them, which a
// pane fit does not ask for.
func TestFitLayoutKeepsTheShape(t *testing.T) {
	s := "dddb,200x50,0,0{100x50,0,0[100x25,0,0,1,100x24,0,26,3],99x50,101,0,2}"
	got, _, _, err := FitLayout(s, map[string]Size{"%3": {60, 20}}, "%3")
	if err != nil {
		t.Fatal(err)
	}
	if !SameShape(s, got) {
		t.Fatalf("the shape changed: %s", got)
	}
	before, _ := LayoutPanes(s)
	after, _ := LayoutPanes(got)
	if strings.Join(before, " ") != strings.Join(after, " ") {
		t.Fatalf("the panes moved: %v → %v", before, after)
	}
	if _, _, _, err := FitLayout("junk", map[string]Size{}, ""); err == nil {
		t.Fatal("junk parsed")
	}
}

// Where two asks cannot both be had — two panes side by side asking for
// different heights — the pane asked for last has its size.
func TestFitLayoutGivesTheLastAskItsSize(t *testing.T) {
	s := "0000,100x30,0,0{50x30,0,0,1,49x30,51,0,2}"
	asks := map[string]Size{"%1": {40, 20}, "%2": {40, 30}}
	got, w, h, err := FitLayout(s, asks, "%2")
	if err != nil {
		t.Fatal(err)
	}
	if sizes := sizesOf(t, got); sizes["%2"] != "40x30" || h != 30 || w != 81 {
		t.Fatalf("last %%2: %v in %dx%d", sizes, w, h)
	}
	got, _, h, err = FitLayout(s, asks, "%1")
	if err != nil {
		t.Fatal(err)
	}
	if sizes := sizesOf(t, got); sizes["%1"] != "40x20" || h != 20 {
		t.Fatalf("last %%1: %v in a window %d high", sizes, h)
	}
}

// A pane that shares an axis with one nobody asked for: the neighbour
// gives what the ask needs and takes what it gives up, and the window
// keeps its size while the neighbour can absorb the difference.
func TestFitLayoutLetsANeighbourAbsorb(t *testing.T) {
	// %1 above %2, as a window of 100x30 split once.
	s := "0000,100x30,0,0[100x15,0,0,1,100x14,0,16,2]"
	got, w, h, err := FitLayout(s, map[string]Size{"%1": {60, 10}}, "%1")
	if err != nil || w != 60 || h != 30 {
		t.Fatalf("narrower and shorter: %dx%d %v", w, h, err)
	}
	if sizes := sizesOf(t, got); sizes["%1"] != "60x10" || sizes["%2"] != "60x19" {
		t.Fatalf("the neighbour did not take the rows: %v", sizesOf(t, got))
	}
	// Taller than the window can give: it grows by the difference and the
	// neighbour keeps what it has.
	got, w, h, err = FitLayout(got, map[string]Size{"%1": {120, 40}}, "%1")
	if err != nil || w != 120 || h != 60 {
		t.Fatalf("taller than the window: %dx%d %v", w, h, err)
	}
	if sizes := sizesOf(t, got); sizes["%1"] != "120x40" || sizes["%2"] != "120x19" {
		t.Fatalf("the neighbour did not keep its rows: %v", sizesOf(t, got))
	}
	// Both panes asked for: the window is the asks and nothing more, so a
	// fitted pane never keeps room its client did not ask for.
	_, w, h, err = FitLayout(got, map[string]Size{"%1": {60, 10}, "%2": {60, 10}}, "%1")
	if err != nil || w != 60 || h != 21 {
		t.Fatalf("both asked: %dx%d %v", w, h, err)
	}
}
