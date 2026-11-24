package cli

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"
)

type rect struct{ x, y, w, h int }

func (d *dashboard) style(color tcell.Color, bold bool) tcell.Style {
	st := tcell.StyleDefault.Bold(bold)
	if !d.mono {
		st = st.Foreground(color)
	}
	return st
}
func put(s tcell.Screen, x, y, width int, text string, st tcell.Style) {
	if width < 1 {
		return
	}
	g := uniseg.NewGraphemes(text)
	for g.Next() {
		n := g.Width()
		if n > width {
			break
		}
		if n > 0 {
			s.Put(x, y, g.Str(), st)
			x += n
			width -= n
		}
	}
}
func box(s tcell.Screen, r rect, title string, st tcell.Style) {
	if r.w < 2 || r.h < 2 {
		return
	}
	horizontal := strings.Repeat("─", r.w-2)
	put(s, r.x, r.y, r.w, "╭"+horizontal+"╮", st)
	for y := r.y + 1; y < r.y+r.h-1; y++ {
		s.Put(r.x, y, "│", st)
		s.Put(r.x+r.w-1, y, "│", st)
	}
	put(s, r.x, r.y+r.h-1, r.w, "╰"+horizontal+"╯", st)
	put(s, r.x+2, r.y, r.w-4, " "+title+" ", st)
}
func layout(area rect, n, focus int) map[int]rect {
	out := make(map[int]rect)
	cols := 1
	if n > 1 && area.w >= 78 {
		cols = 2
	}
	rows := (n + cols - 1) / cols
	if area.h < rows*4 {
		out[focus] = area
		return out
	}
	for i := range n {
		col, row := i%cols, i/cols
		x := area.w * col / cols
		y := area.h * row / rows
		end := area.w * (col + 1) / cols
		if i == n-1 {
			end = area.w
		}
		out[i] = rect{area.x + x, area.y + y, end - x, area.h*(row+1)/rows - y}
	}
	return out
}
func (d *dashboard) draw(s tcell.Screen) {
	w, h := s.Size()
	s.Clear()
	d.targets = d.targets[:0]
	s.HideCursor()
	accent := d.style(tcell.ColorAqua, true)
	normal := tcell.StyleDefault
	repo := ""
	if d.snapshot.Repository.Root != "" {
		repo = "  /  " + displayText(filepath.Base(d.snapshot.Repository.Root))
	}
	state := "Loading"
	if !d.updated.IsZero() {
		state = "Live " + d.updated.Format("15:04:05")
	}
	if d.busy != "" {
		state = d.busy
	}
	if d.paused {
		state = "Paused"
	}
	if d.stale != "" {
		state = "Stale"
	}
	health := d.style(tcell.ColorLightGreen, true)
	if d.stale != "" || d.paused {
		health = d.style(tcell.ColorYellow, true)
	}
	stateWidth := uniseg.StringWidth(state) + 2
	put(s, 1, 0, w-stateWidth-2, "Git View"+repo, accent)
	put(s, max(0, w-stateWidth), 0, stateWidth, state, health)
	x := 1
	for i, id := range viewNames {
		if d.view == "watch" {
			break
		}
		name := fmt.Sprintf(" %d %s ", i+1, titles[id])
		if w < 80 && id != d.view {
			continue
		}
		st := normal
		if id == d.view {
			st = accent.Reverse(true)
		}
		put(s, x, 1, w-x, name, st)
		d.button(rect{x, 1, uniseg.StringWidth(name), 1}, strconv.Itoa(i+1))
		x += uniseg.StringWidth(name) + 1
	}
	if d.view == "watch" {
		put(s, 1, 1, w-2, " Watch ", accent.Reverse(true))
	}
	ids := d.visible()
	area := rect{0, 2, w, max(0, h-4)}
	places := layout(area, len(ids), d.focus)
	if d.view == "dashboard" && w >= 78 && area.h >= 15 {
		places = d.dashboardLayout(area)
	}
	for i, r := range places {
		d.targets = append(d.targets, clickTarget{r, func() screenIntent { d.focus = i; return screenIntent{} }})
		d.drawPanel(s, r, ids[i], i == d.focus)
	}
	x = 1
	for _, b := range append([]binding{{"?", "Menu"}}, d.bindings()...) {
		if b.key == "Backtab" || b.key == "PgUp" || b.key == "PgDn" || b.key == "Down" || b.key == "Up" {
			continue
		}
		n := uniseg.StringWidth(b.key + " " + b.label)
		if x+n > w && x > 1 {
			break
		}
		put(s, x, h-1, w-x, b.key, accent.Reverse(true))
		put(s, x+len(b.key)+1, h-1, w-x-len(b.key)-1, b.label, normal)
		d.button(rect{x, h - 1, n, 1}, b.key)
		x += n + 3
	}
	hint := panelHelp[d.focused()]
	if d.stale != "" {
		hint = "Stale · " + d.stale
	}
	put(s, 1, h-2, w-2, hint, d.style(tcell.ColorSilver, false))
	if d.modal != nil {
		d.drawDialog(s, w, h)
	}
	s.Show()
}
func (d *dashboard) drawPanel(s tcell.Screen, r rect, id string, active bool) {
	if r.h < 2 || r.w < 3 {
		return
	}
	p := d.panels[id]
	title := titles[id]
	border := d.style(tcell.ColorSlateGray, false)
	if active {
		title = "▸ " + title
		border = d.style(tcell.ColorAqua, true)
	}
	if id != "status" && p.loaded {
		title += fmt.Sprintf(" · %d", len(p.rows))
	}
	if p.problem != "" {
		title += " · stale"
	}
	if id == "files" {
		title += "  " + displayText(d.dir)
	}
	if id == "commits" && d.skip > 0 {
		title += fmt.Sprintf("  from %d", d.skip+1)
	}
	box(s, r, title, border)
	count := r.h - 2
	if active {
		d.pageRows = max(1, count)
	}
	if len(p.rows) == 0 {
		label := "Loading…"
		if p.loaded {
			label = emptyPanel[id]
		}
		if p.problem != "" {
			label = p.problem
		}
		if count > 0 {
			put(s, r.x+2, r.y+1, r.w-4, label, d.style(tcell.ColorSilver, false))
		}
		return
	}
	first := max(0, p.selected-count+1)
	for i := first; i < min(len(p.rows), first+count); i++ {
		row := p.rows[i]
		y := r.y + 1 + i - first
		d.targets = append(d.targets, clickTarget{rect{r.x + 1, y, r.w - 2, 1}, func() screenIntent {
			for n, v := range d.visible() {
				if v == id {
					d.focus = n
					break
				}
			}
			p.selected = i
			return screenIntent{}
		}})
		x := r.x + 2
		end := r.x + r.w - 2
		st := tcell.StyleDefault
		labelStyle := d.style(tcell.ColorSkyblue, false)
		switch {
		case id == "conflicts" || row.kind == "conflict" || row.index == 'U' || row.worktree == 'U':
			labelStyle = d.style(tcell.ColorLightCoral, true)
		case row.kind == "untracked":
			labelStyle = d.style(tcell.ColorLightGreen, false)
		case id == "changes":
			labelStyle = d.style(tcell.ColorYellow, false)
		}
		if active && i == p.selected {
			st = d.style(tcell.ColorAqua, false).Reverse(true)
			put(s, x, y, end-x, strings.Repeat(" ", max(0, end-x)), st)
			put(s, x, y, 2, "›", st)
			labelStyle = st.Bold(true)
		}
		x += 2
		put(s, x, y, end-x, row.tag, labelStyle)
		x += uniseg.StringWidth(row.tag) + 2
		value := row.label
		if row.detail != "" && (id == "files" || id == "commits") {
			value += "   " + row.detail
		}
		put(s, x, y, end-x, value, st)
	}
}
func (d *dashboard) drawDialog(s tcell.Screen, w, h int) {
	m := d.modal
	d.targets = d.targets[:0]
	height := min(h-2, 20)
	if m.kind == "command" {
		height = min(h, 7)
	} else if m.kind == "confirm" {
		height = min(h, 5+len(m.lines(max(1, min(w-2, 76)-4))))
	}
	width := min(w-2, 76)
	if w < 40 {
		width = w
	}
	if h < 8 {
		height = h
	}
	r := rect{(w - width) / 2, (h - height) / 2, width, height}
	if r.w < 3 || r.h < 3 {
		return
	}
	accent := d.style(tcell.ColorAqua, true)
	normal := tcell.StyleDefault
	for y := r.y; y < r.y+r.h; y++ {
		put(s, r.x, y, r.w, strings.Repeat(" ", r.w), normal)
	}
	title := m.title
	if m.kind == "menu" {
		title += fmt.Sprintf(" · %d/%d", m.cursor+1, len(m.commands))
	}
	box(s, r, title, accent)
	x, y := r.x+2, r.y+1
	inner := r.w - 4
	lines := r.h - 3
	guide := "↑↓ Scroll    Esc Close"
	switch m.kind {
	case "menu":
		put(s, x, y, inner, m.text, normal)
		y++
		lines--
		first := max(0, m.cursor-lines+1)
		d.pageRows = max(1, lines)
		for i := first; i < min(len(m.commands), first+lines); i++ {
			b := m.commands[i]
			mark := "  "
			st := normal
			if i == m.cursor {
				st = accent.Reverse(true)
				mark = "› "
			}
			d.targets = append(d.targets, clickTarget{rect{x, y + i - first, inner, 1}, func() screenIntent { m.cursor = i; return d.key("Enter") }})
			put(s, x, y+i-first, inner, fmt.Sprintf("%s%-10s %s", mark, b.key, b.label), st)
		}
		guide = "↑↓ Select  Enter Run  Esc Close"
	case "command":
		text := string(m.input)
		remaining := uniseg.StringWidth(text)
		for remaining > max(0, inner-3) && text != "" {
			_, rest, cells, _ := uniseg.FirstGraphemeClusterInString(text, -1)
			text = rest
			remaining -= cells
		}
		put(s, x, y, inner, "› "+text, normal)
		s.ShowCursor(x+2+uniseg.StringWidth(text), y)
		if lines > 2 {
			put(s, x, y+2, inner, "Type help for commands", d.style(tcell.ColorSilver, false))
		}
		guide = "Enter Run    Esc Cancel"
	default:
		for i, line := range m.lines(inner) {
			if i < m.cursor {
				continue
			}
			if i-m.cursor >= lines {
				break
			}
			put(s, x, y+i-m.cursor, inner, line, normal)
		}
		if m.kind == "working" {
			guide = "Ctrl+C Cancel session"
		}
		if m.kind == "confirm" {
			guide = "Y Confirm    N / Esc Cancel"
			d.button(rect{x, r.y + r.h - 2, 9, 1}, "y")
			d.button(rect{x + 13, r.y + r.h - 2, 14, 1}, "Esc")
		}
		d.pageRows = max(1, lines)
	}
	put(s, x, r.y+r.h-2, inner, guide, accent)
}

