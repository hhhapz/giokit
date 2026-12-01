# Getting Started

## Setup

Add `giokit` to a Go module:

```sh
go get github.com/hhhapz/giokit@latest
```

Always import Gio packages from `github.com/hhhapz/giokit/gio/...` (for example `github.com/hhhapz/giokit/gio/layout` and `github.com/hhhapz/giokit/gio/widget`), never `gioui.org/...`.

- macOS, Windows, and WebAssembly require no extra system libraries.
- Linux requires standard Gio windowing packages (Wayland or X11, XKB, EGL) plus `vulkan-headers` (or pass `-tags novulkan` for OpenGL-only builds).

## Opening a Window

Create a `*kit.App` with `kit.NewApp`, run `app.Run` on a goroutine, and call `kit.Main()` at the end of `main`:

```go
func main() {
	th := kit.Dark()
	v := &view{th: th}
	app := kit.NewApp("com.example.notes", "Notes", 800, 560)
	app.Background = th.Bg
	go func() {
		if err := app.Run(v.Frame); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	kit.Main()
}
```

- `app.ID` (`"com.example.notes"`) identifies the app to the OS (bundle ID on macOS/iOS, package ID on Android, Wayland `app_id` / X11 class on Linux).
- `app.Background` fills the window before each frame, including safe-area strips under mobile status and navigation bars.
- `app.Run` returns when the window closes; put any shutdown cleanup right before `os.Exit(0)` because `kit.Main()` may never return on platforms where the OS owns the main thread.

## Structuring `Frame`: Handle Input, Then Draw

`giokit` calls your `Frame(gtx layout.Context)` function whenever input arrives, an animation ticks, or background work completes. Nothing in the widget tree is retained; you rebuild the layout from your struct fields on each frame.

Split every frame into two methods or blocks in strict order:

1. **Handle input:** Check `Clicked(gtx)` and `Update(gtx)` on your state fields and mutate your model.
2. **Lay out from state:** Construct component props from your updated model and lay them out.

```go
type view struct {
	app       *kit.App
	th        *kit.Theme
	lang      string
	langState ui.SelectState
	save      kit.Clickable
	saved     bool
}

func (v *view) Frame(gtx layout.Context) {
	v.handle(gtx)
	v.layout(gtx)
}

func (v *view) handle(gtx layout.Context) {
	if id, ok := v.langState.Update(gtx); ok {
		v.lang = id
		v.saved = false
	}
	if v.save.Clicked(gtx) {
		v.saved = true
	}
}

func (v *view) layout(gtx layout.Context) {
	th := v.th
	langs := []ui.Choice{
		{ID: "en", Label: "English"},
		{ID: "fr", Label: "Français"},
	}
	kit.Fill(gtx, th.Bg, func(gtx layout.Context) layout.Dimensions {
		return kit.Flex{Axis: layout.Vertical, Gap: kit.Space3, Pad: kit.Space6}.Layout(gtx, th,
			kit.Rigid(kit.Fixed(220, func(gtx layout.Context) layout.Dimensions {
				return ui.Select{ID: "lang", Options: langs, Selected: v.lang}.Layout(gtx, th, &v.langState)
			})),
			kit.Rigid(func(gtx layout.Context) layout.Dimensions {
				return ui.Button{ID: "save", Text: "Save", Style: ui.Solid}.Layout(gtx, th, &v.save)
			}),
		)
	})
}
```

Never check `Clicked` or `Update` after laying out that widget: `Layout` discards unread clicks from the previous frame, and widgets already drawn earlier in the frame would display stale data.

## Managing State for Dynamic Lists (`kit.Pool`)

Static controls keep their state as fields on your struct (`v.save`, `v.langState`). When you render a slice of records where each row has its own button, checkbox, or menu, keep per-row widget state in a `kit.Pool[T]` keyed by a stable record ID (never by slice index):

```go
type todoView struct {
	items   []Todo
	doneBtn kit.Pool[kit.Clickable]
}

func (v *todoView) handle(gtx layout.Context) {
	for i := range v.items {
		id := v.items[i].ID
		if v.doneBtn.Get(id).Clicked(gtx) {
			v.items[i].Done = !v.items[i].Done
		}
	}
	v.doneBtn.Sweep() // Drops entries unseen for 64 frames when items are deleted.
}
```

When a component is shown conditionally (`if v.editing { ... }`), still call its `Update(gtx)` unconditionally in `handle` so its state stays synchronized on the frame it appears.

## Running Background Work (`kit.Spawn` and `app.Post`)

All view structs and themes belong exclusively to the UI goroutine. Never run network calls, disk I/O, or slow queries directly inside `Frame`, and do not guard view fields with mutexes.

Use `kit.Spawn` to run work on a background goroutine and deliver the result back on the UI goroutine before the next frame:

```go
func (v *searchView) startSearch(query string) {
	v.task.Cancel() // Cancels any superseded search and suppresses its callback.
	v.loading = true
	v.task = kit.Spawn(v.app,
		func(ctx context.Context) ([]Hit, error) {
			return fetchHits(ctx, query)
		},
		func(hits []Hit, err error) {
			v.loading = false
			v.hits = hits
			v.err = err
		},
	)
}
```

For long-lived event streams (websockets, file watchers, timers), call `app.Post(func() { ... })` from any goroutine to mutate view state on the UI goroutine and trigger a redraw.

## Writing Your First Test

`kittest` runs your `Frame` function against a real offscreen GPU and Gio's input router without opening a window:

```go
func TestViewSavesLanguage(t *testing.T) {
	v := &view{th: kit.Dark(), lang: "en"}
	h := kittest.NewT(t, 640, 420, v.Frame)
	h.Theme = v.th

	h.ClickID("lang/field")
	h.ClickID("lang/fr")
	h.ClickRole(kit.RoleButton, "Save")

	h.ExpectClean()        // Audits labels, hit target sizes, contrast, and stale frames.
	h.ExpectTabReachable() // Verifies every enabled control is reachable via Tab.
}
```

Where to go next:
- [Layout and Theming](layout-and-theming.md) for multi-pane layouts, responsive breakpoints, scrolling, themes, and fonts.
- [Components](components.md) for forms, tables, menus, dialogs, and building custom controls.
- [Input, Persistence, and Platforms](input-and-platform.md) for shortcuts, gamepads, `kit/store`, native file choosers, and mobile/web builds.
