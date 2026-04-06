package ui

import (
	"path/filepath"
	"strings"
)

type stashViewMode int

const (
	stashViewModeFlat stashViewMode = iota
	stashViewModeTree
)

type stashTreeState struct {
	collapsed map[string]bool
}

type stashTreeRowKind int

const (
	stashTreeRowDirectory stashTreeRowKind = iota
	stashTreeRowMarkdown
)

type stashTreeRow struct {
	kind        stashTreeRowKind
	path        string
	name        string
	depth       int
	prefix      string
	isLast      bool
	isCollapsed bool
	fileCount   int
	markdown    *markdown
}

type stashTreeNode struct {
	kind      stashTreeRowKind
	path      string
	name      string
	fileCount int
	markdown  *markdown
	children  []*stashTreeNode
}

func newStashTreeState() stashTreeState {
	return stashTreeState{
		collapsed: map[string]bool{},
	}
}

func (m stashModel) visibleItemCount() int {
	if m.viewMode == stashViewModeTree {
		return len(m.visibleTreeRows())
	}

	return len(m.getVisibleMarkdowns())
}

func (m stashModel) visibleItemHeight() int {
	if m.viewMode == stashViewModeTree {
		return 1
	}

	return stashViewItemHeight
}

func (m stashModel) selectionIndex() int {
	return m.paginator().Page*m.paginator().PerPage + m.cursor()
}

func (m stashModel) selectedFlatMarkdown() *markdown {
	return markdownAt(m.getVisibleMarkdowns(), m.selectionIndex())
}

func (m stashModel) selectedTreeRow() *stashTreeRow {
	return treeRowAt(m.visibleTreeRows(), m.selectionIndex())
}

func (m stashModel) selectedTreeDirectory() *stashTreeRow {
	row := m.selectedTreeRow()
	if row == nil || row.kind != stashTreeRowDirectory {
		return nil
	}

	return row
}

func (m stashModel) selectedTreeMarkdown() *markdown {
	row := m.selectedTreeRow()
	if row == nil || row.kind != stashTreeRowMarkdown {
		return nil
	}

	return row.markdown
}

func (m stashModel) visibleTreeRows() []stashTreeRow {
	mds := m.getVisibleMarkdowns()
	if len(mds) == 0 {
		return nil
	}

	tree := buildStashTree(mds)
	forceExpand := m.filterApplied()
	return flattenStashTree(tree.children, m.tree.collapsed, forceExpand, nil)
}

func (m *stashModel) toggleViewMode() {
	anchor := m.selectionAnchor()

	switch m.viewMode {
	case stashViewModeTree:
		m.viewMode = stashViewModeFlat
	default:
		m.viewMode = stashViewModeTree
	}

	m.updatePagination()
	m.restoreSelectionAnchor(anchor)
}

func (m stashModel) selectionAnchor() string {
	if m.viewMode != stashViewModeTree {
		md := m.selectedFlatMarkdown()
		if md == nil {
			return ""
		}
		return md.localPath
	}

	rows := m.visibleTreeRows()
	if len(rows) == 0 {
		return ""
	}

	i := m.selectionIndex()
	if i < 0 {
		i = 0
	}
	if i >= len(rows) {
		i = len(rows) - 1
	}

	return nearestTreeMarkdownPath(rows, i)
}

func (m *stashModel) restoreSelectionAnchor(path string) {
	if path == "" {
		m.paginator().Page = 0
		m.setCursor(0)
		return
	}

	if m.viewMode == stashViewModeTree {
		rows := m.visibleTreeRows()
		if i := treeMarkdownIndex(rows, path); i >= 0 {
			m.setSelectionIndex(i, len(rows))
			return
		}
		m.setSelectionIndex(0, len(rows))
		return
	}

	mds := m.getVisibleMarkdowns()
	if i := markdownIndexByPath(mds, path); i >= 0 {
		m.setSelectionIndex(i, len(mds))
		return
	}

	m.setSelectionIndex(0, len(mds))
}

func (m *stashModel) setSelectionIndex(i int, total int) {
	if total <= 0 {
		m.paginator().Page = 0
		m.setCursor(0)
		return
	}

	i = max(0, min(i, total-1))

	perPage := max(1, m.paginator().PerPage)
	m.paginator().Page = i / perPage
	m.setCursor(i % perPage)
}

func (m *stashModel) clampTreeCursor() {
	total := m.visibleItemCount()
	if total <= 0 {
		m.paginator().Page = 0
		m.setCursor(0)
		return
	}

	maxIndex := total - 1
	i := min(m.selectionIndex(), maxIndex)
	m.setSelectionIndex(i, total)
}

