package tui

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/gh-desk/internal/model"
	"github.com/babarot/gh-desk/internal/plan"
)

// The description pane: the title and the latest comment at the top, the
// facts the list's columns leave out in a column on the right, and on the
// left the parts the right column does not say, each of which folds: the
// description, the checks one by one, and the comments. Too narrow for the
// column, the facts go above the parts. See ADR-013.

const (
	// factsWidth is the width of the column of facts.
	factsWidth = 34
	// factsFrom is the narrowest pane that has room for the column.
	factsFrom = 100
	// factKey is the width of a fact's name and the space after it.
	factKey = 10
)

// The parts of the description pane.
const (
	partDescription = "description"
	partChecks      = "checks"
	partComments    = "comments"
)

// descWidths are the widths of the pane's left side and of the column of
// facts, which is 0 when the pane is too narrow for it.
func (m *Model) descWidths() (left, facts int) {
	inner := max(m.width-4, 10)
	if inner < factsFrom {
		return inner, 0
	}
	return inner - factsWidth - 3, factsWidth
}

// descPane is the description pane's lines, height of them. It records
// what a click on each line finds: the header of a part, and the facts'
// links.
func (m *Model) descPane(p model.PR, n *model.Notification, height int) []string {
	st := m.st
	left, right := m.descWidths()
	d := m.cache.details[p.Key]
	title, titleLinks := m.titleLine(p, left)
	top := []string{title}
	topLinks := [][]link{titleLinks}
	if l, ok := m.unreadLine(n); ok {
		top = append(top, l.text)
		topLinks = append(topLinks, l.links)
	}
	if s, ok := m.bumpsLine(p, d); ok {
		top = append(top, s)
		topLinks = append(topLinks, nil)
	}
	ls := m.descLines(p, left)
	rest := max(height-len(top), 1)
	m.pane.scroll = min(m.pane.scroll, max(len(ls)-rest, 0))
	shown := ls[m.pane.scroll:min(len(ls), m.pane.scroll+rest)]
	bar := track{row: len(top), room: rest, first: m.pane.scroll, total: len(ls)}
	m.pane.tabRow, m.pane.tabs = -1, nil
	m.pane.heads = make([]string, len(top), height)
	m.pane.folds = make([]string, len(top), height)
	m.pane.links = append(make([][]link, 0, height), topLinks...)
	for _, l := range shown {
		top = append(top, l.text)
		part := ""
		if l.head {
			part = l.part
		}
		m.pane.heads = append(m.pane.heads, part)
		m.pane.folds = append(m.pane.folds, l.fold)
		m.pane.links = append(m.pane.links, l.links)
	}
	if right == 0 {
		m.pane.bar = bar
		return top
	}
	facts := m.facts(p, d, right)
	if len(facts) > height {
		// What does not fit is counted on the last line.
		hidden := 0
		for _, f := range facts[height-1:] {
			if f.part != "" {
				hidden++
			}
		}
		more := "…"
		if hidden > 0 {
			more = fmt.Sprintf("+%d more", hidden)
		}
		facts = append(facts[:height-1], line{text: st.dim.Render(more)})
	}
	out := make([]string, height)
	for len(m.pane.links) < height {
		m.pane.links = append(m.pane.links, nil)
	}
	for i := range out {
		var l string
		if i < len(top) {
			l = top[i]
		}
		var f line
		if i < len(facts) {
			f = facts[i]
		}
		// The scrollbar is on the line between the description, which
		// scrolls, and the facts, which do not.
		sep := st.border.Render(" │ ")
		if bar.thumb(i) {
			sep = " " + st.muted.Render("┃") + " "
		}
		out[i] = fit(l, left) + sep + f.text
		for _, k := range f.links {
			k.x += left + 3
			m.pane.links[i] = append(m.pane.links[i], k)
		}
	}
	return out
}

// titleLine is the pull request's number and title, with its author at
// the right edge, width cells wide, and the pages a click on the number
// and on the author open.
func (m *Model) titleLine(p model.PR, width int) (string, []link) {
	st := m.st
	num := fmt.Sprintf("#%d", p.Key.Number)
	a := m.author(p)
	aw := lipgloss.Width(a.text)
	room := max(width-aw-2, 1)
	links := []link{{x: 0, w: min(lipgloss.Width(num), room), url: m.prURL(p)}}
	if a.url != "" {
		links = append(links, link{x: room + 2, w: aw, url: a.url})
	}
	return fit(st.dim.Render(num)+" "+st.text.Bold(true).Render(shownTitle(p.Title)), room) + "  " + a.text, links
}

