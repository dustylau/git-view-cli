package cli

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	gitview "git-view-cli/internal/git"
	"github.com/gdamore/tcell/v2"
)

func TestScreenEntries(t *testing.T) {
	for _, args := range [][]string{{"dashboard"}, {"interactive", "--line"}, {"watch", "--line", "--views", "changes"}} {
		r, err := parseRequest(args)
		if err != nil || r.line != (args[0] != "dashboard") {
			t.Fatalf("%v: %+v %v", args, r, err)
		}
	}
	if _, err := parseRequest([]string{"status", "--line"}); err == nil {
		t.Fatal("one-shot accepted --line")
	}
}
func TestDashboardLayout(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	d := newDashboard(request{name: "interactive"})
	d.snapshot = gitview.Snapshot{Repository: gitview.Repository{Root: "/work/project"}, Branch: gitview.Branch{Name: "feature"}}
	for _, size := range [][2]int{{110, 30}, {52, 24}, {30, 10}, {1, 1}} {
		s.SetSize(size[0], size[1])
		d.draw(s)
		screen := screenText(s)
		if size[0] > 50 {
			for _, want := range []string{"Dashboard", "Status", "Changes", "Commits", "Conflicts", "? Menu"} {
				if !strings.Contains(screen, want) {
					t.Errorf("%v missing %q\n%s", size, want, screen)
				}
			}
		}
	}
}
func screenText(s tcell.Screen) string {
	var b strings.Builder
	w, h := s.Size()
	for y := 0; y < h; y++ {
		for x := 0; x < w; {
			cell, _, width := s.Get(x, y)
			b.WriteString(cell)
			x += max(1, width)
		}
		b.WriteByte('\n')
	}
	return b.String()
}
func TestContextMenuUsesSelectedPath(t *testing.T) {
	d := newDashboard(request{name: "interactive"})
	d.snapshot.Repository.Root = t.TempDir()
	d.key("3")
	d.panels["changes"].replace([]screenRow{{value: "-a\tΩ", kind: "change", label: "visible", index: '.', worktree: 'M'}})
	d.key("?")
	if d.modal == nil || d.modal.title != "Changes shortcuts" {
		t.Fatal(d.modal)
	}
	for idx, b := range d.modal.commands {
		if b.key == "s" {
			d.modal.cursor = idx
			break
		}
	}
	d.key("Enter")
	if d.modal == nil || d.modal.kind != "confirm" || d.modal.action.paths[0] != "-a\tΩ" {
		t.Fatalf("target %+v", d.modal)
	}
	if intent := d.key("Esc"); intent.kind != "" || d.modal != nil {
		t.Fatal("cancelled confirmation submitted")
	}
	d.key("s")
	if intent := d.key("y"); intent.kind != "index" || intent.req.paths[0] != "-a\tΩ" {
		t.Fatalf("%+v", intent)
	}
}
func TestWatchMenuAndStableSelection(t *testing.T) {
	d := newDashboard(request{name: "watch", views: []string{"changes", "commits"}})
	d.panels["changes"].replace([]screenRow{{value: "first"}, {value: "keep"}})
	d.key("Down")
	d.panels["changes"].replace([]screenRow{{value: "new"}, {value: "first"}, {value: "keep"}})
	if d.panels["changes"].current().value != "keep" {
		t.Fatal("selection moved")
	}
	d.key("?")
	for _, b := range d.modal.commands {
		if b.key == "s" || b.key == "e" || b.key == ":" {
			t.Fatalf("Watch offers %+v", b)
		}
	}
	d.key("Esc")
	d.key("Tab")
	if d.focused() != "commits" {
		t.Fatal("Tab did not focus commits")
	}
	d.key("p")
	if !d.paused {
		t.Fatal("Watch did not pause")
	}
}

type recordingScreen struct {
	tcell.Screen
	frames chan string
}

