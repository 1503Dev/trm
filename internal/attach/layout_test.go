package attach

import "testing"

func TestLayoutSingle(t *testing.T) {
	l := layoutTree(newLeaf("a"), 80, 24)
	if !l.ok {
		t.Fatal("single pane layout is not ok")
	}
	if len(l.panes) != 1 || l.panes[0].name != "a" {
		t.Fatalf("panes = %+v", l.panes)
	}
	if got := l.panes[0].content; got != (rect{x: 0, y: 0, w: 80, h: 24}) {
		t.Errorf("content = %+v", got)
	}
	if got := l.status; got != (rect{}) {
		t.Errorf("status = %+v, want hidden", got)
	}
}

func TestLayoutHorizontal(t *testing.T) {
	l := layoutTree(newTree([]string{"a", "b"}, SplitHorizontal), 80, 24)
	if !l.ok {
		t.Fatal("horizontal layout is not ok")
	}
	if len(l.panes) != 2 || len(l.dividers) != 1 {
		t.Fatalf("panes=%d dividers=%d", len(l.panes), len(l.dividers))
	}
	left, right := l.panes[0].content, l.panes[1].content
	if left.w+right.w != 79 {
		t.Errorf("pane widths = %d + %d, want 79", left.w, right.w)
	}
	if left.y != 0 || left.h != 23 {
		t.Errorf("content rect = %+v, want y=0 h=23", left)
	}
	if d := l.dividers[0]; d.rect != (rect{x: 40, y: 0, w: 1, h: 23}) || !d.vertical {
		t.Errorf("divider = %+v", d)
	}
}

func TestLayoutVertical(t *testing.T) {
	l := layoutTree(newTree([]string{"a", "b"}, SplitVertical), 80, 24)
	if !l.ok {
		t.Fatal("vertical layout is not ok")
	}
	if len(l.panes) != 2 || len(l.dividers) != 1 {
		t.Fatalf("panes=%d dividers=%d", len(l.panes), len(l.dividers))
	}
	top, bottom := l.panes[0].content, l.panes[1].content
	if top.h != 11 || bottom.h != 11 {
		t.Errorf("content heights = %d, %d, want 11, 11", top.h, bottom.h)
	}
	if top.y != 0 || bottom.y != 12 {
		t.Errorf("content y = %d, %d, want 0, 12", top.y, bottom.y)
	}
	if d := l.dividers[0]; d.rect != (rect{x: 0, y: 11, w: 80, h: 1}) || d.vertical {
		t.Errorf("divider = %+v", d)
	}
}

func TestLayoutMixed(t *testing.T) {
	// Horizontal root: leaf "a" beside a vertical split of "b" and "c".
	root := &node{
		dir: SplitHorizontal,
		children: []*node{
			newLeaf("a"),
			{
				dir:      SplitVertical,
				children: []*node{newLeaf("b"), newLeaf("c")},
			},
		},
	}
	l := layoutTree(root, 80, 24)
	if !l.ok {
		t.Fatal("mixed layout is not ok")
	}
	names := []string{}
	for _, p := range l.panes {
		names = append(names, p.name)
	}
	if len(names) != 3 || names[0] != "a" || names[1] != "b" || names[2] != "c" {
		t.Fatalf("pane order = %v", names)
	}
	// Root: 80 cols with one divider -> 40 / 39. Right side: 23 rows with one
	// divider -> 11 / 11.
	if l.panes[0].content != (rect{x: 0, y: 0, w: 40, h: 23}) {
		t.Errorf("a = %+v", l.panes[0].content)
	}
	if l.panes[1].content != (rect{x: 41, y: 0, w: 39, h: 11}) {
		t.Errorf("b = %+v", l.panes[1].content)
	}
	if l.panes[2].content != (rect{x: 41, y: 12, w: 39, h: 11}) {
		t.Errorf("c = %+v", l.panes[2].content)
	}
	if len(l.dividers) != 2 {
		t.Fatalf("dividers = %d, want 2", len(l.dividers))
	}
	var sawVertical, sawHorizontal bool
	for _, d := range l.dividers {
		if d.vertical {
			sawVertical = true
		} else {
			sawHorizontal = true
		}
	}
	if !sawVertical || !sawHorizontal {
		t.Errorf("mixed dividers = %+v", l.dividers)
	}
}

func TestLayoutTooSmall(t *testing.T) {
	cases := []struct {
		name string
		root *node
		w, h int
		ok   bool
	}{
		{"nil root", nil, 80, 24, false},
		{"single 1x2", newLeaf("a"), 1, 2, true},
		{"single 1x1", newLeaf("a"), 1, 1, true},
		{"single height 1", newLeaf("a"), 80, 1, true},
		{"horizontal width 2", newTree([]string{"a", "b"}, SplitHorizontal), 2, 24, false},
		{"vertical height 3", newTree([]string{"a", "b"}, SplitVertical), 80, 3, false},
		{"horizontal height 2", newTree([]string{"a", "b"}, SplitHorizontal), 80, 2, true},
		{"vertical height 4", newTree([]string{"a", "b"}, SplitVertical), 80, 4, true},
		{
			"invalid inner direction",
			&node{dir: SplitNone, children: []*node{newLeaf("a"), newLeaf("b")}},
			80, 24, false,
		},
	}
	for _, tc := range cases {
		l := layoutTree(tc.root, tc.w, tc.h)
		if l.ok != tc.ok {
			t.Errorf("%s: layoutTree(%dx%d).ok = %v, want %v", tc.name, tc.w, tc.h, l.ok, tc.ok)
		}
	}
}

func TestLayoutSingleUsesBottomRow(t *testing.T) {
	l := layoutTree(newLeaf("a"), 80, 24)
	if got := l.paneAt(0, 23); got != 0 {
		t.Errorf("single paneAt(0,23) = %d, want 0", got)
	}
	if got := l.paneAt(0, 24); got != -1 {
		t.Errorf("single paneAt(0,24) = %d, want -1", got)
	}
}

func TestLayoutPaneAt(t *testing.T) {
	h := layoutTree(newTree([]string{"a", "b"}, SplitHorizontal), 80, 24)
	if got := h.paneAt(0, 0); got != 0 {
		t.Errorf("horizontal paneAt(0,0) = %d, want 0", got)
	}
	if got := h.paneAt(40, 0); got != -1 {
		t.Errorf("horizontal paneAt(40,0) = %d, want -1 (divider)", got)
	}
	if got := h.paneAt(41, 22); got != 1 {
		t.Errorf("horizontal paneAt(41,22) = %d, want 1", got)
	}
	if got := h.paneAt(0, 23); got != -1 {
		t.Errorf("horizontal paneAt(0,23) = %d, want -1 (status)", got)
	}

	v := layoutTree(newTree([]string{"a", "b"}, SplitVertical), 80, 24)
	if got := v.paneAt(0, 0); got != 0 {
		t.Errorf("vertical paneAt(0,0) = %d, want 0", got)
	}
	if got := v.paneAt(0, 11); got != -1 {
		t.Errorf("vertical paneAt(0,11) = %d, want -1 (divider)", got)
	}
	if got := v.paneAt(79, 12); got != 1 {
		t.Errorf("vertical paneAt(79,12) = %d, want 1", got)
	}
	if got := v.paneAt(80, 0); got != -1 {
		t.Errorf("vertical paneAt(80,0) = %d, want -1", got)
	}
}
