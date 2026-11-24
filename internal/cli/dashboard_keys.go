package cli

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	gitview "git-view-cli/internal/git"
	"github.com/gdamore/tcell/v2"
)

type binding struct{ key, label string }
type screenIntent struct {
	kind string
	req  request
	head gitview.Branch
}

func intent(kind string) screenIntent { return screenIntent{kind: kind} }

var panelHelp = map[string]string{
	"status":    "Branch, upstream, local divergence and worktree totals.",
	"changes":   "Index and worktree codes appear beside each changed path.",
	"files":     "Browse the working tree. Select a directory to open it.",
	"commits":   "Commits reachable from HEAD, newest first.",
	"conflicts": "Inspect the base, ours and theirs stages still in the index.",
}

func (d *dashboard) bindings() []binding {
	id := d.focused()
	row := d.panels[id].current()
	var b []binding
	if d.view != "watch" {
		if row != nil {
			switch id {
			case "changes":
				b = append(b, binding{"Enter", "Inspect diff"})
				if row.index != '.' && row.kind != "untracked" {
					if row.worktree != '.' {
						b = append(b, binding{"d", "Staged diff"})
					}
					b = append(b, binding{"u", "Unstage file"})
				}
				if row.worktree != '.' && row.worktree != 'D' {
					b = append(b, binding{"s", "Stage file"})
				}
				if row.worktree == 'D' || row.kind == "conflict" {
					b = append(b, binding{"x", "Stage deletion"})
				}
				if row.worktree != 'D' && (row.index != 'D' || row.worktree != '.') {
					b = append(b, binding{"e", "Edit file"})
				}
			case "files":
				if row.kind == "directory" {
					b = append(b, binding{"Enter", "Open directory"})
				} else {
					b = append(b, binding{"Enter", "Inspect diff"}, binding{"h", "File history"})
					if row.kind == "file" {
						b = append(b, binding{"e", "Edit file"})
					}
				}
			case "commits":
				b = append(b, binding{"Enter", "Show commit"})
			case "conflicts":
				b = append(b, binding{"Enter", "Inspect stages"}, binding{"e", "Edit conflict"}, binding{"m", "Run mergetool"}, binding{"s", "Stage resolution"}, binding{"x", "Stage deletion"})
			}
		}
		if id == "files" && d.dir != "." {
			b = append(b, binding{"Backspace", "Parent directory"})
		}
		if id == "commits" {
			if len(d.panels[id].rows) == d.limit {
				b = append(b, binding{"]", "Next page"})
			}
			if d.skip > 0 {
				b = append(b, binding{"[", "Previous page"})
			}
		}
	}
	switch d.view {
	case "dashboard":
		b = append(b, binding{"f", "Expand panel"})
	case "watch":
	default:
		b = append(b, binding{"f", "Return to dashboard"})
	}
	if len(d.visible()) > 1 {
		b = append(b, binding{"Tab", "Next panel"}, binding{"Backtab", "Previous panel"})
	}
	if row != nil {
		b = append(b, binding{"Down", "Next row"}, binding{"Up", "Previous row"}, binding{"PgDn", "Page down"}, binding{"PgUp", "Page up"})
	}
	if d.paused {
		b = append(b, binding{"p", "Resume live updates"})
	} else {
		b = append(b, binding{"p", "Pause live updates"})
	}
	b = append(b, binding{"r", "Refresh"})
	if d.view == "watch" {
		if !d.readOnly {
			b = append(b, binding{"Esc", "Return to workspace"})
		}
	} else {
		b = append(b, binding{":", "Run a command"}, binding{"w", "Watch status and changes"})
		for i, v := range viewNames {
			b = append(b, binding{strconv.Itoa(i + 1), "Open " + titles[v]})
		}
	}
	return append(b, binding{"q", "Quit"})
}

func keyName(e *tcell.EventKey) string {
	if e.Key() == tcell.KeyRune {
		return string(e.Rune())
	}
	switch e.Key() {
	case tcell.KeyF1:
		return "?"
	case tcell.KeyEsc:
		return "Esc"
	case tcell.KeyEnter:
		return "Enter"
	case tcell.KeyTAB:
		return "Tab"
	case tcell.KeyBacktab:
		return "Backtab"
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		return "Backspace"
	case tcell.KeyPgDn:
		return "PgDn"
	case tcell.KeyPgUp:
		return "PgUp"
	case tcell.KeyUp:
		return "Up"
	case tcell.KeyDown:
		return "Down"
	case tcell.KeyCtrlC:
		return "Ctrl+C"
	}
	return ""
}

