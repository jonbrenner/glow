package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func TestFlattenStashTree(t *testing.T) {
	mds := []*markdown{
		{localPath: "a.md", Note: "a.md"},
		{localPath: "docs/api/ref.md", Note: "docs/api/ref.md"},
		{localPath: "docs/guide.md", Note: "docs/guide.md"},
		{localPath: "notes/todo.md", Note: "notes/todo.md"},
	}

	rows := flattenStashTree(buildStashTree(mds).children, map[string]bool{}, false, nil)

	got := make([]string, 0, len(rows))
	for _, row := range rows {
		got = append(got, row.path)
	}

	want := []string{
		"a.md",
		"docs",
		"docs/api",
		"docs/api/ref.md",
		"docs/guide.md",
		"notes",
		"notes/todo.md",
	}

	if len(got) != len(want) {
		t.Fatalf("expected %d rows, got %d", len(want), len(got))
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expected row %d to be %q, got %q", i, want[i], got[i])
		}
	}

	if rows[1].fileCount != 2 {
		t.Fatalf("expected docs to report 2 files, got %d", rows[1].fileCount)
	}
}

func TestFlattenStashTreeCollapse(t *testing.T) {
	mds := []*markdown{
		{localPath: "a.md", Note: "a.md"},
		{localPath: "docs/api/ref.md", Note: "docs/api/ref.md"},
		{localPath: "docs/guide.md", Note: "docs/guide.md"},
		{localPath: "notes/todo.md", Note: "notes/todo.md"},
	}

	rows := flattenStashTree(buildStashTree(mds).children, map[string]bool{"docs": true}, false, nil)

	got := make([]string, 0, len(rows))
	for _, row := range rows {
		got = append(got, row.path)
	}

	want := []string{
		"a.md",
		"docs",
		"notes",
		"notes/todo.md",
	}

	if len(got) != len(want) {
		t.Fatalf("expected %d rows, got %d", len(want), len(got))
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expected row %d to be %q, got %q", i, want[i], got[i])
		}
	}
}

func TestVisibleTreeRowsPrunesFilterAndExpandsAncestors(t *testing.T) {
	m := newTestStashModel(true)
	m.markdowns = []*markdown{
		{localPath: "a.md", Note: "a.md"},
		{localPath: "docs/api/ref.md", Note: "docs/api/ref.md"},
		{localPath: "docs/guide.md", Note: "docs/guide.md"},
		{localPath: "notes/todo.md", Note: "notes/todo.md"},
	}
	m.filteredMarkdowns = []*markdown{
		{localPath: "docs/guide.md", Note: "docs/guide.md"},
		{localPath: "notes/todo.md", Note: "notes/todo.md"},
	}
	m.filterState = filterApplied
	m.sections = append(m.sections, sections[filterSection])
	m.sectionIndex = 1
	m.tree.collapsed["docs"] = true

	rows := m.visibleTreeRows()

	got := make([]string, 0, len(rows))
	for _, row := range rows {
		got = append(got, row.path)
	}

	want := []string{
		"docs",
		"docs/guide.md",
		"notes",
		"notes/todo.md",
	}

	if len(got) != len(want) {
		t.Fatalf("expected %d rows, got %d", len(want), len(got))
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expected row %d to be %q, got %q", i, want[i], got[i])
		}
	}

	if rows[0].isCollapsed {
		t.Fatal("expected filtered ancestors to remain expanded")
	}
}

func TestToggleViewModePreservesSelection(t *testing.T) {
	m := newTestStashModel(false)
	m.markdowns = []*markdown{
		{localPath: "a.md", Note: "a.md"},
		{localPath: "docs/api/ref.md", Note: "docs/api/ref.md"},
		{localPath: "docs/guide.md", Note: "docs/guide.md"},
	}
	m.updatePagination()
	m.setSelectionIndex(2, len(m.markdowns))

	m.toggleViewMode()

	row := m.selectedTreeRow()
	if row == nil || row.markdown == nil || row.markdown.localPath != "docs/guide.md" {
		t.Fatalf("expected tree selection to anchor docs/guide.md, got %#v", row)
	}

	rows := m.visibleTreeRows()
	for i, current := range rows {
		if current.kind == stashTreeRowDirectory && current.path == "docs" {
			m.setSelectionIndex(i, len(rows))
			break
		}
	}

	m.toggleViewMode()

	md := m.selectedMarkdown()
	if md == nil || md.localPath != "docs/api/ref.md" {
		t.Fatalf("expected flat selection to anchor nearest descendant, got %#v", md)
	}
}

func TestTreeViewShowsFilterStateWhenNoMatches(t *testing.T) {
	m := newTestStashModel(true)
	m.markdowns = []*markdown{
		{localPath: "docs/guide.md", Note: "docs/guide.md"},
	}
	m.filterState = filtering
	m.filteredMarkdowns = nil
	m.filterInput.SetValue("zzz")
	m.updatePagination()

	view := m.view()

	if !strings.Contains(view, "Find:") {
		t.Fatalf("expected find prompt to remain visible, got %q", view)
	}

	if !strings.Contains(view, "Nothing found.") {
		t.Fatalf("expected no-match message to remain visible, got %q", view)
	}
}

