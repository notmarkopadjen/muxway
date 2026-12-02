package tmux

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// A window layout as tmux writes it: "b25d,100x30,0,0{50x30,0,0,3,49x30,51,0,4}"
// is a checksum, then cells of "WxH,X,Y" that are a pane (",id") or a
// split with children in {...} (side by side) or [...] (stacked). When
// a window changes size, tmux resizes the cells without keeping their
// proportions; ScaleLayout keeps them, so a window fitted to a browser
// looks like the one at the host.

type layoutCell struct {
	w, h, x, y int
	id         int  // pane id number, for a pane
	kind       byte // 0 pane, '{' side by side, '[' stacked
	children   []*layoutCell
}

type layoutParser struct {
	s string
	i int
}

func (p *layoutParser) number() (int, error) {
	start := p.i
	for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
		p.i++
	}
	if start == p.i {
		return 0, fmt.Errorf("layout: number expected at %d", start)
	}
	return strconv.Atoi(p.s[start:p.i])
}

func (p *layoutParser) take(c byte) error {
	if p.i >= len(p.s) || p.s[p.i] != c {
		return fmt.Errorf("layout: %q expected at %d", c, p.i)
	}
	p.i++
	return nil
}

func (p *layoutParser) cell() (*layoutCell, error) {
	c := &layoutCell{}
	var err error
	if c.w, err = p.number(); err != nil {
		return nil, err
	}
	if err = p.take('x'); err != nil {
		return nil, err
	}
	if c.h, err = p.number(); err != nil {
		return nil, err
	}
	if err = p.take(','); err != nil {
		return nil, err
	}
	if c.x, err = p.number(); err != nil {
		return nil, err
	}
	if err = p.take(','); err != nil {
		return nil, err
	}
	if c.y, err = p.number(); err != nil {
		return nil, err
	}
	if p.i < len(p.s) && (p.s[p.i] == '{' || p.s[p.i] == '[') {
		c.kind = p.s[p.i]
		closer := byte('}')
		if c.kind == '[' {
			closer = ']'
		}
		p.i++
		for {
			child, err := p.cell()
			if err != nil {
				return nil, err
			}
			c.children = append(c.children, child)
			if p.i < len(p.s) && p.s[p.i] == ',' {
				p.i++
				continue
			}
			break
		}
		if err = p.take(closer); err != nil {
			return nil, err
		}
		if len(c.children) < 2 {
			return nil, fmt.Errorf("layout: a split with one child")
		}
		return c, nil
	}
	if err = p.take(','); err != nil {
		return nil, err
	}
	if c.id, err = p.number(); err != nil {
		return nil, err
	}
	return c, nil
}

func parseLayout(layout string) (*layoutCell, error) {
	comma := strings.IndexByte(layout, ',')
	if comma != 4 {
		return nil, fmt.Errorf("layout: no checksum")
	}
	p := &layoutParser{s: layout[comma+1:]}
	root, err := p.cell()
	if err != nil {
		return nil, err
	}
	if p.i != len(p.s) {
		return nil, fmt.Errorf("layout: trailing characters")
	}
	return root, nil
}

// layoutChecksum is tmux's: a rotating 16-bit sum over the layout body.
func layoutChecksum(body string) uint16 {
	var csum uint16
	for i := 0; i < len(body); i++ {
		csum = (csum >> 1) + ((csum & 1) << 15)
		csum += uint16(body[i])
	}
	return csum
}

func (c *layoutCell) write(b *strings.Builder) {
	fmt.Fprintf(b, "%dx%d,%d,%d", c.w, c.h, c.x, c.y)
	if c.kind == 0 {
		fmt.Fprintf(b, ",%d", c.id)
		return
	}
	b.WriteByte(c.kind)
	for i, child := range c.children {
		if i > 0 {
			b.WriteByte(',')
		}
		child.write(b)
	}
	if c.kind == '{' {
		b.WriteByte('}')
	} else {
		b.WriteByte(']')
	}
}

func (c *layoutCell) String() string {
	var b strings.Builder
	c.write(&b)
	body := b.String()
	return fmt.Sprintf("%04x,%s", layoutChecksum(body), body)
}

