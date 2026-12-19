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
	parent   *node
	index    int   // child immediately before the divider
	sizes    []int // actual child extents, excluding dividers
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

	vertical := n.dir == SplitHorizontal
	pos, length := area.x, area.w
	if n.dir == SplitVertical {
		pos, length = area.y, area.h
	} else if !vertical {
		l.ok = false
		return
	}
	sizes := n.splitSizes(length - (k - 1))
	if sizes == nil {
		l.ok = false
		return
	}
	for i, child := range n.children {
		part := area
		if vertical {
			part.x, part.w = pos, sizes[i]
		} else {
			part.y, part.h = pos, sizes[i]
		}
		buildNodeLayout(child, part, l)
		if !l.ok || i == k-1 {
			return
		}
		pos += sizes[i]
		line := area
		if vertical {
			line.x, line.w = pos, 1
		} else {
			line.y, line.h = pos, 1
		}
		l.dividers = append(l.dividers, dividerLayout{
			rect: line, vertical: vertical, parent: n, index: i, sizes: sizes,
		})
		pos++
	}
}

// minExtent reserves one cell per leaf plus all dividers along the given axis.
func (n *node) minExtent(axis Direction) int {
	if n.isLeaf() {
		return 1
	}
	if n.dir == axis {
		size := len(n.children) - 1
		for _, child := range n.children {
			size += child.minExtent(axis)
		}
		return size
	}
	size := 0
	for _, child := range n.children {
		size = max(size, child.minExtent(axis))
	}
	return size
}

// splitSizes scales the last dragged proportions without overwriting them when
// a small viewport forces a child to its minimum. Round cumulative boundaries
// so the children always fill the available space exactly.
func (n *node) splitSizes(avail int) []int {
	k := len(n.children)
	sizes := make([]int, k)
	remaining := 0
	for i, child := range n.children {
		sizes[i] = child.minExtent(n.dir)
		remaining += sizes[i]
	}
	if avail < remaining {
		return nil
	}
	total := 0
	for _, w := range n.weights {
		total += w
	}
	used, prefix := 0, 0
	for i, minimum := range sizes {
		remaining -= minimum
		end := (i+1)*(avail/k) + min(i+1, avail%k)
		if total > 0 {
			prefix += n.weights[i]
			end = (prefix*avail + total/2) / total
		}
		end = min(max(end, used+minimum), avail-remaining)
		sizes[i] = end - used
		used = end
	}
	return sizes
}

// move transfers cells only between the two children touching the divider.
func (d *dividerLayout) move(x, y int) bool {
	pos, target := &d.rect.y, y
	if d.vertical {
		pos, target = &d.rect.x, x
	}
	n, i := d.parent, d.index
	lo := n.children[i].minExtent(n.dir) - d.sizes[i]
	hi := d.sizes[i+1] - n.children[i+1].minExtent(n.dir)
	delta := min(max(target-*pos, lo), hi)
	if delta == 0 {
		return false
	}
	*pos += delta
	d.sizes[i] += delta
	d.sizes[i+1] -= delta
	n.weights = d.sizes
	return true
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
