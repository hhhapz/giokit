# Input, Persistence, and Platforms

## Commands, Keymaps, and Shortcut Help

`kit.Actions` registers named application commands with stable IDs, `kit.Keymap` binds them to keyboard chords (with optional user JSON overrides), and `ui.CommandPalette` + `ui.ShortcutList` expose them in the UI.

### Wiring Actions, User Overrides, and the Command Palette

```go
// 1. Register commands once at startup:
v.actions.MustRegister(kit.Action{
	ID:       "file.save",
	Title:    "Save Document",
	Category: "File",
	Run:      v.save,
	Enabled:  func() bool { return v.dirty },
})
v.actions.MustRegister(kit.Action{
	ID:    "palette.open",
	Title: "Open Command Palette",
	Run:   v.palette.Open,
})

// 2. Bind default chords merged with optional user overrides JSON
// (e.g. `{"file.save": "Shortcut+Shift+S", "unused.cmd": ""}` where "" unbinds):
defaults := map[string]string{
	"file.save":    "Shortcut+S",
	"palette.open": "Shortcut+K",
}
_ = v.keys.BindActions(&v.actions, defaults, userOverridesJSON)

// 3. Attach the keymap in Frame and wrap the root in ui.CommandPalette:
func (v *view) Frame(gtx layout.Context) {
	v.keys.Attach(gtx)
	v.handle(gtx)
	ui.CommandPalette{
		ID:      "palette",
		Actions: &v.actions,
		Page:    v.layoutPage,
	}.Layout(gtx, v.th, &v.palette)
}
```

- **Platform modifiers:** `"Shortcut"` resolves to `Cmd` on macOS and `Ctrl` on Windows, Linux, and WebAssembly. Use `v.keys.HintFor("file.save")` to display the formatted shortcut on a `ui.MenuItem` or `ui.Kbd`.
- **Scoped shortcuts:** Calling `paneKeys.Attach(gtx)` inside a `kit.KeyContext(gtx, "editor", ...)` gives that focused pane priority over window-wide bindings on the same chord.
- **Shortcut help dialog (`ui.ShortcutList`):** Extract active bindings with `ui.ShortcutsFrom(&v.keys)` and pass grouped entries to `ui.ShortcutList{Groups: ...}.Layout(gtx, th)` inside a modal dialog.

### Physical Key Codes and Custom Text Editors

- **Positional keybindings (`key.Code`):** For games or spatial tools (such as WASD camera controls or numpad bindings that must sit in the same physical spot on AZERTY, QWERTZ, and Dvorak keyboards), bind W3C physical key names such as `"KeyW"`, `"KeyA"`, `"KeyS"`, `"KeyD"`, or `"Numpad0"`..`"Numpad9"`. Call `code.Name()` to show the label printed on the user's active layout, and inspect `key.Event.Time` when you need sub-frame press durations.
- **Custom-drawn text inputs (`kit.TextInput`):** Standard `ui.TextField` and `th.EditorField` automatically suppress single-key shortcuts while typing. If you draw a custom canvas backed by a hidden `widget.Editor` (which also opens mobile on-screen keyboards on tap), call `kit.TextInput(gtx, &v.editor)` beside `v.editor.Layout` so typing letters does not fire letter shortcuts.

## Game Controllers (`kit/pad`)

`kit/pad` reads controllers across Linux (`evdev` with hot-plug), Windows (`XInput`), macOS (`GameController` framework), and WebAssembly (`Gamepad API`), presenting Xbox, PlayStation, Nintendo, and Steam controllers in one positional layout (`South`, `East`, `West`, `North`, shoulders, triggers, sticks, d-pad, `Back`, `Start`, `Guide`).

```go
// At startup:
v.pads = pad.New(app) // Wakes the window automatically when controller state changes
v.padMenu.Bind(pad.Start, "Pause", v.toggleMenu)
v.padGame.Bind(pad.South, "Jump", v.jump)
v.padGame.BindRepeat(pad.LeftShoulder, "Prev Tab", v.prevTab)

// At the top of handle(gtx):
v.pads.Frame(gtx)
v.padMenu.Run(gtx, v.pads) // Most specific Map runs first and consumes handled presses
if v.menuOpen {
	pad.Nav(gtx, v.pads, func() { v.menuOpen = false }) // D-pad/stick moves focus, South clicks, East closes
} else {
	v.padGame.Run(gtx, v.pads)
}
```

