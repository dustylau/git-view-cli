package cli

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	gitview "git-view-cli/internal/git"
)

// Rows carry the raw Git operand separately from every string drawn on screen.
type screenRow struct {
	value, kind        string
	tag, label, detail string
	index, worktree    byte
}
type panel struct {
	problem  string
	rows     []screenRow
	selected int
	loaded   bool
}

func (p *panel) replace(rows []screenRow) {
	if old := p.current(); old != nil {
		for i := range rows {
			if rows[i].value == old.value && rows[i].kind == old.kind {
				p.selected = i
				break
			}
		}
	}
	p.rows = rows
	p.loaded = true
	p.selected = clampIndex(p.selected, len(rows))
}
func clampIndex(i, n int) int { return max(0, min(i, n-1)) }
func (p *panel) current() *screenRow {
	if p.selected < 0 || p.selected >= len(p.rows) {
		return nil
	}
	return &p.rows[p.selected]
}

var dashboardPanels = []string{"status", "changes", "commits", "files", "conflicts"}
var viewNames = []string{"dashboard", "status", "changes", "files", "commits", "conflicts"}
var titles = map[string]string{"dashboard": "Dashboard", "status": "Status", "changes": "Changes", "files": "Files", "commits": "Commits", "conflicts": "Conflicts", "watch": "Watch"}
var emptyPanel = map[string]string{"changes": "Working tree clean", "files": "Empty directory", "conflicts": "No conflicts", "commits": "No commits on this page"}

type dialog struct {
	wrapped           []string
	wrapWidth         int
	kind, title, text string
	cursor            int
	input             []rune
	commands          []binding
	action            request
	branch            gitview.Branch
}
type panelContext struct {
	panels      map[string]*panel
	dir         string
	skip, limit int
}

func newPanelContext() panelContext {
	c := panelContext{panels: make(map[string]*panel), dir: ".", limit: 20}
	for _, id := range viewNames[1:] {
		c.panels[id] = &panel{}
	}
	return c
}

type dashboard struct {
	panelContext
	returnPanels           panelContext
	targets                []clickTarget
	buttonDown             bool
	pageRows               int
	view                   string
	watchViews             []string
	readOnly, paused, mono bool
	returnView             string
	returnFocus, focus     int
	snapshot               gitview.Snapshot
	modal                  *dialog
	busy, stale            string
	updated                time.Time
}

func newDashboard(r request) *dashboard {
	d := &dashboard{view: "dashboard", readOnly: r.name == "watch", watchViews: r.views, panelContext: newPanelContext(), mono: os.Getenv("NO_COLOR") != ""}
	if d.readOnly {
		d.view = "watch"
	}
	return d
}
func (d *dashboard) visible() []string {
	switch d.view {
	case "dashboard":
		return dashboardPanels
	case "watch":
		return d.watchViews
	default:
		return []string{d.view}
	}
}
func (d *dashboard) focused() string { return d.visible()[d.focus] }

func displayText(s string) string {
	q := strconv.QuoteToGraphic(s)
	return q[1 : len(q)-1]
}

type panelQuery struct {
	views       []string
	dir         string
	limit, skip int
}
type panelUpdate struct {
	problems map[string]string
	snapshot gitview.Snapshot
	rows     map[string][]screenRow
}

func (q panelQuery) load(ctx context.Context, a *app, repo string) (panelUpdate, error) {
	s, err := a.read(ctx, repo)
	if err != nil {
		return panelUpdate{}, err
	}
	w := gitview.Workspace{Repository: s.Repository, Runner: gitview.Process{}}
	result := panelUpdate{snapshot: s, rows: make(map[string][]screenRow), problems: make(map[string]string)}
	for _, id := range q.views {
		rows, err := q.panelRows(ctx, w, s, id)
		if err != nil {
			if ctx.Err() != nil {
				return panelUpdate{}, ctx.Err()
			}
			result.problems[id] = displayText(err.Error())
			continue
		}
		result.rows[id] = rows
	}
	return result, nil
}
func (q panelQuery) panelRows(ctx context.Context, w gitview.Workspace, s gitview.Snapshot, id string) ([]screenRow, error) {
	var rows []screenRow
	switch id {
	case "status":
		branch := s.Branch
		upstream, divergence := "none", "unavailable"
		if branch.Upstream != "" {
			upstream = displayText(branch.Upstream)
		}
		if branch.CountsKnown {
			divergence = fmt.Sprintf("↑%d  ↓%d (local refs)", branch.Ahead, branch.Behind)
		}
		state := "clean"
		if len(s.Changes) > 0 {
			state = "dirty"
		}
		staged, unstaged, untracked, conflicts := changeCounts(s.Changes)
		for _, item := range [][2]string{
			{"Branch", branchLabel(branch)}, {"Upstream", upstream}, {"Sync", divergence}, {"Worktree", state},
			{"Changes", fmt.Sprintf("%d staged · %d unstaged", staged, unstaged)},
			{"Paths", fmt.Sprintf("%d untracked · %d conflicts", untracked, conflicts)},
			{"Root", displayText(s.Repository.Root)},
		} {
			rows = append(rows, screenRow{value: item[0], tag: item[0], label: item[1]})
		}
	case "changes":
		for _, c := range s.Changes {
			label := displayText(c.Path)
			if c.Original != "" {
				label = displayText(c.Original) + " → " + label
			}
			kind := "change"
			if c.Conflict {
				kind = "conflict"
			} else if c.Untracked {
				kind = "untracked"
			}
			rows = append(rows, screenRow{value: c.Path, kind: kind, tag: string([]byte{c.Index, c.Worktree}), label: label, index: c.Index, worktree: c.Worktree})
		}
	case "commits":
		page, err := w.Log(ctx, s.Branch, "", q.limit, q.skip)
		if err != nil {
			return nil, err
		}
		for _, c := range page {
			rows = append(rows, screenRow{value: c.OID, tag: displayText(c.OID[:min(8, len(c.OID))]), label: displayText(c.Subject), detail: displayText(c.Author) + " · " + displayText(c.Time)})
		}
	case "files":
		files, err := w.Files(ctx, q.dir)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			rows = append(rows, screenRow{value: f.Path, kind: f.Kind, tag: f.Kind, label: displayText(f.Path), detail: f.State})
		}
	case "conflicts":
		conflicts, err := w.Conflicts(ctx)
		if err != nil {
			return nil, err
		}
		for _, c := range conflicts {
			var lines []string
			for n, stage := range []string{"", "base", "ours", "theirs"} {
				if c.Stages[n] != "" {
					lines = append(lines, stage+"  "+displayText(c.Stages[n]))
				}
			}
			rows = append(rows, screenRow{value: c.Path, tag: "UU", label: displayText(c.Path), detail: strings.Join(lines, "\n")})
		}
	default:
		return nil, fmt.Errorf("unknown panel %q", id)
	}
	return rows, nil
}