func (s recordingScreen) Show() {
	s.Screen.Show()
	select {
	case s.frames <- screenText(s.Screen):
	default:
	}
}
func TestLiveScreenRemainsResponsive(t *testing.T) {
	sim := tcell.NewSimulationScreen("UTF-8")
	if err := sim.Init(); err != nil {
		t.Fatal(err)
	}
	defer sim.Fini()
	sim.SetSize(100, 25)
	screen := recordingScreen{sim, make(chan string, 64)}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	release := make(chan struct{})
	n := 0
	root := t.TempDir()
	a := app{read: func(ctx context.Context, dir string) (gitview.Snapshot, error) {
		n++
		if n == 1 {
			select {
			case <-release:
			case <-ctx.Done():
				return gitview.Snapshot{}, ctx.Err()
			}
		}
		if n == 2 {
			return gitview.Snapshot{}, errors.New("index busy")
		}
		return gitview.Snapshot{Repository: gitview.Repository{Root: root}, Branch: gitview.Branch{Name: "topic"}}, nil
	}}
	done := make(chan error, 1)
	r, _ := parseRequest([]string{"watch", "--views", "status,changes"})
	go func() { done <- a.runScreen(ctx, screen, r, 100*time.Millisecond) }()
	wait := func(text string, absent ...string) {
		t.Helper()
		for {
			select {
			case frame := <-screen.frames:
				if strings.Contains(frame, text) && !slices.ContainsFunc(absent, func(p string) bool { return strings.Contains(frame, p) }) {
					return
				}
			case <-ctx.Done():
				t.Fatal("waiting for " + text)
			case err := <-done:
				t.Fatalf("ended: %v", err)
			}
		}
	}
	key := func(k tcell.Key, ch rune) {
		t.Helper()
		if err := sim.PostEvent(tcell.NewEventKey(k, ch, tcell.ModNone)); err != nil {
			t.Fatal(err)
		}
	}
	wait("Loading")
	key(tcell.KeyRune, '?')
	wait("Status shortcuts")
	key(tcell.KeyEsc, 0)
	// Wait for dismissal before letting a result reach the open-menu guard.
	wait("Branch, upstream", "Status shortcuts")
	close(release)
	wait("topic")
	wait("index busy")
	wait("Live ")
	key(tcell.KeyRune, 'p')
	wait("Paused")
	key(tcell.KeyRune, 'q')
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
func TestDashboardPointerAndWrappedConfirmation(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(92, 24)
	d := newDashboard(request{name: "interactive"})
	d.snapshot.Repository.Root = t.TempDir()
	d.draw(s)
	d.click(2, 23)
	if d.modal == nil || d.modal.title != "Status shortcuts" {
		t.Fatal("footer did not open the focused menu")
	}
	d.key("Esc")
	d.key("3")
	target := strings.Repeat("long-folder/", 12) + "end.txt"
	d.panels["changes"].replace([]screenRow{{value: target, kind: "change", worktree: 'M'}})
	d.key("s")
	d.draw(s)
	if !strings.Contains(screenText(s), "end.txt") {
		t.Fatal("confirmation hides the end of the path")
	}
	d.key("Esc")
	d.key("1")
	d.draw(s)
	if !strings.Contains(screenText(s), "Files") {
		t.Fatal("missing file browser")
	}
}
func TestShortcutsMatchFileState(t *testing.T) {
	d := newDashboard(request{name: "interactive"})
	d.key("3")
	for _, tc := range []struct {
		row              screenRow
		include, exclude string
	}{
		{screenRow{kind: "untracked", index: '?', worktree: '?'}, "se", "udx"},
		{screenRow{kind: "change", index: 'M', worktree: '.'}, "ue", "sx"},
		{screenRow{kind: "change", index: '.', worktree: 'D'}, "x", "sue"},
	} {
		d.panels["changes"].replace([]screenRow{tc.row})
		keys := map[string]bool{}
		for _, b := range d.bindings() {
			keys[b.key] = true
		}
		for _, k := range tc.include {
			if !keys[string(k)] {
				t.Errorf("%+v missing %c", tc.row, k)
			}
		}
		for _, k := range tc.exclude {
			if keys[string(k)] {
				t.Errorf("%+v offered %c", tc.row, k)
			}
		}
	}
}
func TestWatchRestoresBrowserContext(t *testing.T) {
	d := newDashboard(request{name: "interactive"})
	d.command("files -- nested")
	p := d.panels["files"]
	p.replace([]screenRow{{value: "nested/file"}})
	d.skip = 20
	d.openWatch([]string{"files", "commits"})
	if d.dir != "." || d.skip != 0 || d.panels["files"].current() != nil {
		t.Fatal("Watch did not start at the root")
	}
	d.key("Esc")
	if d.dir != "nested" || d.skip != 20 || d.panels["files"] != p || d.focused() != "files" {
		t.Fatal("lost browser context")
	}
}
func TestPanelMenuShortcutAndFocus(t *testing.T) {
	d := newDashboard(request{name: "interactive"})
	d.key("Tab")
	d.key("?")
	d.key("f")
	if d.modal != nil || d.view != "changes" {
		t.Fatal("menu shortcut did not expand Changes")
	}
	d.key("f")
	if d.view != "dashboard" || d.focused() != "changes" {
		t.Fatal("dashboard lost focused panel")
	}
}
