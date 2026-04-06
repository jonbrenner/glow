package ui

import (
	"fmt"
	"strings"

	"github.com/muesli/reflow/ansi"
	"github.com/muesli/reflow/truncate"
)

type treeRowRenderState struct {
	isActive         bool
	isFiltering      bool
	highlightMatches bool
}

type treeRowSegments struct {
	gutter    string
	connector string
	title     string
	separator string
	subtitle  string
}

func (m stashModel) populatedTreeView() string {
	rows := m.visibleTreeRows()

	var b strings.Builder

	if len(rows) == 0 {
		if m.currentSection().key == filterSection {
			return ""
		}
		if m.loadingDone() {
			b.WriteString("  " + grayFg("No files found."))
		} else {
			b.WriteString("  " + grayFg("Looking for local files..."))
		}
		return b.String()
	}

	start, end := m.paginator().GetSliceBounds(len(rows))
	pageRows := rows[start:end]

	for i, row := range pageRows {
		stashTreeItemView(&b, m, i, row)
		if i != len(pageRows)-1 {
			fmt.Fprintf(&b, "\n")
		}
	}

	itemsOnPage := m.paginator().ItemsOnPage(len(rows))
	if itemsOnPage < m.paginator().PerPage {
		n := (m.paginator().PerPage - itemsOnPage) * m.visibleItemHeight()
		for i := 0; i < n; i++ {
			fmt.Fprint(&b, "\n")
		}
	}

	return b.String()
}

func stashTreeItemView(b *strings.Builder, m stashModel, index int, row stashTreeRow) {
	connector := treeConnector(row)
	subtitle := treeRowSubtitle(row)
	title := m.treeRowTitle(row, connector, subtitle)
	state := m.treeRowRenderState(index)
	segments := m.treeRowSegments(row, title, subtitle, connector, state)

	fmt.Fprintf(b, "%s %s%s%s%s", segments.gutter, segments.connector, segments.title, segments.separator, segments.subtitle)
}

func treeConnector(row stashTreeRow) string {
	if row.depth == 0 {
		if row.kind == stashTreeRowDirectory {
			if row.isCollapsed {
				return "▸ "
			}
			return "▾ "
		}

		return "  "
	}

	var branch string
	if row.isLast {
		branch = "└"
	} else {
		branch = "├"
	}

	if row.kind == stashTreeRowDirectory {
		if row.isCollapsed {
			return row.prefix + branch + "─▸ "
		}
		return row.prefix + branch + "─▾ "
	}

	return row.prefix + branch + "── "
}

func treeRowSubtitle(row stashTreeRow) string {
	if row.kind == stashTreeRowDirectory {
		if row.fileCount == 1 {
			return "1 file"
		}
		return fmt.Sprintf("%d files", row.fileCount)
	}

	return row.markdown.relativeTime()
}

func (m stashModel) treeRowTitle(row stashTreeRow, connector, subtitle string) string {
	connectorWidth := ansi.PrintableRuneWidth(connector)
	subtitleWidth := ansi.PrintableRuneWidth(subtitle)
	separatorWidth := ansi.PrintableRuneWidth(dividerDot.String())
	titleWidth := m.common.width - stashViewHorizontalPadding*2 - connectorWidth - subtitleWidth - separatorWidth
	if titleWidth < 0 {
		titleWidth = 0
	}

	return truncate.StringWithTail(row.name, uint(titleWidth), ellipsis) //nolint:gosec
}

func (m stashModel) treeRowRenderState(index int) treeRowRenderState {
	isFiltering := m.filterState == filtering
	singleFilteredRow := isFiltering && len(m.getVisibleMarkdowns()) == 1

	return treeRowRenderState{
		isActive:         index == m.cursor() && !isFiltering || singleFilteredRow,
		isFiltering:      isFiltering,
		highlightMatches: m.currentSection().key == filterSection && m.filterState == filterApplied || singleFilteredRow,
	}
}

func (m stashModel) treeRowSegments(
	row stashTreeRow,
	title string,
	subtitle string,
	connectorText string,
	state treeRowRenderState,
) treeRowSegments {
	switch {
	case m.statusMessage == stashingStatusMessage:
		return m.stashingTreeRowSegments(row, title, subtitle, connectorText, state)
	case state.isActive:
		return m.activeTreeRowSegments(row, title, subtitle, connectorText, state)
	case m.dimmedFilteringTreeRow(row, state):
		return treeRowSegments{
			gutter:    " ",
			connector: brightGrayFg(connectorText),
			title:     dimNormalFg(title),
			separator: dimBrightGrayFg(dividerDot.String()),
			subtitle:  dimBrightGrayFg(subtitle),
		}
	default:
		return m.idleTreeRowSegments(row, title, subtitle, connectorText, state)
	}
}

func (m stashModel) stashingTreeRowSegments(
	row stashTreeRow,
	title string,
	subtitle string,
	connectorText string,
	state treeRowRenderState,
) treeRowSegments {
	gutter := " "
	if state.isActive {
		gutter = greenFg(verticalLine)
	}

	return treeRowSegments{
		gutter:    gutter,
		connector: semiDimGreenFg(connectorText),
		title:     greenFg(title),
		separator: semiDimGreenFg(dividerDot.String()),
		subtitle:  semiDimGreenFg(subtitle),
	}
}

func (m stashModel) activeTreeRowSegments(
	row stashTreeRow,
	title string,
	subtitle string,
	connectorText string,
	state treeRowRenderState,
) treeRowSegments {
	segments := treeRowSegments{
		gutter:    dullFuchsiaFg(verticalLine),
		connector: dullFuchsiaFg(connectorText),
		separator: dullFuchsiaFg(dividerDot.String()),
		subtitle:  dimFuchsiaFg(subtitle),
	}

	if row.kind == stashTreeRowDirectory {
		segments.title = fuchsiaFg(title)
		return segments
	}

	if state.highlightMatches {
		segments.title = selectedFilteredTitle(title, m.filterInput.Value())
		return segments
	}

	segments.title = fuchsiaFg(title)
	return segments
}

func (m stashModel) idleTreeRowSegments(
	row stashTreeRow,
	title string,
	subtitle string,
	connectorText string,
	state treeRowRenderState,
) treeRowSegments {
	segments := treeRowSegments{
		gutter:    " ",
		connector: brightGrayFg(connectorText),
		separator: brightGrayFg(dividerDot.String()),
	}

	if row.kind == stashTreeRowDirectory {
		segments.title = greenFg(title)
		segments.subtitle = grayFg(subtitle)
		return segments
	}

	segments.title = defaultFilteredTitle(title, m.filterInput.Value())
	segments.subtitle = grayFg(subtitle)
	return segments
}

func (m stashModel) dimmedFilteringTreeRow(row stashTreeRow, state treeRowRenderState) bool {
	return row.kind == stashTreeRowMarkdown && state.isFiltering && m.filterInput.Value() == ""
}
