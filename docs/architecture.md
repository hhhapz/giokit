# Architecture

`giokit` combines Gio's immediate-mode rendering with [GPUI](https://www.gpui.rs/)'s approach to state ownership, scoped identity, keyboard dispatch, and headless verification.

GPUI keeps retained entities and observers on the main thread and rebuilds lightweight elements from them each frame. `giokit` uses only the per-frame half: state lives in plain Go structs owned by the UI goroutine, and the window is laid out directly from that state on every frame.

| GPUI | giokit |
|---|---|
| Main thread owns entities; views render from state each frame | UI goroutine owns plain structs; `Frame` handles input first, then lays out the window |
| `cx.notify()` | `kit.Notify(gtx)` (called by `kit.Clickable` and component state transitions) |
| `cx.spawn` / background executor | `kit.Spawn(app, work, done)` returning a cancellable `*kit.Task`, plus `app.Post` |
| Fluent element builder (`div().flex().gap_2().p_4()`) | Plain Go structs (`kit.Flex{Axis, Gap, Pad, Bg, Border, Radius}`, `ui.Button{...}`) |
| Actions, keymaps, and focus handles | `kit.Actions` registry, `kit.Keymap` with JSON overrides, `kit.KeyContext`, `kit.OnAction`, `kit.Focus`, `kit.FocusGroup` |
| Theme as data | `Palette`, `TypeScale`, `Metrics`, `Strings`, OKLCH `Generate` with WCAG contrast fitting, DTCG JSON import/export |
| `TestAppContext` / `VisualTestContext` | `kittest` and `kittest/conform`: real `input.Router`, headless GPU rendering, semantic and role queries, strict stale-frame check, and audits |
| Font system | Bundled SIL OFL font pairs (`kit/fonts`) with system fallback off by default (`SystemFallback` / `SystemCJK` opt-in) |

## Package Boundaries

- `kit`: Core primitives only (theme tokens, OKLCH color math, layout, drawing, `DrawCache`, interaction state, scoped IDs and roles, focus and key dispatch, scrolling, overlays, `App` runner).
- `kit/ui`: Standard UI components, built exclusively from `kit`'s exported API with zero privileged access to `kit` internals.
- `kit/pad`, `kit/store`, `desktop`: Cross-platform controllers, atomic app-data persistence, and native OS file dialogs/URLs, each paired with an in-memory fake for headless tests.
- `kit/x`, `kit/x/video`, `media`, `media/audio`: Domain widgets (`LogView`, `Lyrics`, `video.Video`) and the standalone `media` module (FFmpeg video decoding + `miniaudio` PCM output).
- `gio`: In-tree Gio fork (`github.com/hhhapz/giokit/gio/...`), including `shader`, `styledtext`, and `cmd/gogio` ([gio-patches.md](gio-patches.md)).
- `kittest`, `kittest/conform`: Headless GPU test harness and component conformance suite.

## Frame Lifecycle (`kit.Window`)

Both `kit.App.Run` and `kittest.Harness` execute every frame inside a `kit.Window`:

```go
app.Drain()          // 1. Run callbacks posted via app.Post and kit.Spawn
gtx = win.Begin(gtx) // 2. Install per-frame dispatch and scope state in gtx.Values
frame(gtx)           // 3. Application Frame: handle input first, then lay out
win.End(gtx)         // 4. Resolve unclaimed keyboard events from focus outward
```

On mobile platforms, `kit.App` insets `frame`'s `gtx` to the safe area inside status/navigation bars and display cutouts while filling the outer window with `App.Background`.

During layout, `kit.Scope`, `kit.Tag`, `role.Add(gtx.Ops)`, and `kit.FocusID` record each control's scoped path, WAI-ARIA role, and focus tag, while `kit.KeyContext`, `kit.OnAction`, and `Keymap.Attach` build a tree of keyboard scopes mirroring the layout call tree.

