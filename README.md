# giokit

> [!WARNING]
> `giokit` is under active development and pre-1.0.

`giokit` is a cross-platform UI toolkit for Go (desktop, mobile, and WebAssembly) built on [Gio](https://gioui.org) and modeled after [GPUI](https://www.gpui.rs/).

State lives in plain Go structs owned by the UI goroutine. Each frame handles pending input first and then lays out the window from that state. Components are plain structs paired with explicit state values, styled from theme tokens, and tested headlessly.

![The giokit gallery](docs/img/gallery.png)

## Example

```go
package main

import (
	"fmt"
	"log"
	"os"

	"github.com/hhhapz/giokit/gio/layout"
	"github.com/hhhapz/giokit/gio/widget"
	"github.com/hhhapz/giokit/kit"
	"github.com/hhhapz/giokit/kit/ui"
)

type view struct {
	th         *kit.Theme
	count      int
	inc, greet kit.Clickable
	name       widget.Editor
	toasts     ui.Toasts
}

func (v *view) Frame(gtx layout.Context) {
	// 1. Handle input.
	if v.inc.Clicked(gtx) {
		v.count++
	}
	if v.greet.Clicked(gtx) {
		v.toasts.Push(kit.StatusGood, "Hello, "+v.name.Text(), "")
	}

	// 2. Draw from state.
	th := v.th
	kit.Fill(gtx, th.Bg, func(gtx layout.Context) layout.Dimensions {
		return ui.ToastHost{Page: func(gtx layout.Context) layout.Dimensions {
			return kit.Flex{Axis: layout.Vertical, Gap: kit.Space3, Pad: kit.Space6}.Layout(gtx, th,
				kit.Rigid(func(gtx layout.Context) layout.Dimensions {
					return th.Heading(gtx, fmt.Sprintf("Clicked %d times", v.count))
				}),
				kit.Rigid(func(gtx layout.Context) layout.Dimensions {
					return ui.Button{ID: "inc", Text: "Click me", Style: ui.Solid}.Layout(gtx, th, &v.inc)
				}),
				kit.Rigid(kit.Fixed(240, func(gtx layout.Context) layout.Dimensions {
					return ui.TextField{ID: "name", Placeholder: "Your name"}.Layout(gtx, th, &v.name)
				})),
				kit.Rigid(func(gtx layout.Context) layout.Dimensions {
					return ui.Button{ID: "greet", Text: "Greet"}.Layout(gtx, th, &v.greet)
				}),
			)
		}}.Layout(gtx, th, &v.toasts)
	})
}

func main() {
	v := &view{th: kit.Dark()}
	a := kit.NewApp("hello", "Hello", 480, 320)
	go func() {
		if err := a.Run(v.Frame); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	kit.Main()
}
```

Testing it headlessly with `kittest` (`examples/hello/main_test.go`):

```go
func TestHello(t *testing.T) {
	v := &view{th: kit.Dark()}
	h := kittest.NewT(t, 480, 320, v.Frame)
	h.Theme = v.th

	h.ClickID("inc")
	h.ClickID("inc")
	h.ExpectText("Clicked 2 times")

	h.ClickID("name")
	h.Type("Ada")
	h.ClickID("greet")
	h.ExpectText("Hello, Ada")

	h.ExpectClean()
	h.ExpectTabReachable()
}
```

## Running Examples and Tests

```sh
go run ./examples/hello
go run ./examples/gallery
go run ./examples/music
go run ./examples/padtest
go test ./...
```

## Installation

```sh
go get github.com/hhhapz/giokit@latest
```

`giokit` ships an in-tree, synced fork of Gio in `gio/` (`github.com/hhhapz/giokit/gio/...`) so `go get` works without `replace` directives while providing streaming video textures, custom fragment shaders and paint layers, physical key codes, WAI-ARIA semantics, and platform fixes. Import Gio packages from `github.com/hhhapz/giokit/gio/...` rather than `gioui.org/...` (see [Relationship to Upstream Gio and the `gio/` Fork](docs/gio-patches.md) for design differences and trade-offs).

## Documentation

Guides:
- [Getting Started](docs/getting-started.md): Setting up a window, structuring `Frame`, managing state, and running background tasks.
- [Layout and Theming](docs/layout-and-theming.md): Flex layout, responsive screens, scrolling, OKLCH themes, design tokens, and fonts.
- [Components](docs/components.md): Using `kit/ui` and `kit/x` widgets and writing custom controls.
- [Input, Persistence, and Platforms](docs/input-and-platform.md): Keyboard shortcuts, gamepads, saving data, native dialogs, WebAssembly, and mobile builds.
- [Graphics, Shaders, and Media](docs/graphics-and-media.md): `DrawCache`, fragment shaders, paint layers, video decoding, and audio output.
- [Testing](docs/testing.md): Headless UI testing with `kittest`, conformance checks, and frame profiling.

Internals:
- [Architecture](docs/architecture.md): Frame lifecycle, focus and key dispatch, semantic model, and cost model.
- [Relationship to Upstream Gio (`gio/`)](docs/gio-patches.md): Why `giokit` forks Gio, how their philosophies differ, trade-offs, and patch summary.
- [Pitfalls](docs/pitfalls.md): Common Gio and immediate-mode bugs and how to avoid them.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

MIT, see [LICENSE](LICENSE). The Gio fork in `gio/` keeps its upstream license (Unlicense OR MIT).
