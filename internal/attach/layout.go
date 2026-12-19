package attach

// Direction selects how sessions are laid out.
type Direction int

// Split directions.
const (
	SplitNone       Direction = iota
	SplitHorizontal           // panes side by side
	SplitVertical             // panes stacked top to bottom
)

type rect struct {
	x int
	y int
	w int
	h int
}

type paneLayout struct {
	name    string
	content rect
}

type dividerLayout struct {
	rect     rect
	vertical bool // a vertical line for a horizontal split
}

type layout struct {
	ok       bool
	panes    []paneLayout
	status   rect
	dividers []dividerLayout
}

// layoutTree computes pane rectangles and dividers for the current terminal
// size. Leaves have no title bars. A full-width status line is reserved only
// when more than one pane is visible; a single pane uses the whole terminal.
func layoutTree(root *node, width, height int) layout {
	var l layout
	if root == nil || width < 1 || height < 1 {
		return l
	}
	bodyHeight := height
	if root.leafCount() > 1 {
		if height < 2 {
			return l
		}
		l.status = rect{x: 0, y: height - 1, w: width, h: 1}
		bodyHeight = height - 1
	}
	l.ok = true
	buildNodeLayout(root, rect{x: 0, y: 0, w: width, h: bodyHeight}, &l)
	if !l.ok {
		return layout{}
	}
	return l
}

func buildNodeLayout(n *node, area rect, l *layout) {
	if !l.ok {
		return
	}
	if n == nil {
		l.ok = false
		return
	}
	if n.isLeaf() {
		if area.w < 1 || area.h < 1 {
			l.ok = false
			return
		}
		l.panes = append(l.panes, paneLayout{name: n.name, content: area})
		return
	}
	k := len(n.children)
	if k == 0 {
		l.ok = false
		return
	}
	if k == 1 {
		buildNodeLayout(n.children[0], area, l)
		return
	}

	switch n.dir {
	case SplitHorizontal:
		avail := area.w - (k - 1)
		if avail < k {
			l.ok = false
			return
		}
		base, rem := avail/k, avail%k
		x := area.x
		for i, child := range n.children {
			w := base
			if i < rem {
				w++
			}
			if w < 1 {
				l.ok = false
				return
			}
			buildNodeLayout(child, rect{x: x, y: area.y, w: w, h: area.h}, l)
			if !l.ok {
				return
			}
			x += w
			if i < k-1 {
				l.dividers = append(l.dividers, dividerLayout{
					rect:     rect{x: x, y: area.y, w: 1, h: area.h},
					vertical: true,
				})
				x++
			}
		}
	case SplitVertical:
		avail := area.h - (k - 1)
		if avail < k {
			l.ok = false
			return
		}
		base, rem := avail/k, avail%k
		y := area.y
		for i, child := range n.children {
			h := base
			if i < rem {
				h++
			}
			if h < 1 {
				l.ok = false
				return
			}
			buildNodeLayout(child, rect{x: area.x, y: y, w: area.w, h: h}, l)
			if !l.ok {
				return
			}
			y += h
			if i < k-1 {
				l.dividers = append(l.dividers, dividerLayout{
					rect:     rect{x: area.x, y: y, w: area.w, h: 1},
					vertical: false,
				})
				y++
			}
		}
	default:
		l.ok = false
	}
}

// paneAt returns the index of the pane containing the terminal cell (x, y),
// or -1 when the cell is on a divider or outside the pane area.
func (l layout) paneAt(x, y int) int {
	if !l.ok {
		return -1
	}
	for i, p := range l.panes {
		r := p.content
		if x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h {
			return i
		}
	}
	return -1
}

// paneRect returns the content rectangle of the named pane.
func (l layout) paneRect(name string) (rect, bool) {
	for _, p := range l.panes {
		if p.name == name {
			return p.content, true
		}
	}
	return rect{}, false
}
