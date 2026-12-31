# Plan 0012: Full-screen dashboard and contextual help

## Specification

Implement [TUI-001](../SPECIFICATION.md#tui-001-full-screen-terminal-sessions) and [ADR 0007](../adr/0007-full-screen-sessions.md). Preserve the v1 plain CLI, foreground tools and explicit mutation consent.

## Strategy

1. Specify the full-screen entry points and preserve the existing line session as an option.
2. Bind executable Gherkin scenarios for discovery and terminal requirements. Record the missing behavior.
3. Drive dashboard composition, layout, focus, stable row identity and actionable help through simulated-screen and focused Go tests.
4. Connect background refresh, navigation, selected-row commands, confirmation and foreground handoff to existing services.
5. Verify native terminal restoration, packaging notices, race behavior, documentation and all repository quality checks. Review and commit the feature branch.

## Checklist

- [x] Clean branch from v1.0.0, specification, command contract and architectural decision.
- [x] Executable BDD red and green.
- [x] Focused TDD for layout, help, navigation and live data.
- [x] Screen ownership, Git actions and public entry points verified.
- [x] Docs, dependency notices, formatting, analysis and tests verified.
- [x] Reviewed and committed all scoped work on the feature branch.

## Validation evidence

Started from b2cc7a1 on feat/terminal-dashboard.

BDD red: `go test ./tests/acceptance -run 'TestCLI/(Discover_the_dashboard|Dashboard_reports|The_scrolling)' -count=1` failed three scenarios. Help omitted the dashboard and shortcut menu. The executable rejected `dashboard` and `interactive --line` before the terminal check.

The three discovery scenarios passed after wiring the public entry points. Focused tests first failed on missing screen/model behavior, inappropriate shortcuts for untracked or deleted files, and lost file/page context in Watch. The same cases now pass. A race-suite run exposed a test releasing its blocked read before the shortcut menu had actually closed. The test now waits for the dismissal frame and passed 15 consecutive Windows runs.

- Windows/amd64 with Go 1.27.4 and Git 2.49.0.windows.1 passed the Go suite, native console and Ctrl+C checks, gofmt, vet, module verification, Staticcheck v0.8.2 and govulncheck v1.10.0. The vulnerability scan returned no findings.
- Linux/amd64 passed both mounted Docker scenarios with the race detector. The extracted Linux ZIP passed the line and full-screen session flows in an Ubuntu 24.04 WSL pseudo-terminal. A full-screen Watch interrupt returned 130 and restored the terminal attributes.
- Both terminal flows observed external Git changes, editor handoff, index confirmation and terminal restoration. Simulated screens exercised 110×30 through 1×1, contextual menu execution, mouse selection, long path wrapping, stale recovery and responsive input during a blocked refresh.
- Packaging acceptance initially failed on missing third-party notices. All four development ZIPs subsequently passed archive, notice, architecture and SHA-256 checks. The extracted Windows and Linux amd64 executables ran locally. Neither arm64 executable was exercised on native hardware in this checkout.
- Documentation format, lint, link checks and BDD passed. The Python container, CI and packaging unit suites and staged whitespace checks passed.

## Risks and open decisions

Updates reconcile every two seconds. Live throughput depends on the visible Git queries and worktree size. The four `1.1.0-dev` archives are local development builds. Public release and native arm64 qualification remain separate milestones.
