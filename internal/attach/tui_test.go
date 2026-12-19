package attach

import (
	"reflect"
	"testing"

	"1503dev/trm/internal/protocol"
)

func TestApplyOpenReplacesFocusedPane(t *testing.T) {
	tui := &tui{
		root:      newLeaf("main"),
		focus:     "main",
		snapshots: map[string]protocol.Snapshot{"main": {Name: "main"}},
		sentSizes: map[string]sizePair{"main": {}},
	}
	tui.applyOpen(&protocol.Message{OpenNames: []string{"other"}})
	if got := tui.root.leafNames(); !reflect.DeepEqual(got, []string{"other"}) {
		t.Fatalf("leaves = %v, want [other]", got)
	}
	if !tui.root.isLeaf() || tui.root.name != "other" {
		t.Errorf("root = %+v, want leaf other", tui.root)
	}
	if tui.focus != "other" {
		t.Errorf("focus = %q, want other", tui.focus)
	}
	if _, ok := tui.snapshots["main"]; ok {
		t.Error("snapshot for replaced session was not removed")
	}
}

func TestApplyOpenMultipleTargetsSplitInPane(t *testing.T) {
	tui := &tui{root: newLeaf("main"), focus: "main"}
	tui.applyOpen(&protocol.Message{OpenNames: []string{"a", "b"}, Split: protocol.SplitHorizontal})
	if got := tui.root.leafNames(); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("leaves = %v, want [a b]", got)
	}
	if tui.root.isLeaf() || tui.root.dir != SplitHorizontal {
		t.Errorf("root = %+v, want horizontal split", tui.root)
	}
	if tui.focus != "a" {
		t.Errorf("focus = %q, want a", tui.focus)
	}

	// Replacing the focused leaf with a vertical split yields a mixed tree.
	tui.applyOpen(&protocol.Message{OpenNames: []string{"c", "d"}, Split: protocol.SplitVertical})
	if got := tui.root.leafNames(); !reflect.DeepEqual(got, []string{"c", "d", "b"}) {
		t.Fatalf("leaves = %v, want [c d b]", got)
	}
	if tui.root.dir != SplitHorizontal {
		t.Errorf("root dir = %v, want horizontal", tui.root.dir)
	}
	if sub := tui.root.children[0]; sub.isLeaf() || sub.dir != SplitVertical || len(sub.children) != 2 {
		t.Errorf("first child = %+v, want vertical split of c/d", sub)
	}
	if tui.focus != "c" {
		t.Errorf("focus = %q, want c", tui.focus)
	}
}

func TestApplyOpenMovesExistingTarget(t *testing.T) {
	tui := &tui{
		root:  newTree([]string{"a", "b"}, SplitHorizontal),
		focus: "a",
		snapshots: map[string]protocol.Snapshot{
			"a": {Name: "a"},
			"b": {Name: "b"},
		},
		sentSizes: map[string]sizePair{"a": {}, "b": {}},
	}
	tui.applyOpen(&protocol.Message{OpenNames: []string{"b"}})
	if got := tui.root.leafNames(); !reflect.DeepEqual(got, []string{"b"}) {
		t.Fatalf("leaves = %v, want [b]", got)
	}
	if tui.focus != "b" {
		t.Errorf("focus = %q, want b", tui.focus)
	}
	if _, ok := tui.snapshots["b"]; !ok {
		t.Error("snapshot for moved target b should be kept")
	}
	if _, ok := tui.snapshots["a"]; ok {
		t.Error("snapshot for replaced session a should be removed")
	}
}

func TestCycleFocus(t *testing.T) {
	tui := &tui{
		root: &node{
			dir: SplitHorizontal,
			children: []*node{
				newLeaf("a"),
				{dir: SplitVertical, children: []*node{newLeaf("b"), newLeaf("c")}},
			},
		},
		focus: "a",
	}
	tui.cycleFocus()
	if tui.focus != "b" {
		t.Fatalf("focus = %q, want b", tui.focus)
	}
	tui.cycleFocus()
	if tui.focus != "c" {
		t.Fatalf("focus = %q, want c", tui.focus)
	}
	tui.cycleFocus()
	if tui.focus != "a" {
		t.Fatalf("focus = %q, want wraparound to a", tui.focus)
	}
}

func TestApplyEndedMixedTree(t *testing.T) {
	tui := &tui{
		root: &node{
			dir: SplitHorizontal,
			children: []*node{
				newLeaf("a"),
				{dir: SplitVertical, children: []*node{newLeaf("b"), newLeaf("c")}},
			},
		},
		focus:     "b",
		snapshots: map[string]protocol.Snapshot{"b": {Name: "b"}},
		sentSizes: map[string]sizePair{"b": {}},
	}
	all := tui.applyEnded([]string{"b"})
	if all {
		t.Fatal("tree should still have panes")
	}
	if got := tui.root.leafNames(); !reflect.DeepEqual(got, []string{"a", "c"}) {
		t.Fatalf("leaves = %v", got)
	}
	if tui.focus != "c" {
		t.Errorf("focus = %q, want c", tui.focus)
	}
	if _, ok := tui.snapshots["b"]; ok {
		t.Error("snapshot for ended session was not deleted")
	}
	if len(tui.ended) != 1 || tui.ended[0] != "b" {
		t.Errorf("ended = %v", tui.ended)
	}

	if all = tui.applyEnded([]string{"a", "c"}); !all {
		t.Error("applyEnded should report all panes gone")
	}
	if tui.root != nil || tui.focus != "" {
		t.Errorf("root=%+v focus=%q after all ended", tui.root, tui.focus)
	}
}
