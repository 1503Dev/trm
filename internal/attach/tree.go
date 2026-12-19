package attach

// node is a pane layout tree node. A leaf has a non-empty name; an internal
// node has a split direction and one or more children.
type node struct {
	name     string
	dir      Direction
	children []*node
	weights  []int // child sizes at the last drag; nil means equal shares
}

func (n *node) isLeaf() bool {
	return n != nil && n.name != ""
}

func newLeaf(name string) *node {
	return &node{name: name}
}

// newTree builds the initial tree for a direct attach. A single session is one
// leaf; several sessions become children of one split.
func newTree(names []string, dir Direction) *node {
	if len(names) == 0 {
		return nil
	}
	if len(names) == 1 {
		return newLeaf(names[0])
	}
	if dir != SplitHorizontal && dir != SplitVertical {
		dir = SplitVertical
	}
	children := make([]*node, len(names))
	for i, name := range names {
		children[i] = newLeaf(name)
	}
	return &node{dir: dir, children: children}
}

func (n *node) leafCount() int {
	if n == nil {
		return 0
	}
	if n.isLeaf() {
		return 1
	}
	total := 0
	for _, child := range n.children {
		total += child.leafCount()
	}
	return total
}

func (n *node) contains(name string) bool {
	if n == nil {
		return false
	}
	if n.isLeaf() {
		return n.name == name
	}
	for _, child := range n.children {
		if child.contains(name) {
			return true
		}
	}
	return false
}

func collectLeafNames(n *node, out *[]string) {
	if n == nil {
		return
	}
	if n.isLeaf() {
		*out = append(*out, n.name)
		return
	}
	for _, child := range n.children {
		collectLeafNames(child, out)
	}
}

// leafNames returns the session names in visual (depth-first) order.
func (n *node) leafNames() []string {
	var names []string
	collectLeafNames(n, &names)
	return names
}

// replaceLeaf replaces the leaf named focus with one leaf per name in names.
// Several names become one split node in dir; a single name becomes that leaf.
func replaceLeaf(n *node, focus string, dir Direction, names []string) (*node, bool) {
	if n == nil || len(names) == 0 {
		return n, false
	}
	if n.isLeaf() {
		if n.name != focus {
			return n, false
		}
		if len(names) == 1 {
			return newLeaf(names[0]), true
		}
		if dir != SplitHorizontal && dir != SplitVertical {
			dir = SplitVertical
		}
		children := make([]*node, len(names))
		for i, name := range names {
			children[i] = newLeaf(name)
		}
		return &node{dir: dir, children: children}, true
	}
	for i, child := range n.children {
		if next, ok := replaceLeaf(child, focus, dir, names); ok {
			n.children[i] = next
			return n, true
		}
	}
	return n, false
}

// removeLeaf removes the named leaf and collapses split nodes left with a
// single child.
func removeLeaf(n *node, name string) (*node, bool) {
	if n == nil {
		return nil, false
	}
	if n.isLeaf() {
		if n.name == name {
			return nil, true
		}
		return n, false
	}
	children := make([]*node, 0, len(n.children))
	removed := false
	for i, child := range n.children {
		next, ok := removeLeaf(child, name)
		if ok {
			removed = true
		}
		if next != nil {
			if n.weights != nil {
				n.weights[len(children)] = n.weights[i]
			}
			children = append(children, next)
		}
	}
	if !removed {
		return n, false
	}
	switch len(children) {
	case 0:
		return nil, true
	case 1:
		return children[0], true
	default:
		n.children = children
		if n.weights != nil {
			n.weights = n.weights[:len(children)]
		}
		return n, true
	}
}