func TestTreeViewTypingNoMatchKeepsFilterPrompt(t *testing.T) {
	m := newTestStashModel(false)
	m.markdowns = []*markdown{
		{localPath: "docs/guide.md", Note: "docs/guide.md"},
	}
	m.updatePagination()

	m = updateStashWithKey(t, m, "t")
	m = updateStashWithKey(t, m, "/")

	for _, key := range []string{"x", "y", "z"} {
		m = updateStashWithKey(t, m, key)
		msg := filterMarkdowns(m)()
		filtered, ok := msg.(filteredMarkdownMsg)
		if !ok {
			t.Fatalf("expected filteredMarkdownMsg, got %T", msg)
		}
		var cmd tea.Cmd
		m, cmd = m.update(filtered)
		if cmd != nil {
			t.Fatalf("expected no command after filtered update, got %#v", cmd)
		}
	}

	view := m.view()
	if !strings.Contains(view, "Find: xyz") {
		t.Fatalf("expected prompt line to contain search text, got %q", view)
	}
}

func TestTreeViewUsesCompactSingleLineRows(t *testing.T) {
	m := newTestStashModel(true)
	m.markdowns = []*markdown{
		{localPath: "docs/guide.md", Note: "docs/guide.md"},
		{localPath: "notes/todo.md", Note: "notes/todo.md"},
	}
	m.updatePagination()

	view := strings.TrimRight(m.populatedView(), "\n")

	if strings.Contains(view, "\n\n") {
		t.Fatalf("expected compact tree rows without blank separators, got %q", view)
	}

	if !strings.Contains(view, "guide.md") || !strings.Contains(view, "todo.md") {
		t.Fatalf("expected both tree entries to render, got %q", view)
	}
}

func TestTreeViewOmitsRootConnectors(t *testing.T) {
	m := newTestStashModel(true)
	m.markdowns = []*markdown{
		{localPath: "a/1.md", Note: "a/1.md"},
		{localPath: "a/2.md", Note: "a/2.md"},
		{localPath: "b/1.md", Note: "b/1.md"},
		{localPath: "b/2.md", Note: "b/2.md"},
	}
	m.updatePagination()

	view := strings.TrimRight(m.populatedView(), "\n")

	if strings.Contains(view, "├─▾ a") || strings.Contains(view, "└─▾ b") {
		t.Fatalf("expected root rows to omit branch connectors, got %q", view)
	}

	if strings.Contains(view, "│  ├──") || strings.Contains(view, "│  └──") {
		t.Fatalf("expected child rows to omit root branch columns, got %q", view)
	}

	for _, want := range []string{"▾ a", "▾ b", "  ├── 1.md", "  └── 2.md"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected tree view to contain %q, got %q", want, view)
		}
	}
}

func TestTreeViewFindKeepsConnectorsUndimmed(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)
	t.Cleanup(func() {
		lipgloss.SetColorProfile(termenv.Ascii)
		lipgloss.SetHasDarkBackground(false)
	})

	m := newTestStashModel(true)
	m.markdowns = []*markdown{
		{localPath: "docs/guide.md", Note: "docs/guide.md"},
		{localPath: "notes/todo.md", Note: "notes/todo.md"},
	}
	m.filteredMarkdowns = m.markdowns
	m.filterState = filtering
	m.updatePagination()

	rows := m.visibleTreeRows()
	if len(rows) < 2 {
		t.Fatalf("expected directory and markdown rows, got %d", len(rows))
	}

	var b strings.Builder
	stashTreeItemView(&b, m, 1, rows[1])

	connector := treeConnector(rows[1])
	rendered := b.String()

	if !strings.Contains(rendered, brightGrayFg(connector)) {
		t.Fatalf("expected connector to keep the normal tree color, got %q", rendered)
	}

	if strings.Contains(rendered, dimBrightGrayFg(connector)) {
		t.Fatalf("expected connector to avoid dimmed filter styling, got %q", rendered)
	}
}

func TestTreeViewDoesNotGrowPastFlatLayoutHeight(t *testing.T) {
	flat := newTestStashModel(false)
	tree := newTestStashModel(true)

	mds := []*markdown{
		{localPath: "docs/guide.md", Note: "docs/guide.md"},
		{localPath: "notes/todo.md", Note: "notes/todo.md"},
		{localPath: "a.md", Note: "a.md"},
	}

	flat.markdowns = mds
	tree.markdowns = mds
	flat.updatePagination()
	tree.updatePagination()

	flatLines := strings.Count(flat.view(), "\n")
	treeLines := strings.Count(tree.view(), "\n")

	if treeLines > flatLines {
		t.Fatalf("expected tree layout to fit within flat layout height, got tree=%d flat=%d", treeLines, flatLines)
	}
}

func newTestStashModel(tree bool) stashModel {
	initSections()

	common := &commonModel{
		cfg: Config{Tree: tree},
	}

	m := newStashModel(common)
	m.setSize(120, 40)
	return m
}

func updateStashWithKey(t *testing.T, m stashModel, key string) stashModel {
	t.Helper()

	msg := tea.KeyMsg{
		Type:  tea.KeyRunes,
		Runes: []rune(key),
	}

	updated, _ := m.update(msg)
	return updated
}