// share splits total among parts in proportion to weights, every part at
// least one, the remainder to the largest fractions first.
func share(weights []int, total int) ([]int, error) {
	n := len(weights)
	if total < n {
		return nil, fmt.Errorf("layout: %d cells do not fit in %d", n, total)
	}
	sum := 0
	for _, w := range weights {
		sum += w
	}
	if sum == 0 {
		sum = 1
	}
	out := make([]int, n)
	type rest struct {
		i    int
		frac float64
	}
	rests := make([]rest, n)
	given := 0
	for i, w := range weights {
		exact := float64(w) * float64(total) / float64(sum)
		out[i] = int(exact)
		if out[i] < 1 {
			out[i] = 1
		}
		rests[i] = rest{i, exact - float64(int(exact))}
		given += out[i]
	}
	sort.SliceStable(rests, func(a, b int) bool { return rests[a].frac > rests[b].frac })
	for k := 0; given < total; k = (k + 1) % n {
		out[rests[k].i]++
		given++
	}
	for k := 0; given > total; k = (k + 1) % n {
		if out[rests[n-1-k].i] > 1 {
			out[rests[n-1-k].i]--
			given--
		}
	}
	return out, nil
}

// scale sets the cell to w×h at x,y and lays its children out inside in
// their old proportions, one line or column between neighbours.
func (c *layoutCell) scale(w, h, x, y int) error {
	c.w, c.h, c.x, c.y = w, h, x, y
	if c.kind == 0 {
		return nil
	}
	n := len(c.children)
	weights := make([]int, n)
	for i, child := range c.children {
		if c.kind == '{' {
			weights[i] = child.w
		} else {
			weights[i] = child.h
		}
	}
	total := h - (n - 1)
	if c.kind == '{' {
		total = w - (n - 1)
	}
	sizes, err := share(weights, total)
	if err != nil {
		return err
	}
	at := 0
	for i, child := range c.children {
		if c.kind == '{' {
			err = child.scale(sizes[i], h, x+at, y)
		} else {
			err = child.scale(w, sizes[i], x, y+at)
		}
		if err != nil {
			return err
		}
		at += sizes[i] + 1
	}
	return nil
}

// least is the smallest size the cell can be laid out in with every pane
// at the floor: along a split's axis the parts and a line between each
// two, across it the largest part.
func (c *layoutCell) least() (int, int) {
	if c.kind == 0 {
		return floorCols, floorRows
	}
	w, h := 0, 0
	for _, child := range c.children {
		cw, ch := child.least()
		if c.kind == '{' {
			w += cw
			h = max(h, ch)
		} else {
			w = max(w, cw)
			h += ch
		}
	}
	if c.kind == '{' {
		w += len(c.children) - 1
	} else {
		h += len(c.children) - 1
	}
	return w, h
}

// scaleFloor is scale with the floor kept: a part that would go under
// what its panes need takes the difference from the parts with room,
// the roomiest first. A cell too small for its floors is laid out as
// scale would; the caller sizes the window to least first.
func (c *layoutCell) scaleFloor(w, h, x, y int) error {
	c.w, c.h, c.x, c.y = w, h, x, y
	if c.kind == 0 {
		return nil
	}
	n := len(c.children)
	weights := make([]int, n)
	least := make([]int, n)
	for i, child := range c.children {
		lw, lh := child.least()
		if c.kind == '{' {
			weights[i], least[i] = child.w, lw
		} else {
			weights[i], least[i] = child.h, lh
		}
	}
	total := h - (n - 1)
	if c.kind == '{' {
		total = w - (n - 1)
	}
	sizes, err := share(weights, total)
	if err != nil {
		return err
	}
	for i := range sizes {
		for sizes[i] < least[i] {
			j := -1
			for k := range sizes {
				if k != i && sizes[k] > least[k] && (j < 0 || sizes[k]-least[k] > sizes[j]-least[j]) {
					j = k
				}
			}
			if j < 0 {
				break
			}
			sizes[j]--
			sizes[i]++
		}
	}
	at := 0
	for i, child := range c.children {
		if c.kind == '{' {
			err = child.scaleFloor(sizes[i], h, x+at, y)
		} else {
			err = child.scaleFloor(w, sizes[i], x, y+at)
		}
		if err != nil {
			return err
		}
		at += sizes[i] + 1
	}
	return nil
}

// fits says every pane of the cell still has a column and a row.
func (c *layoutCell) fits() bool {
	if c.kind == 0 {
		return c.w > 0 && c.h > 0
	}
	for _, child := range c.children {
		if !child.fits() {
			return false
		}
	}
	return true
}

// A fit reads the layout as cells that are rigid or elastic on an axis:
// a pane a client asked for is rigid at the size asked, a pane nobody
// asked for is elastic — it keeps the size it has while nothing presses
// on it, and gives or takes what its neighbours' asks need. A split
// along its own axis is elastic when any child is (the slack goes
// there); across its axis, when every child is, since a change there
// reaches every one of them.
type fitPlan struct {
	cell               *layoutCell
	kids               []*fitPlan
	prefW, prefH       int
	leastW, leastH     int
	elasticW, elasticH bool
	// The cell holds the pane asked for last, whose size wins where two
	// asks cannot both be had.
	hasLast bool
}

