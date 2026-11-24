# ADR 0007: Full-screen terminal sessions

Status: Accepted

Use tcell for screen ownership, styled terminal cells, key events, resize and suspension. Its simulated screen can drive the same rendering and input code in tests. Keep the [line-oriented session](0006-v1-terminal.md) available for users who need a scrolling transcript.

One event loop owns the screen. Bounded Git reads run in a cancellable worker. Rows retain literal paths or object IDs alongside their escaped labels. Derive the shortcut bar and actionable help from the same bindings used for input. Continue using the existing Git adapter and command handlers for tools and index operations.
