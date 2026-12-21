package tui

import (
	"strconv"
	"strings"
)

// A <details> in a description or a comment is drawn as its summary, a
// header that folds as the pane's parts do, with what it holds under it,
// indented, while it is open; a click on what it holds folds it too. One
// starts closed unless it was written open, as GitHub shows it, and its
// fold is kept per pull request. See ADR-139.

// detailsIndent is how far what a <details> holds is indented under its
// summary.
const detailsIndent = 2

// mdNode is a run of Markdown, or a <details> with what it holds.
type mdNode struct {
	text    string
	details bool
	open    bool
	summary string
	kids    []mdNode
}

// detailsTree splits Markdown written by htmlToMarkdown at the markers of
// its <details>. An end with no start is dropped; a start with no end
// ends with the body.
func detailsTree(body string) []mdNode {
	root := &mdNode{}
	stack := []*mdNode{root}
	var text []string
	flush := func() {
		if len(text) > 0 {
			top := stack[len(stack)-1]
			top.kids = append(top.kids, mdNode{text: strings.Join(text, "\n")})
			text = nil
		}
	}
	for l := range strings.SplitSeq(body, "\n") {
		top := stack[len(stack)-1]
		switch {
		case strings.HasPrefix(l, detailsStart):
			flush()
			top.kids = append(top.kids, mdNode{details: true, open: strings.TrimPrefix(l, detailsStart) == detailsOpen})
			stack = append(stack, &top.kids[len(top.kids)-1])
		case strings.HasPrefix(l, summaryMark):
			s := strings.TrimSpace(strings.TrimPrefix(l, summaryMark))
			if top.details && top.summary == "" && len(top.kids) == 0 && len(text) == 0 {
				top.summary = s
				continue
			}
			text = append(text, s)
		case l == detailsEnd:
			flush()
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		default:
			text = append(text, l)
		}
	}
	flush()
	return root.kids
}

// detailsLines draws nodes, width cells wide. part names the body the
// nodes are in, for the folds of its <details>: the n-th, counted from 0
// in the order they are written, is part/details/n. With no part, each
// <details> is drawn as it starts.
func (m *Model) detailsLines(nodes []mdNode, width int, part string) []line {
	st := m.st
	n := 0
	var draw func(nodes []mdNode, width int) []line
	draw = func(nodes []mdNode, width int) []line {
		var out []line
		for _, nd := range nodes {
			if !nd.details {
				if strings.TrimSpace(nd.text) == "" {
					continue
				}
				out = append(out, m.markdownLines(strings.Trim(nd.text, "\n"), width)...)
				continue
			}
			id := ""
			if part != "" {
				id = part + "/details/" + strconv.Itoa(n)
			}
			n++
			open := nd.open != m.pane.folded[id]
			mark := "▸ "
			if open {
				mark = "▾ "
			}
			summary := nd.summary
			if summary == "" {
				summary = "Details"
			}
			ss := append([]span{{text: mark, style: st.blue}}, m.inline(summary, st.sub0.Bold(true))...)
			for _, l := range wrapSpans(ss, width, 2) {
				out = append(out, line{text: renderSpans(l), head: id != "", part: id})
			}
			kids := draw(nd.kids, max(width-detailsIndent, 10))
			if !open {
				continue
			}
			pad := spaces(detailsIndent)
			for _, l := range kids {
				l.text = pad + l.text
				if l.fold == "" && !l.head {
					l.fold = id
				}
				out = append(out, l)
			}
		}
		return out
	}
	return draw(nodes, width)
}

// foldDetails folds the <details> id, from a click on what it holds, and
// scrolls back to its summary if that is above the pane.
func (m *Model) foldDetails(id string) {
	m.pane.folded[id] = !m.pane.folded[id]
	p, _, ok := m.currentPR()
	if !ok {
		return
	}
	left, _ := m.descWidths()
	for i, l := range m.descLines(p, left) {
		if l.head && l.part == id {
			m.pane.scroll = min(m.pane.scroll, i)
			return
		}
	}
}