After `frame(gtx)` finishes, `Window.End(gtx)` dispatches any key events not already consumed during layout by focused leaf widgets (such as `widget.Editor` or `ui.Slider`): it locates the `KeyContext` node containing the currently focused tag (`gtx.Focused(tag)`), walks outward to the root, runs the innermost matching `Keymap` binding or `OnAction` handler, and calls `kit.Notify(gtx)` so the updated state renders on an immediate follow-up frame.

## Value and Event Ownership

By default, component values are **controlled**: the caller passes `Selected`, `Checked`, `On`, `Value`, or `Open` in the props struct every frame and updates its model when `state.Update(gtx)` or `Clickable.Clicked(gtx)` reports an event in the handle pass.

Six values are intentionally retained in state structs instead because they represent continuous or local view state:
- `ui.SplitState.Ratio` (updated continuously while dragging)
- `ui.NumberFieldState` text and float value (preserves partial typing such as `"3."` or `"-0"`)
- `ui.TreeState` expanded node set (`SetExpanded`)
- `ui.DataTableState` sort column and direction
- `widget.Editor` text buffer, caret, and selection (`TextField`, `TextArea`, `Combobox`)
- `x.LogViewState` filter text and minimum log level

Pick components (`Menu`, `Select`, `Tabs`, `Toolbar`, `Breadcrumbs`, `Accordion`) return one event per `Update(gtx)` call; value components (`Slider`, `NumberField`) apply all inputs in the frame and report the final value once. Keys handled post-layout by `Window.End` queue their pick on the state struct and call `kit.Notify(gtx)` so the next frame's `Update(gtx)` delivers it. Self-contained components (`Combobox`, `CommandPalette`, `Tooltip`, `ToastHost`, `Split`) handle their internal input during `Layout`.

## Identity, Focus Groups, and Overlays

- **Three separate identifiers:** Scoped semantic paths (`kit.Scope` + `kit.Part` + `kit.Tag`, e.g. `"invoice:42/pay"`) address widgets in tests and automation; `kit.Pool[T]` keys widget state by domain ID so moving a widget across scopes never loses state; `semantic.LabelOp` (`Label` / `Text`) provides the spoken name for screen readers alongside WAI-ARIA `kit.Role` classes (`gio/io/semantic`).
- **Active-descendant focus groups (`kit.FocusGroup`):** Virtualized collections cannot put Gio focus on individual rows because scrolling a focused row offscreen drops focus. Instead, `FocusGroup` keeps a single `kit.Focus` handle on the collection container, suppresses individual row `Tab` stops via `Join`, moves the active item ID on arrow/type-ahead actions, and tracks `:focus-visible` ring visibility (`kit.FocusVisible`).
- **Overlays (`Layer`, `Popover`, `Modal`):** `kit.Layer` defers drawing while keeping the overlay's `KeyContext` parented under the opener node, so `Escape` (`ActCancel`) always closes the innermost open menu or popover before reaching outer dialogs. `th.Popover` positions anchored panels inside window edges using last-frame bounds (`input.Source.Bounds`), and `th.Modal` disables and dims the background page so focus stays trapped inside the dialog.

## Performance and Scaling Model

`giokit` draws only when invalidated by input, animation (`kit.Tween` or `kit.Loop`), `kit.Notify`, or `app.Post`; idle windows use zero CPU. `app.LastFrame()` exposes `kit.FrameStats` (`Build`, `Submit`, `Render`, `PathBuilds`, `Layer*`, `Animating`).

Typical gallery pages (`1100×720` dp) lay out in 0.12 to 0.45 ms and render a headless GPU frame in 0.65 to 1.60 ms against a 16.7 ms 60 Hz budget:
- `th.List` and all collection widgets lay out only visible rows. `DataTable` sorts in-memory rows per frame when sorted (~6 ms at 10,000 rows; pre-sort larger datasets in your model), while `x.LogView` filters incrementally over newly appended lines.
- `text.Shaper` caches shaped glyph runs across frames, and `Keymap` boxes key filters once at bind time.
- Custom vector shapes use `kit.DrawCache` to reuse GPU vertex buffers across frames, borders and icons use filled contours rather than CPU-tessellated `clip.Stroke`, and changing images use persistent `paint.Stream` textures (or zero-copy Linux `DMA-BUF` imports).
