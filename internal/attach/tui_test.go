package attach

import (
	"bytes"
	"io"
	"reflect"
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"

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

func TestResizeSplitViewport(t *testing.T) {
	scr := uv.NewTerminalScreen(io.Discard, nil)
	scr.EnterAltScreen()
	scr.Resize(81, 25)
	ui := &tui{
		root:  newTree([]string{"a", "b"}, SplitHorizontal),
		width: 81, height: 25, screen: scr,
		sentSizes: map[string]sizePair{"a": {40, 24}, "b": {40, 24}},
	}
	for _, size := range []sizePair{{81, 25}, {0, 25}, {81, 0}} {
		if err := ui.resize(size.cols, size.rows, nil); err != nil || ui.dirty {
			t.Fatalf("unexpected redraw for %+v: %v", size, err)
		}
	}
	// A temporary undersized viewport must not resize the sessions. Returning
	// to the original size must repaint even though no daemon update is due.
	for _, size := range []sizePair{{2, 1}, {81, 25}} {
		if err := ui.resize(size.cols, size.rows, nil); err != nil || !ui.dirty {
			t.Fatalf("expected redraw for %+v: %v", size, err)
		}
		if err := ui.draw(); err != nil {
			t.Fatal(err)
		}
		if scr.Width() != size.cols || scr.Height() != size.rows {
			t.Fatalf("screen = %dx%d, want %+v", scr.Width(), scr.Height(), size)
		}
		ui.dirty = false
	}
	if got := scr.CellAt(40, 0).Content; got != "\u2502" {
		t.Errorf("missing divider after restore: %q", got)
	}
}

func TestIncrementalPaneOutput(t *testing.T) {
	t.Setenv("WT_SESSION", "test")
	t.Setenv("TRM_FULL_REDRAW", "")
	var out bytes.Buffer
	scr := uv.NewTerminalScreen(&out, nil)
	scr.SetSynchronizedUpdates(true)
	scr.EnterAltScreen()
	snapshot := func(text string) protocol.Snapshot {
		snap := protocol.Snapshot{Rows: 1, Cols: len(text)}
		for _, r := range text {
			snap.Cells = append(snap.Cells, protocol.Cell{Content: string(r), Width: 1})
		}
		return snap
	}
	ui := &tui{root: newTree([]string{"a", "b"}, SplitHorizontal), width: 61, height: 8, screen: scr, fullRedraw: fullRedrawEnabled(), snapshots: map[string]protocol.Snapshot{"a": snapshot("stable"), "b": snapshot("old")}}
	draw := func() string {
		out.Reset()
		if err := ui.draw(); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	if initial := draw(); !strings.Contains(initial, "stable") {
		t.Fatalf("missing first pane: %q", initial)
	}
	ui.snapshots["b"] = snapshot("X")
	delta := draw()
	if !strings.Contains(delta, "X") || strings.Contains(delta, "stable") || strings.Contains(delta, "\x1b[2J") || strings.Contains(delta, "trm") {
		t.Fatalf("expected only the changed pane: %q", delta)
	}
	if scr.CellAt(32, 0).Content != " " || scr.CellAt(33, 0).Content != " " {
		t.Fatal("shorter snapshot left stale text")
	}
	if got := draw(); got != "" {
		t.Fatalf("unchanged frame wrote %q", got)
	}
}

func TestDetachPaneKeepsOtherPanes(t *testing.T) {
	ui := &tui{root: newTree([]string{"a", "b", "c"}, SplitHorizontal), focus: "b", snapshots: map[string]protocol.Snapshot{"a": {Name: "a"}, "b": {Name: "b"}, "c": {Name: "c"}}, sentSizes: map[string]sizePair{"a": {}, "b": {}, "c": {}}}
	if ui.detachPane("b") {
		t.Fatal("detaching one pane should keep attach screen")
	}
	if got := ui.root.leafNames(); len(got) != 2 || got[0] != "a" || got[1] != "c" {
		t.Fatalf("panes=%v", got)
	}
	if ui.focus != "c" {
		t.Fatalf("focus=%q, want c", ui.focus)
	}
	if _, ok := ui.snapshots["b"]; ok {
		t.Fatal("detached snapshot remains")
	}
	if ui.detachPane("a") || ui.root == nil {
		t.Fatal("detaching a remaining pane should keep screen")
	}
	if !ui.detachPane("c") || ui.root != nil {
		t.Fatal("detaching last pane should close screen")
	}
}