func (d *dashboard) key(key string) screenIntent {
	if key == "Ctrl+C" {
		return intent("interrupt")
	}
	if d.modal != nil {
		return d.dialogKey(key)
	}
	b := d.bindings()
	if key == "?" {
		id := d.focused()
		d.modal = &dialog{kind: "menu", title: titles[id] + " shortcuts", text: panelHelp[id], commands: b}
		return screenIntent{}
	}
	if slices.ContainsFunc(b, func(b binding) bool { return b.key == key }) {
		return d.activate(key)
	}
	return screenIntent{}
}

func (d *dashboard) activate(key string) screenIntent {
	id := d.focused()
	p := d.panels[id]
	row := p.current()
	switch key {
	case "q":
		return intent("quit")
	case "r":
		return intent("refresh")
	case "p":
		d.paused = !d.paused
		if d.paused {
			return intent("pause")
		}
		return intent("refresh")
	case "f":
		if d.view == "dashboard" {
			return d.navigate(id)
		}
		d.navigate("dashboard")
		d.focus = slices.Index(dashboardPanels, id)
		return intent("refresh")
	case "Tab", "Backtab":
		step := 1
		if key == "Backtab" {
			step = -1
		}
		n := len(d.visible())
		d.focus = (d.focus + step + n) % n
	case "Down", "Up", "PgDn", "PgUp":
		p.selected = clampIndex(p.selected+scrollStep(key, d.pageRows), len(p.rows))
	case "1", "2", "3", "4", "5", "6":
		return d.navigate(viewNames[int(key[0]-'1')])
	case ":":
		d.modal = &dialog{kind: "command", title: "Run a command"}
	case "w":
		return d.openWatch([]string{"status", "changes"})
	case "Esc":
		d.view, d.focus = d.returnView, d.returnFocus
		d.panelContext, d.returnPanels = d.returnPanels, panelContext{}
		return intent("refresh")
	case "]", "[":
		if key == "]" {
			d.skip += d.limit
		} else {
			d.skip = max(0, d.skip-d.limit)
		}
		*p = panel{}
		return intent("refresh")
	case "Backspace":
		d.dir = path.Dir(d.dir)
		*p = panel{}
		return intent("refresh")
	default:
		if row == nil {
			return screenIntent{}
		}
		r := request{paths: []string{row.value}, limit: 20}
		switch key {
		case "Enter":
			switch id {
			case "commits":
				r.name = "show"
				r.revision = row.value
				r.paths = nil
			case "files":
				if row.kind == "directory" {
					d.dir = row.value
					*p = panel{}
					return intent("refresh")
				}
				r.name = "diff"
			case "changes":
				r.name = "diff"
				r.staged = row.worktree == '.'
			case "conflicts":
				d.modal = &dialog{kind: "detail", title: "Conflict stages", text: row.label + "\n\n" + row.detail}
				return screenIntent{}
			}
		case "d":
			r.name = "diff"
			r.staged = true
		case "h":
			r.name = "history"
		case "s", "x":
			r.name = "stage"
			r.remove = key == "x"
		case "u":
			r.name = "unstage"
		case "e":
			r.name = "edit"
			if id == "conflicts" {
				r.name = "resolve"
				r.editor = true
			}
		case "m":
			r.name = "resolve"
			r.tool = true
		}
		return d.request(r)
	}
	return screenIntent{}
}
func scrollStep(key string, page int) int {
	switch key {
	case "Up":
		return -1
	case "PgUp":
		return -max(1, page)
	case "PgDn":
		return max(1, page)
	default:
		return 1
	}
}
func (d *dashboard) navigate(id string) screenIntent {
	d.view = id
	d.focus = 0
	return intent("refresh")
}
func (d *dashboard) openWatch(views []string) screenIntent {
	d.returnView, d.returnFocus = d.view, d.focus
	d.returnPanels, d.panelContext = d.panelContext, newPanelContext()
	d.watchViews = views
	return d.navigate("watch")
}
func (d *dashboard) request(r request) screenIntent {
	if d.snapshot.Repository.Root == "" {
		d.modal = &dialog{kind: "detail", title: "Repository", text: "Waiting for repository data."}
		return screenIntent{}
	}
	switch r.name {
	case "stage", "unstage":
		verb := r.name
		if r.remove {
			verb = "stage deletion"
		}
		paths := make([]string, len(r.paths))
		for i, p := range r.paths {
			paths[i] = strconv.QuoteToGraphic(p)
		}
		d.modal = &dialog{kind: "confirm", title: "Confirm index change", text: verb + "\n" + strings.Join(paths, "\n"), action: r, branch: d.snapshot.Branch}
	case "resolve", "edit":
		return screenIntent{kind: "tool", req: r}
	default:
		return screenIntent{kind: "detail", req: r}
	}
	return screenIntent{}
}
func (d *dashboard) command(line string) screenIntent {
	args, err := splitLine(line)
	if len(args) == 0 && err == nil {
		return screenIntent{}
	}
	var r request
	if err == nil {
		before, _, _ := cutPaths(args)
		if slices.ContainsFunc(before, func(v string) bool { return v == "--repo" || strings.HasPrefix(v, "--repo=") }) {
			err = fmt.Errorf("this session uses one repository")
		} else {
			r, err = parseRequest(args)
		}
	}
	if err != nil {
		d.modal = &dialog{kind: "detail", title: "Command error", text: displayText(err.Error())}
		return screenIntent{}
	}
	switch r.name {
	case "help":
		d.modal = &dialog{kind: "detail", title: "Command reference", text: helpText}
	case "version":
		d.modal = &dialog{kind: "detail", title: "Version", text: "git-view " + Version}
	case "interactive", "dashboard":
		return d.navigate("dashboard")
	case "status", "changes", "conflicts":
		return d.navigate(r.name)
	case "files":
		dir := "."
		if len(r.paths) > 0 {
			dir = r.paths[0]
		}
		if dir != d.dir {
			d.dir = dir
			*d.panels["files"] = panel{}
		}
		return d.navigate("files")
	case "log":
		if r.limit != d.limit || r.skip != d.skip {
			*d.panels["commits"] = panel{}
		}
		d.limit, d.skip = r.limit, r.skip
		return d.navigate("commits")
	case "watch":
		return d.openWatch(r.views)
	default:
		return d.request(r)
	}
	return screenIntent{}
}
func (d *dashboard) dialogKey(key string) screenIntent {
	m := d.modal
	if m.kind == "working" {
		return screenIntent{}
	}
	if key == "Esc" {
		d.modal = nil
		return screenIntent{}
	}
	switch m.kind {
	case "menu":
		if key == "Enter" {
			chosen := m.commands[m.cursor].key
			d.modal = nil
			return d.activate(chosen)
		}
		if key == "?" {
			d.modal = nil
			return screenIntent{}
		}
		if key == "Up" || key == "Down" || key == "PgUp" || key == "PgDn" {
			m.cursor = clampIndex(m.cursor+scrollStep(key, d.pageRows), len(m.commands))
		} else if slices.ContainsFunc(m.commands, func(b binding) bool { return b.key == key }) {
			d.modal = nil
			return d.activate(key)
		}
	case "confirm":
		if key == "Up" || key == "Down" || key == "PgUp" || key == "PgDn" {
			m.cursor = clampIndex(m.cursor+scrollStep(key, d.pageRows), len(m.wrapped))
		}
		if key == "y" || key == "Y" {
			d.modal = nil
			return screenIntent{kind: "index", req: m.action, head: m.branch}
		}
		if key == "n" || key == "N" || key == "Enter" {
			d.modal = nil
		}
	case "detail":
		if key == "Enter" || key == "q" {
			d.modal = nil
			return screenIntent{}
		}
		if key == "Up" || key == "Down" || key == "PgUp" || key == "PgDn" {
			m.cursor = clampIndex(m.cursor+scrollStep(key, d.pageRows), len(m.wrapped))
		}
	case "command":
		switch key {
		case "Backspace":
			if len(m.input) > 0 {
				m.input = m.input[:len(m.input)-1]
			}
		case "Enter":
			d.modal = nil
			return d.command(string(m.input))
		default:
			if utf8.RuneCountInString(key) == 1 && len(m.input) < 8192 {
				m.input = append(m.input, []rune(key)[0])
			}
		}
	}
	return screenIntent{}
}