// descLines are the parts of the description pane, width cells wide, with
// the facts above them when the pane has no column for them.
func (m *Model) descLines(p model.PR, width int) []line {
	st := m.st
	var out []line
	if _, right := m.descWidths(); right == 0 {
		out = append(out, m.facts(p, m.cache.details[p.Key], width)...)
		out = append(out, line{})
	}
	// A part's header runs to the edge with a rule; the lines of an
	// unfolded part have a gutter, closed under its last line.
	head := func(part, rest string) bool {
		mark := "▾ "
		if m.pane.folded[part] {
			mark = "▸ "
		}
		s := st.blue.Render(mark) + st.blue.Bold(true).Render(part) + rest + " "
		s += st.border.Render(strings.Repeat("─", max(width-lipgloss.Width(s), 0)))
		out = append(out, line{text: s, head: true, part: part})
		return !m.pane.folded[part]
	}
	gutter := st.border.Render("│ ")
	end := func() { out = append(out, line{text: st.border.Render("╵")}) }
	indent := func(ls []line, by string) {
		for _, l := range ls {
			out = append(out, line{text: gutter + by + l.text, head: l.head, part: l.part, fold: l.fold})
		}
	}
	d := m.cache.details[p.Key]
	if head(partDescription, "") {
		switch {
		case d == nil || d.loading:
			out = append(out, line{text: gutter + st.dim.Render("reading the description…")})
		case d.err != nil:
			out = append(out, line{text: gutter + m.errText(d.err)})
		default:
			indent(m.bodyLines(d.val.Body, width-2, "desc/"+p.Key.String()), "")
		}
		end()
	}
	if d == nil || d.loading || d.err != nil {
		return out
	}
	if cs := d.val.Checks; len(cs) > 0 {
		out = append(out, line{})
		if head(partChecks, st.dim.Render(fmt.Sprintf(" (%d)  ", len(cs)))+m.checkCounts(cs)) {
			// Failed checks first, then running ones, names lined up.
			required := m.requiredChecks(p)
			w := 0
			for _, c := range cs {
				w = max(w, ansi.StringWidth(c.Name))
			}
			for _, c := range checkOrder(cs) {
				name := st.sub1
				if checkFailed(c.State) {
					name = st.red
				}
				s := gutter + m.ciMark(c.State) + " " + name.Render(c.Name)
				if required[c.Name] {
					s += spaces(w-ansi.StringWidth(c.Name)) + st.dim.Render("  required")
				}
				out = append(out, line{text: s})
			}
			end()
		}
	}
	if cs := d.val.Comments; len(cs) > 0 {
		out = append(out, line{})
		if head(partComments, st.dim.Render(fmt.Sprintf(" (%d)", len(cs)))) {
			for i, c := range cs {
				if i > 0 {
					out = append(out, line{text: gutter})
				}
				s := gutter + st.peach.Render("● ") + st.sub0.Bold(true).Render(c.Author)
				// The gutter and the mark come before the author.
				links := []link{{x: 4, w: lipgloss.Width(c.Author), url: m.userURL(c.Author)}}
				if !c.Created.IsZero() {
					s += "  " + st.dim.Render(shortAge(m.set.Now().Sub(c.Created))+" ago")
				}
				out = append(out, line{text: s, links: links})
				indent(m.bodyLines(c.Body, width-4, "comment/"+p.Key.String()+"/"+strconv.Itoa(i)), "  ")
			}
			end()
		}
	}
	return out
}

// checkOrder are the checks with the failed ones first, then the running
// ones, each kind in the order given.
func checkOrder(cs []model.Check) []model.Check {
	rank := func(s model.CheckState) int {
		switch {
		case checkFailed(s):
			return 0
		case s == model.CheckPending || s == model.CheckExpected:
			return 1
		}
		return 2
	}
	out := slices.Clone(cs)
	slices.SortStableFunc(out, func(a, b model.Check) int { return rank(a.State) - rank(b.State) })
	return out
}

func checkFailed(s model.CheckState) bool {
	return s == model.CheckFailure || s == model.CheckError
}