func (m *stashModel) toggleSelectedTreeDirectory() bool {
	row := m.selectedTreeDirectory()
	if row == nil {
		return false
	}

	if m.filterApplied() {
		return false
	}

	if row.isCollapsed {
		delete(m.tree.collapsed, row.path)
	} else {
		m.tree.collapsed[row.path] = true
	}

	m.updatePagination()

	rows := m.visibleTreeRows()
	for i, current := range rows {
		if current.kind == stashTreeRowDirectory && current.path == row.path {
			m.setSelectionIndex(i, len(rows))
			return true
		}
	}

	m.clampTreeCursor()
	return true
}

func buildStashTree(mds []*markdown) *stashTreeNode {
	root := &stashTreeNode{}
	dirs := map[string]*stashTreeNode{
		"": root,
	}

	for _, md := range mds {
		parts := splitTreePath(md.Note)
		if len(parts) == 0 {
			continue
		}

		parent := root
		for i := 0; i < len(parts)-1; i++ {
			path := filepath.Join(parts[:i+1]...)
			node, ok := dirs[path]
			if !ok {
				node = &stashTreeNode{
					kind: stashTreeRowDirectory,
					path: path,
					name: parts[i],
				}
				parent.children = append(parent.children, node)
				dirs[path] = node
			}
			node.fileCount++
			parent = node
		}

		parent.children = append(parent.children, &stashTreeNode{
			kind:     stashTreeRowMarkdown,
			path:     md.Note,
			name:     parts[len(parts)-1],
			markdown: md,
		})
	}

	return root
}

func flattenStashTree(nodes []*stashTreeNode, collapsed map[string]bool, forceExpand bool, branches []bool) []stashTreeRow {
	rows := make([]stashTreeRow, 0, len(nodes))

	for i, node := range nodes {
		isLast := i == len(nodes)-1
		row := stashTreeRow{
			kind:        node.kind,
			path:        node.path,
			name:        node.name,
			depth:       len(branches),
			prefix:      treePrefix(branches),
			isLast:      isLast,
			isCollapsed: !forceExpand && collapsed[node.path],
			fileCount:   node.fileCount,
			markdown:    node.markdown,
		}
		rows = append(rows, row)

		if node.kind != stashTreeRowDirectory || row.isCollapsed {
			continue
		}

		nextBranches := append(append([]bool{}, branches...), !isLast)
		rows = append(rows, flattenStashTree(node.children, collapsed, forceExpand, nextBranches)...)
	}

	return rows
}

func treePrefix(branches []bool) string {
	if len(branches) <= 1 {
		return ""
	}

	var b strings.Builder
	for _, branch := range branches[1:] {
		if branch {
			b.WriteString("│  ")
		} else {
			b.WriteString("   ")
		}
	}
	return b.String()
}

func splitTreePath(path string) []string {
	if path == "" {
		return nil
	}

	parts := strings.Split(path, string(filepath.Separator))
	filtered := parts[:0]
	for _, part := range parts {
		if part == "" {
			continue
		}
		filtered = append(filtered, part)
	}
	return filtered
}

func markdownAt(mds []*markdown, i int) *markdown {
	if i < 0 || len(mds) == 0 || len(mds) <= i {
		return nil
	}

	return mds[i]
}

func treeRowAt(rows []stashTreeRow, i int) *stashTreeRow {
	if i < 0 || len(rows) == 0 || len(rows) <= i {
		return nil
	}

	return &rows[i]
}

func markdownIndexByPath(mds []*markdown, path string) int {
	for i, md := range mds {
		if md.localPath == path {
			return i
		}
	}

	return -1
}

func treeMarkdownIndex(rows []stashTreeRow, path string) int {
	for i, row := range rows {
		if row.kind == stashTreeRowMarkdown && row.markdown.localPath == path {
			return i
		}
	}

	return -1
}

func nearestTreeMarkdownPath(rows []stashTreeRow, i int) string {
	if rows[i].kind == stashTreeRowMarkdown {
		return rows[i].markdown.localPath
	}

	prefix := rows[i].path + string(filepath.Separator)
	for j := i + 1; j < len(rows); j++ {
		if rows[j].kind == stashTreeRowMarkdown && strings.HasPrefix(rows[j].path, prefix) {
			return rows[j].markdown.localPath
		}
		if !strings.HasPrefix(rows[j].path, prefix) {
			break
		}
	}

	for j := i + 1; j < len(rows); j++ {
		if rows[j].kind == stashTreeRowMarkdown {
			return rows[j].markdown.localPath
		}
	}

	for j := i - 1; j >= 0; j-- {
		if rows[j].kind == stashTreeRowMarkdown {
			return rows[j].markdown.localPath
		}
	}

	return ""
}
