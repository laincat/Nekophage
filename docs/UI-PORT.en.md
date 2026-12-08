# Interface port record (MyGo 1.0)

English | [简体中文](UI-PORT.md)

The interface the app has now is the native one written for MyGo 0.11.1, rewritten for MyGo 1.0's retained views and signals. The blueprint is an unmerged branch of 19 commits; this was a rewrite from it, not a merge or a cherry-pick, one screen at a time.

What counts as done (changed 2026-12-08): **every function has to work and every contract has to be reached**; looks are not the bar, and the visual pass is a later round of its own. The temporary styles below are that round's input, not a defect list.

## Stages and results

| Stage | What it covers | Result |
|---|---|---|
| C1 | Appearance preference (dark by default) and its persistence, one fill and one system-following window, page palettes matching the Go palette | Ported |
| C2 | Loading, empty and failed states with skeletons, in one place (`internal/ui/state.go`), shared by six screens; the search's empty and failed screens offer a retry | Ported |
| C3 | The six top-level windows draw their own caption (main, sources, novel, video list, player, reader); dragging, double-click, the three buttons and edge resizing driven for real | Ported |
| C4 | An app-level settings page (appearance, data directory, sources, backup), and the header back on one row | Ported |
| C5 | The detail page's cover box, skeleton and retry after a failure; the search field focused once; shelf, source favourites and category on the shared empty state | Ported |
| C6 | A backup import that reports progress per source and names what it could not install as `FailedSource{Key, Reason, Retryable}`; a real .venera exported, read back and installed | Ported |
| C7 | Video posters and keyframes, a source trailer kept apart from the main player | Ported |
| C8 | The reader's page place, closing and reopening back to the same chapter and page, arrow keys that belong to the controls they are pressed into, the temporary switches removed, and the ledger closed | Ported |

## Rule: which windows draw their own caption

The test is "would the user place and minimise this on its own", not how large it is.

- Own caption: the six top-level windows — main, sources, novel, video list, player, reader.
- System title bar: every dialog (comments, source dialogs, verification and sign-in, AI, source logs, source code).
- Outside Windows the system title bar is used everywhere, through one platform branch in `internal/presentation`; there is no second drawing path.
- The caption holds the app name and the page title. Source selection stays in the content: moving it into the drag area needs hit testing and a story for the drop-down's layer, which is interaction polish.

## State views

- The three states (loading, empty, failed) are drawn in one place, in the palette's tones rather than a literal red.
- A loading screen keeps the shape of what is coming: a grid, a list of rows, or a detail panel, chosen per screen.
- A failure says what failed, offers the way back, and leaves its text selectable; one failed line inside a panel uses `stateErrorLine`.
- The old one-line loading fallback was removed in C8: its environment variable, the development option that also chose it, and the second drawing of the same states are gone, and the six call sites draw their skeleton directly. The names live in the ledger outside the repository, so a search for them in this tree stays empty.

## Reader: place and reopening

- The page reports its own place: the `#place` node says "page N of M · P%", with `data-page`, `data-pages` and `data-percent` for a probe to read. The reopen assertion is based on it.
- The app puts the page and percentage it recorded for that comic and chapter into the reader's address (`resumePage`, `resumePercent`); the page prefers it and falls back to its own pixel offset.
- The page wins over the pixel on purpose: pages above the place are unmeasured when a chapter is opened again, so the same pixel offset lands inside a neighbouring page.
- Closing the window destroys it and its page, so `ensureReader` makes a new one; without that, reopening the reader showed an empty window.

## Verified

| Fact | How |
|---|---|
| Closing and reopening returns to the same chapter and page | `uicheck -reopen-reader`: the fixture's second chapter (3 pages) and the real source mangabz volume 4 (92 pages) both came back to the same chapter and page; both negatives (window recreation removed, restore disabled) failed for the right reason |
| The caption can be driven by real input | `scripts/windows-caption-check.ps1`: drag, double-click maximise and restore, the three buttons, bottom-right resize — six checks, unattended, all pass |
| The reader window really places its page | `uicheck -require-reader-shown` asks the window tree for a visible WebView; verified in both directions |
| The reader keeps its keys out of controls | `readercheck -keys`: a focused field leaves the page still, the page scrolls under the pointer |
| Imported failures can be checked from the products | A backup with one good and two bad sources: progress per source in order, and each failed source with its reason and whether it is worth retrying |
| Following the system appearance applies at once | Flipping `AppsUseLightTheme` and broadcasting `WM_SETTINGSCHANGE` repaints the native window and the embedded page immediately |

## Not verified

- **Running on macOS**: the CI job only proves it compiles and that the headless paths run; the interface has not been used by hand on a Mac.
- **A real 125% / 150% desktop**: only captures made with MyGo's zoom the way those scales lay out; the driver's key and button offsets are unverified at real scaling.
- **IME end to end**: the search field is MyGo's own text control, and injected keys cannot produce a composition through `SendInput`; typing one through a real input method is still to do.
- **Source selection in the caption**: deliberately not done, per the rule above; it is interaction polish.

## Temporary styles (the input for the visual pass)

1. Skeleton sizes are estimates: a 150×210 grid tile, a 64×86 list row, a 224 left column on the detail page; the row and column counts are fixed.
2. State panel styling: the failure card is Surface with radius 10 and a 15px title; the empty title is 20px and its detail 12px.
3. The caption's 38 DIP band and 12 DIP text are chosen so 100%, 125% and 150% land on whole points; the prototype's design decides the real values.
4. The main button has no foreground colour in the light theme and shows the default text on a dark fill; to be corrected.
5. The page palettes (reader, player) are copies of the Go palette, held together by a test; a colour change touches both.

## Remaining TODO(mygo 1.0)

- 243 remain (one of them in the verification window, outside this port), all written by main's 0.11→1.0 migration, each attributed to the screen that owns it in the evidence directory's list.
- Attribution: the search results and detail page carry the most, then C4's settings page and C4/C6's sources window; C8's reader, novel and adaptation screens hold 57 together.
- The rule: every one ends either with the screen it belongs to being rewritten or with a written reason why it does not apply; no one-off refactor is allowed to clear them.