// checkCounts writes how many checks passed, failed and are running.
func (m *Model) checkCounts(cs []model.Check) string {
	var ok, failed, running int
	for _, c := range cs {
		switch c.State {
		case model.CheckSuccess:
			ok++
		case model.CheckFailure, model.CheckError:
			failed++
		case model.CheckPending, model.CheckExpected:
			running++
		}
	}
	var parts []string
	if ok > 0 {
		parts = append(parts, m.st.green.Render(fmt.Sprintf("✓%d", ok)))
	}
	if failed > 0 {
		parts = append(parts, m.st.red.Render(fmt.Sprintf("✗%d", failed)))
	}
	if running > 0 {
		parts = append(parts, m.st.yellow.Render(fmt.Sprintf("●%d", running)))
	}
	return strings.Join(parts, " ")
}

// requiredChecks are the names of the checks the base branch requires, as
// far as the merge information read says.
func (m *Model) requiredChecks(p model.PR) map[string]bool {
	out := map[string]bool{}
	if mi, ok := m.cache.info[p.Key]; ok {
		for _, c := range mi.Checks {
			if c.Required {
				out[c.Name] = true
			}
		}
	}
	return out
}

// fact is a value of a fact, and the page a click on it opens.
type fact struct {
	text, url string
}

// author is a pull request's author as the list and the pane draw it,
// and its page: an app's for a bot.
func (m *Model) author(p model.PR) fact {
	switch {
	case p.Author == "":
		return fact{}
	case p.AuthorIsBot:
		return fact{text: m.st.dim.Render(p.Author), url: m.webURL("apps/" + p.Author)}
	}
	return fact{text: m.st.sub0.Render(p.Author), url: m.webURL(p.Author)}
}

// userURL is the page of a login: an app's for a bot's login as REST
// names it, with "[bot]" after the app's name.
func (m *Model) userURL(login string) string {
	if app, ok := strings.CutSuffix(login, "[bot]"); ok {
		return m.webURL("apps/" + app)
	}
	return m.webURL(login)
}