type clickTarget struct {
	rect
	run func() screenIntent
}

func (d *dashboard) click(x, y int) screenIntent {
	for i := len(d.targets) - 1; i >= 0; i-- {
		target := d.targets[i]
		if x >= target.x && x < target.x+target.w && y >= target.y && y < target.y+target.h {
			return target.run()
		}
	}
	return screenIntent{}
}
func (d *dashboard) button(r rect, key string) {
	d.targets = append(d.targets, clickTarget{r, func() screenIntent { return d.key(key) }})
}

// Give empty conflicts one line and use the remaining height for files and commits.
func (d *dashboard) dashboardLayout(a rect) map[int]rect {
	left := a.w * 44 / 100
	right := a.w - left
	status := min(9, a.h-7)
	conflicts := min(max(3, len(d.panels["conflicts"].rows)+2), max(3, a.h/4))
	changes := min(max(4, len(d.panels["changes"].rows)+2), a.h*3/5)
	return map[int]rect{0: {a.x, a.y, left, status}, 1: {left, a.y, right, changes}, 2: {left, a.y + changes, right, a.h - changes}, 3: {a.x, a.y + status, left, a.h - status - conflicts}, 4: {a.x, a.y + a.h - conflicts, left, conflicts}}
}
func (m *dialog) lines(width int) []string {
	width = max(1, width)
	if m.wrapped != nil && m.wrapWidth == width {
		return m.wrapped
	}
	m.wrapWidth = width
	m.wrapped = nil
	for line := range strings.SplitSeq(strings.TrimSuffix(m.text, "\n"), "\n") {
		g := uniseg.NewGraphemes(line)
		var b strings.Builder
		used := 0
		for g.Next() {
			n := g.Width()
			if used+n > width && used > 0 {
				m.wrapped = append(m.wrapped, b.String())
				b.Reset()
				used = 0
			}
			b.WriteString(g.Str())
			used += n
		}
		m.wrapped = append(m.wrapped, b.String())
	}
	m.cursor = clampIndex(m.cursor, len(m.wrapped))
	return m.wrapped
}