// planFit reads a cell: what it would like to be, and where a change
// can be absorbed without disturbing an ask.
func planFit(c *layoutCell, asks map[string]Size, last string) *fitPlan {
	p := &fitPlan{cell: c}
	p.leastW, p.leastH = c.least()
	if c.kind == 0 {
		id := "%" + strconv.Itoa(c.id)
		p.hasLast = id == last
		if sz, ok := asks[id]; ok {
			p.prefW, p.prefH = max(floorCols, sz.Cols), max(floorRows, sz.Rows)
			return p
		}
		p.elasticW, p.elasticH = true, true
		p.prefW, p.prefH = max(floorCols, c.w), max(floorRows, c.h)
		return p
	}
	sumW, sumH := 0, 0
	anyW, allW, anyH, allH := false, true, false, true
	for _, child := range c.children {
		k := planFit(child, asks, last)
		p.kids = append(p.kids, k)
		p.hasLast = p.hasLast || k.hasLast
		sumW, sumH = sumW+k.prefW, sumH+k.prefH
		anyW, allW = anyW || k.elasticW, allW && k.elasticW
		anyH, allH = anyH || k.elasticH, allH && k.elasticH
	}
	gap := len(c.children) - 1
	if c.kind == '{' {
		p.elasticW, p.elasticH = anyW, allH
		p.prefW = sumW + gap
		if p.elasticW {
			// An elastic child can take what the asks do not need, so the
			// cell keeps the size it has rather than shrinking under them.
			p.prefW = max(p.prefW, c.w)
		}
		p.prefH = acrossPref(p.kids, c.h, false)
	} else {
		p.elasticW, p.elasticH = allW, anyH
		p.prefH = sumH + gap
		if p.elasticH {
			p.prefH = max(p.prefH, c.h)
		}
		p.prefW = acrossPref(p.kids, c.w, true)
	}
	return p
}

// acrossPref is the size a split would like across its own axis, which
// every child shares: the last ask's, else the largest of the asks,
// else the size the cell has; never under what a child needs at the
// floor. `width` reads the children's widths, otherwise their heights.
func acrossPref(kids []*fitPlan, cur int, width bool) int {
	pref := func(k *fitPlan) int {
		if width {
			return k.prefW
		}
		return k.prefH
	}
	elastic := func(k *fitPlan) bool {
		if width {
			return k.elasticW
		}
		return k.elasticH
	}
	least := func(k *fitPlan) int {
		if width {
			return k.leastW
		}
		return k.leastH
	}
	v := 0
	for _, k := range kids {
		if k.hasLast && !elastic(k) {
			v = pref(k)
		}
	}
	if v == 0 {
		for _, k := range kids {
			if !elastic(k) {
				v = max(v, pref(k))
			}
		}
	}
	if v == 0 {
		v = cur
		for _, k := range kids {
			v = max(v, pref(k))
		}
	}
	for _, k := range kids {
		v = max(v, least(k))
	}
	return v
}

// place lays the cell out at w×h at x,y: along a split's axis its
// children take the sizes they would like, the difference going to the
// elastic ones (to every one of them where none is), and across it they
// all take the cell's own size, a line or a column between neighbours.
func (p *fitPlan) place(w, h, x, y int) error {
	c := p.cell
	c.w, c.h, c.x, c.y = w, h, x, y
	if c.kind == 0 {
		return nil
	}
	n := len(p.kids)
	want, floor := make([]int, n), make([]int, n)
	give := make([]bool, n)
	total := h - (n - 1)
	if c.kind == '{' {
		total = w - (n - 1)
	}
	for i, k := range p.kids {
		if c.kind == '{' {
			want[i], floor[i], give[i] = k.prefW, k.leastW, k.elasticW
		} else {
			want[i], floor[i], give[i] = k.prefH, k.leastH, k.elasticH
		}
	}
	sizes, err := spread(want, floor, give, total)
	if err != nil {
		return err
	}
	at := 0
	for i, k := range p.kids {
		if c.kind == '{' {
			err = k.place(sizes[i], h, x+at, y)
		} else {
			err = k.place(w, sizes[i], x, y+at)
		}
		if err != nil {
			return err
		}
		at += sizes[i] + 1
	}
	return nil
}

