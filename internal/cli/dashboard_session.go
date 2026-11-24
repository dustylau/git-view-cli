package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	gitview "git-view-cli/internal/git"
	"github.com/gdamore/tcell/v2"
)

func (a *app) fullScreen(ctx context.Context, r request) error {
	s, err := tcell.NewScreen()
	if err == nil {
		err = s.Init()
	}
	if err != nil {
		return fmt.Errorf("%w: cannot open terminal screen (%v); try interactive --line", errUsage, err)
	}
	defer s.Fini()
	s.EnableMouse(tcell.MouseButtonEvents)
	return a.runScreen(ctx, s, r, 2*time.Second)
}

type workResult struct {
	update panelUpdate
	text   string
	err    error
}
type screenWork struct {
	kind   string
	done   chan workResult
	cancel context.CancelFunc
}

func (j *screenWork) start(ctx context.Context, kind string, work func(context.Context) workResult) {
	j.stop()
	child, cancel := context.WithCancel(ctx)
	ch := make(chan workResult, 1)
	j.kind, j.done, j.cancel = kind, ch, cancel
	go func() { ch <- work(child) }()
}
func (j *screenWork) stop() {
	if j.done != nil {
		j.cancel()
		<-j.done
		*j = screenWork{}
	}
}

func (a *app) runScreen(ctx context.Context, s tcell.Screen, r request, interval time.Duration) error {
	d := newDashboard(r)
	events := make(chan tcell.Event)
	endEvents := make(chan struct{})
	go s.ChannelEvents(events, endEvents)
	defer func() {
		close(endEvents)
		for range events {
		}
	}()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var job screenWork
	defer job.stop()
	root := r.repo
	refresh := func() {
		query := panelQuery{views: d.visible(), dir: d.dir, limit: d.limit, skip: d.skip}
		if d.updated.IsZero() {
			d.busy = "Loading"
		} else {
			d.busy = "Refreshing"
		}
		repo := root
		job.start(ctx, "refresh", func(c context.Context) workResult {
			update, err := query.load(c, a, repo)
			return workResult{update: update, err: err}
		})
	}
	refresh()
	d.draw(s)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if job.done != nil || d.paused || d.modal != nil {
				continue
			}
			refresh()
		case res := <-job.done:
			kind := job.kind
			job.cancel()
			job = screenWork{}
			d.busy = ""
			if ctx.Err() != nil {
				return ctx.Err()
			}
			switch kind {
			case "refresh":
				if res.err != nil {
					if errors.Is(res.err, gitview.ErrNoWorktree) || errors.Is(res.err, gitview.ErrMissingGit) {
						if d.updated.IsZero() {
							return res.err
						}
					}
					d.stale = displayText(res.err.Error())
					break
				}
				// Freeze the row behind a menu until its action or dismissal. Never
				// silently retarget a selected shortcut during an external Git update.
				if d.modal != nil {
					break
				}
				d.updated = time.Now()
				d.stale = ""
				d.snapshot = res.update.snapshot
				root = d.snapshot.Repository.Root
				for id, rows := range res.update.rows {
					d.panels[id].replace(rows)
					d.panels[id].problem = ""
				}
				for _, id := range d.visible() {
					if msg := res.update.problems[id]; msg != "" {
						d.panels[id].problem = msg
						if d.stale == "" {
							d.stale = titles[id] + " · " + msg
						}
					}
				}
			default:
				if res.err != nil {
					d.modal = &dialog{kind: "detail", title: "Action failed", text: displayText(res.err.Error())}
				} else {
					d.modal = &dialog{kind: "detail", title: kind, text: res.text}
				}
			}
		case ev, ok := <-events:
			if !ok {
				return nil
			}
			hadDialog := d.modal != nil
			var act screenIntent
			switch e := ev.(type) {
			case *tcell.EventResize:
				s.Sync()
			case *tcell.EventError:
				return fmt.Errorf("terminal event: %w", e)
			case *tcell.EventKey:
				act = d.key(keyName(e))
			case *tcell.EventMouse:
				x, y := e.Position()
				pressed := e.Buttons()&tcell.Button1 != 0
				if pressed && !d.buttonDown {
					act = d.click(x, y)
				}
				d.buttonDown = pressed
			}

			switch act.kind {
			case "interrupt":
				return context.Canceled
			case "quit":
				return nil
			case "pause":
				job.stop()
				d.busy = ""
			case "refresh":
				refresh()
			case "tool":
				job.stop()
				d.busy = ""
				if err := s.Suspend(); err != nil {
					return err
				}
				var output bytes.Buffer
				snap, toolErr := a.read(ctx, root)
				if toolErr == nil {
					w := gitview.Workspace{Repository: snap.Repository, Runner: gitview.Process{}}
					toolErr = a.foreground(ctx, w, snap, act.req, &output)
				}
				if err := s.Resume(); err != nil {
					return fmt.Errorf("restore terminal: %w", err)
				}
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if toolErr != nil {
					d.modal = &dialog{kind: "detail", title: "Tool failed", text: displayText(toolErr.Error()) + "\n" + output.String()}
				} else {
					d.modal = &dialog{kind: "detail", title: "Index after tool", text: output.String()}
				}
			case "index", "detail":
				name := act.req.name
				d.modal = &dialog{kind: "working", title: name, text: "Working…"}
				d.busy = "Working"
				job.start(ctx, name, func(c context.Context) workResult { return a.screenAction(c, root, act) })
			default:
				if hadDialog && d.modal == nil && !d.paused && job.done == nil {
					refresh()
				}
			}
		}
		d.draw(s)
	}
}

func (a *app) screenAction(ctx context.Context, repo string, act screenIntent) workResult {
	snap, err := a.read(ctx, repo)
	if err != nil {
		return workResult{err: err}
	}
	w := gitview.Workspace{Repository: snap.Repository, Runner: gitview.Process{}}
	if act.kind == "index" {
		if !sameHead(snap.Branch, act.head) {
			return workResult{err: errors.New("HEAD changed during confirmation; select the file again")}
		}
		var output bytes.Buffer
		worker := *a
		worker.out = &output
		act.req.yes = true
		err := worker.index(ctx, w, snap, act.req)
		return workResult{text: output.String(), err: err}
	}
	text, err := renderView(ctx, w, snap, act.req)
	return workResult{text: text, err: err}
}

func sameHead(a, b gitview.Branch) bool {
	return a.Name == b.Name && a.OID == b.OID && a.Detached == b.Detached && a.Unborn == b.Unborn
}