// branchURL is the page of a branch of the repository "owner/repo".
func (m *Model) branchURL(repo, branch string) string {
	segs := strings.Split(branch, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return m.webURL(repo + "/tree/" + strings.Join(segs, "/"))
}

// headURL is the page of a pull request's head branch, in a fork for one
// from a fork, or "" when its repository is gone or was not read.
func (m *Model) headURL(p model.PR) string {
	if p.HeadRepo == "" || p.HeadRef == "" {
		return ""
	}
	return m.branchURL(p.HeadRepo, p.HeadRef)
}

// baseURL is the page of a pull request's base branch.
func (m *Model) baseURL(p model.PR) string {
	return m.branchURL(p.Key.Repository(), p.BaseRef)
}

// facts are what the list's columns leave out, a fact a line, width cells
// wide: a fact whose values do not fit on one line goes on over the next,
// and a value longer than a line is broken. The first line of a fact is
// named by its part.
func (m *Model) facts(p model.PR, d *entry[model.Detail], width int) []line {
	st := m.st
	var out []line
	add := func(name string, values ...fact) {
		if len(values) == 0 {
			return
		}
		// At least one cell, so that a value is cut into pieces on a screen
		// too narrow for its key.
		room := max(width-factKey, 1)
		key := st.muted.Render(name + spaces(factKey-len(name)))
		cur, n, part := "", 0, name
		var links []link
		flush := func() {
			out = append(out, line{text: fit(key+cur, width), part: part, links: links})
			key, cur, n, part, links = spaces(factKey), "", 0, "", nil
		}
		for _, v := range values {
			pieces := []string{v.text}
			if w := lipgloss.Width(v.text); w > room {
				pieces = nil
				for at := 0; at < w; at += room {
					pieces = append(pieces, ansi.Cut(v.text, at, min(at+room, w)))
				}
			}
			for _, s := range pieces {
				w := lipgloss.Width(s)
				if n > 0 && n+1+w > room {
					flush()
				}
				if n > 0 {
					cur += " "
					n++
				}
				if v.url != "" {
					links = append(links, link{x: factKey + n, w: w, url: v.url})
				}
				cur += s
				n += w
			}
		}
		flush()
	}
	plain := func(ss ...string) []fact {
		var out []fact
		for _, s := range ss {
			out = append(out, fact{text: s})
		}
		return out
	}
	words := func(s string, style styleFn) []fact {
		var out []fact
		for w := range strings.FieldsSeq(s) {
			out = append(out, fact{text: style.Render(w)})
		}
		return out
	}
	pr := m.prURL(p)

	switch {
	case p.State == model.StateMerged:
		add("status", plain(st.mauve.Render("merged"))...)
	case p.State == model.StateClosed:
		add("status", plain(st.red.Render("closed"))...)
	case p.Draft:
		add("status", plain(st.dim.Render("draft"))...)
	default:
		add("status", plain(st.green.Render("open"))...)
	}
	if mi, ok := m.cache.info[p.Key]; ok && p.State == model.StateOpen {
		dec := plan.ForMerge(mi, p, m.viewer, m.set.Plan, false)
		add("merge", words(m.mergeHow(dec), m.stepStyle(dec.Step))...)
	}
	var reviews []fact
	for _, r := range p.Reviews {
		if r.Author != m.viewer {
			reviews = append(reviews, fact{text: reviewerStyle(st, r.State).Render(r.Author + reviewMark[r.State]), url: m.webURL(r.Author)})
		}
	}
	add("reviews", reviews...)
	var requested []fact
	for _, r := range p.Requested {
		if r.Team {
			requested = append(requested, fact{text: st.teal.Render("@" + r.Login), url: m.webURL("orgs/" + p.Key.Owner + "/teams/" + r.Login)})
		} else {
			requested = append(requested, fact{text: st.sub0.Render(r.Login), url: m.webURL(r.Login)})
		}
	}
	add("requested", requested...)
	switch {
	case d != nil && !d.loading && d.err == nil && len(d.val.Checks) > 0:
		add("checks", fact{text: m.checkCounts(d.val.Checks), url: pr + "/checks"})
	case p.Checks != "":
		add("checks", fact{text: m.ciMark(p.Checks), url: pr + "/checks"})
	}
	if p.HeavyHead != "" {
		var labels []fact
		for _, l := range p.Labels {
			q := url.QueryEscape(`is:pr is:open label:"` + l + `"`)
			labels = append(labels, fact{text: st.teal.Render(l), url: m.webURL(p.Key.Repository() + "/pulls?q=" + q)})
		}
		add("labels", labels...)
		add("size", fact{text: st.green.Render(fmt.Sprintf("+%d", p.Additions)) + " " + st.red.Render(fmt.Sprintf("−%d", p.Deletions)) +
			" " + st.muted.Render(fmt.Sprintf("· %d files", p.ChangedFiles)), url: pr + "/files"})
	}
	if p.HeadRef != "" {
		add("branch", fact{text: st.sub0.Render(p.HeadRef), url: m.headURL(p)})
		if p.BaseRef != "" {
			add("", fact{text: st.dim.Render("→")}, fact{text: st.dim.Render(p.BaseRef), url: m.baseURL(p)})
		}
	}
	if !p.Created.IsZero() {
		add("opened", plain(st.sub0.Render(shortAge(m.set.Now().Sub(p.Created))+" ago"))...)
	}
	if !p.Updated.IsZero() {
		add("updated", plain(st.sub0.Render(shortAge(m.set.Now().Sub(p.Updated))+" ago"))...)
	}
	if ci, ok := m.chatState.KeptInfo(p.Key); ok {
		asked := fmt.Sprintf("%d questions", ci.Questions)
		if ci.Questions == 1 {
			asked = "1 question"
		}
		at := ""
		if ci.Head != "" {
			at = " · at " + short(ci.Head)
		}
		add("claude", plain(st.sub0.Render(asked)+st.muted.Render(at))...)
	}
	// A row shown with a, which the exclusion leaves out, says by what.
	if r, ok := m.current(); ok && r.kind == rowPR && r.pr.Key == p.Key && r.ex.excluded() {
		add("excluded", plain(st.sub0.Render(strings.Join(r.ex.by, ", ")))...)
	}
	return out
}

// foldPart folds or unfolds the first part, or file of the diff, whose
// header the pane shows, or, with none in sight, the one the pane is in;
// the header stays in sight.
func (m *Model) foldPart() {
	p, _, ok := m.currentPR()
	if !ok {
		return
	}
	var ls []line
	fold := func(part string) { m.pane.folded[part] = !m.pane.folded[part] }
	if m.pane.mode == paneOverview {
		left, _ := m.descWidths()
		ls = m.descLines(p, left)
	} else {
		e := m.cache.diffs[diffID(p)]
		if e == nil || e.loading || e.err != nil || m.fileTab(p, e.val) >= 0 {
			return
		}
		ls = m.paneDiffLines(p, e.val)
		fold = func(path string) { m.foldFile(p, path) }
	}
	for _, part := range m.pane.heads {
		if part != "" {
			fold(part)
			return
		}
	}
	for i := min(m.pane.scroll, len(ls)-1); i >= 0; i-- {
		if ls[i].head {
			fold(ls[i].part)
			m.pane.scroll = i
			return
		}
	}
}