// spread gives each part the size it wants and the difference to the
// parts that may give or take (the elastic ones, or every part where
// none may), never leaving a part under its floor. A total under the
// floors gives every part its floor, as scaleFloor does: the caller
// sizes the window to least first, so it does not come to that.
func spread(want, floor []int, give []bool, total int) ([]int, error) {
	n := len(want)
	if n == 0 {
		return nil, fmt.Errorf("layout: a split with no children")
	}
	if total < n {
		return nil, fmt.Errorf("layout: %d cells do not fit in %d", n, total)
	}
	sizes := make([]int, n)
	sum := 0
	for i, v := range want {
		sizes[i] = max(v, floor[i])
		sum += sizes[i]
	}
	if d := total - sum; d != 0 {
		// Who gives or takes: the elastic parts, or all of them when the
		// asks alone cannot fill the cell and somebody has to.
		at := []int{}
		for i := range sizes {
			if give[i] {
				at = append(at, i)
			}
		}
		if len(at) == 0 {
			for i := range sizes {
				at = append(at, i)
			}
		}
		weights, had := make([]int, len(at)), 0
		for j, i := range at {
			weights[j] = sizes[i]
			had += sizes[i]
		}
		if had+d < len(at) {
			// Not even a column each: every part takes its floor and the
			// cell overflows, which is what the floor is there to say.
			for _, i := range at {
				sizes[i] = floor[i]
			}
		} else if out, err := share(weights, had+d); err == nil {
			for j, i := range at {
				sizes[i] = out[j]
			}
		}
	}
	// The floor again, now that the difference has moved: a part under it
	// takes from the part with the most room to spare.
	for i := range sizes {
		for sizes[i] < floor[i] {
			j := -1
			for k := range sizes {
				if k != i && sizes[k] > floor[k] && (j < 0 || sizes[k]-floor[k] > sizes[j]-floor[j]) {
					j = k
				}
			}
			if j < 0 {
				break
			}
			sizes[j]--
			sizes[i]++
		}
	}
	return sizes, nil
}

// FitLayout is the layout, and the window size, that give the panes a
// client asked for the sizes it asked, the panes nobody asked for what
// is left (never under the floor), and the pane asked for last its own
// size where two asks cannot both be had. The shape is untouched: the
// same splits in the same order, only sizes. The window that comes back
// is what the asks need, never what an earlier fit left behind, so the
// same asks always give the same window however often, and in whatever
// order, they are sent.
func FitLayout(layout string, asks map[string]Size, last string) (string, int, int, error) {
	root, err := parseLayout(layout)
	if err != nil {
		return "", 0, 0, err
	}
	p := planFit(root, asks, last)
	w, h := max(p.prefW, p.leastW), max(p.prefH, p.leastH)
	if err := p.place(w, h, 0, 0); err != nil {
		return "", 0, 0, err
	}
	return root.String(), w, h, nil
}

// LeastLayout is the smallest window the layout fits in with every pane
// at the floor.
func LeastLayout(layout string) (int, int, error) {
	root, err := parseLayout(layout)
	if err != nil {
		return 0, 0, err
	}
	w, h := root.least()
	return w, h, nil
}

// LayoutPanes lists the pane ids a layout names, as "%<n>", sorted.
func LayoutPanes(layout string) ([]string, error) {
	root, err := parseLayout(layout)
	if err != nil {
		return nil, err
	}
	var ids []string
	var walk func(c *layoutCell)
	walk = func(c *layoutCell) {
		if c.kind == 0 {
			ids = append(ids, "%"+strconv.Itoa(c.id))
			return
		}
		for _, child := range c.children {
			walk(child)
		}
	}
	walk(root)
	sort.Strings(ids)
	return ids, nil
}

// ScaleLayout is the layout at w×h with every split in its old proportions.
func ScaleLayout(layout string, w, h int) (string, error) {
	root, err := parseLayout(layout)
	if err != nil {
		return "", err
	}
	if err := root.scale(w, h, 0, 0); err != nil {
		return "", err
	}
	return root.String(), nil
}

// layoutOrder is the layout's pane ids, as "%<n>", in the order tmux fills
// its places: depth first.
func layoutOrder(root *layoutCell) []string {
	if root.kind == 0 {
		return []string{"%" + strconv.Itoa(root.id)}
	}
	var ids []string
	for _, child := range root.children {
		ids = append(ids, layoutOrder(child)...)
	}
	return ids
}

func sameShape(a, b *layoutCell) bool {
	if a.kind != b.kind || len(a.children) != len(b.children) {
		return false
	}
	if a.kind == 0 {
		return a.id == b.id
	}
	for i := range a.children {
		if !sameShape(a.children[i], b.children[i]) {
			return false
		}
	}
	return true
}

// SameShape is whether two layouts have the same splits with the same panes
// in the same places, sizes aside. A layout that does not parse has no shape.
func SameShape(a, b string) bool {
	ra, err := parseLayout(a)
	if err != nil {
		return false
	}
	rb, err := parseLayout(b)
	if err != nil {
		return false
	}
	return sameShape(ra, rb)
}