- **Button prompts:** Call `v.pads.Label(pad.South)` (or `pad.Label(family, btn)`) to display `"A"` on Xbox, `"✕"` on PlayStation, or `"B"` on Nintendo. Set `v.pads.NintendoConfirm = true` if you want `South` mapped to Nintendo's `A` button so the confirm button matches platform conventions.
- **Diagnostics:** Run `go run ./examples/padtest` to inspect connected controllers, family detection, axes, and button events in a terminal.

## Saving App Data (`kit/store`)

Avoid calling `os.UserConfigDir` or browser `localStorage` directly (neither exists on Android). `kit/store` provides an atomic key-value blob store across desktop OS data directories, Android's app files directory, and browser `localStorage`:

```go
st, err := store.Open("com.example.notes")
if err != nil {
	log.Printf("persistence unavailable: %v", err)
	st = store.Memory()
}

raw, err := st.Load("prefs.json")
if err != nil && !store.IsNotExist(err) {
	log.Printf("load prefs: %v", err)
}

// Writes to a temp file, fsyncs, and renames atomically:
_ = st.Save("prefs.json", encodedPrefs)
```

`Store` implementations are safe to call from any goroutine (including inside `kit.Spawn`). In tests, pass `store.Dir(t.TempDir())` or `store.Memory()`.

## Native File Dialogs, Links, and File Drops

### File Choosers and URLs (`desktop`)

`desktop.System()` implements `desktop.Platform` using XDG Desktop Portals on Linux (with `zenity`/`kdialog` fallback), COM `IFileOpenDialog`/`IFileSaveDialog` on Windows (no cgo needed), and `NSOpenPanel`/`NSSavePanel` on macOS.

Because native dialogs block waiting for the user (and on macOS dispatch onto the main thread), **always call `OpenFile`, `SaveFile`, and `OpenURL` inside `kit.Spawn`**, never directly inside `Frame`:

```go
func (v *view) promptOpenCSV() {
	v.openTask.Cancel()
	v.openTask = kit.Spawn(v.app,
		func(ctx context.Context) ([]string, error) {
			return v.platform.OpenFile(ctx, desktop.FileOptions{
				Title: "Import CSV",
				Filters: []desktop.Filter{
					{Name: "CSV Files", Patterns: []string{"*.csv"}},
				},
			})
		},
		func(paths []string, err error) {
			if errors.Is(err, desktop.ErrCancelled) || err != nil || len(paths) == 0 {
				return
			}
			v.importFile(paths[0])
		},
	)
}
```

Store `platform desktop.Platform` (`desktop.System()` in `main`, `*desktop.Fake` in tests) on your view struct so file workflows are testable headlessly.

### Receiving Dragged Files (`input.DropEvent`)

Windows, macOS, and Wayland deliver files dropped from an external file manager as `input.DropEvent` (`Type: "text/uri-list"`, newline-separated `file://` URIs) to the pointer target under the cursor. Poll `gtx.Event` with a `transfer.TargetFilter{Target: tag, Type: "text/uri-list"}` (or pointer target) in your handle pass and read `ev.Open()` off-thread if parsing large files.

## Building for WebAssembly and Mobile

### Browser Builds (`js/wasm`)

Compile your package with `GOOS=js GOARCH=wasm` and serve it alongside Go's `wasm_exec.js` and a minimal `index.html` (see `examples/gallery/web/build.sh` for a complete static-site script):

```sh
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o app.wasm ./cmd/app
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" .
```

### Android and iOS Packaging (`gogio`)

Use the `gogio` tool from `giokit`'s Gio fork (`gio/cmd/gogio`), never upstream `gioui.org/cmd/gogio`:

```sh
go get -tool github.com/hhhapz/giokit/gio/cmd/gogio
go tool gogio -target android -appid com.example.notes -icon icon.png -o notes.apk ./cmd/notes
```

- Android builds require `ANDROID_HOME` and `ANDROID_NDK_ROOT`. Keep `~/.android/debug.keystore` (password `android`) so repeated debug builds share the same signing key for `adb install -r`.
- **Safe areas and fullscreen:** On phones, `kit.App` automatically insets `Frame` inside status/navigation bars and display cutouts. Set `app.Background = th.Bg` so the outer inset strips (and Android's opaque system bars) match your theme instead of showing white, or set `app.Fullscreen = true` to hide system bars.
- **Android Back button:** Android's Back gesture arrives as key `"Back"`. Bind `"Back"` in an attached `kit.Keymap` only while a modal, drawer, or detail screen is open to dismiss; leave it unbound on the root screen so Android can exit the app normally.
