package attach

import (
	"reflect"
	"testing"
)

func TestNewTree(t *testing.T) {
	if got := newTree([]string{"a"}, SplitNone); got == nil || !got.isLeaf() || got.name != "a" {
		t.Errorf("single newTree = %+v", got)
	}
	root := newTree([]string{"a", "b", "c"}, SplitNone)
	if root == nil || root.isLeaf() || root.dir != SplitVertical {
		t.Fatalf("multi newTree default = %+v", root)
	}
	if got := root.leafNames(); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Errorf("leafNames = %v", got)
	}
}

func TestReplaceLeaf(t *testing.T) {
	root, ok := replaceLeaf(newLeaf("main"), "main", SplitHorizontal, []string{"a", "b"})
	if !ok {
		t.Fatal("replaceLeaf failed")
	}
	if got := root.leafNames(); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("leaves = %v, want [a b]", got)
	}
	if root.isLeaf() || root.dir != SplitHorizontal {
		t.Errorf("root = %+v, want horizontal split", root)
	}

	root, ok = replaceLeaf(root, "a", SplitNone, []string{"only"})
	if !ok {
		t.Fatal("single-name replaceLeaf failed")
	}
	if got := root.leafNames(); !reflect.DeepEqual(got, []string{"only", "b"}) {
		t.Fatalf("leaves = %v, want [only b]", got)
	}
	if root.children[0].isLeaf() == false || root.children[0].name != "only" {
		t.Errorf("replaced child = %+v", root.children[0])
	}

	if _, ok := replaceLeaf(root, "missing", SplitVertical, []string{"x"}); ok {
		t.Error("replaceLeaf succeeded for missing focus")
	}
}

func TestRemoveLeafCollapses(t *testing.T) {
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
	// Removing "b" leaves the vertical child with just "c"; the outer tree
	// stays horizontal with two panes.
	root, removed := removeLeaf(root, "b")
	if !removed || !reflect.DeepEqual(root.leafNames(), []string{"a", "c"}) {
		t.Fatalf("after removing b: removed=%v leaves=%v", removed, root.leafNames())
	}
	// Removing "c" collapses the vertical node to nothing? It is removed from
	// the horizontal root, leaving only "a", which collapses the root to a leaf.
	root, removed = removeLeaf(root, "c")
	if !removed || root == nil || !root.isLeaf() || root.name != "a" {
		t.Fatalf("after removing c: removed=%v root=%+v", removed, root)
	}
	root, removed = removeLeaf(root, "a")
	if !removed || root != nil {
		t.Fatalf("after removing a: removed=%v root=%+v", removed, root)
	}
}
