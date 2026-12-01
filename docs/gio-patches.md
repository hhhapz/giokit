# Relationship to Upstream Gio and the `gio/` Fork

`giokit` carries an in-tree fork of [Gio](https://gioui.org) in `gio/`, imported as `github.com/hhhapz/giokit/gio/...`. Installing `giokit` with `go get github.com/hhhapz/giokit` brings it along automatically without a `replace` directive.

Calling it a "hard fork" is accurate at the Go module boundary (its import path is rewritten, so its types are distinct from `gioui.org/...`), but misleading if taken to mean a permanent split into an unrelated engine. In practice, `gio/` is a **continuously synced downstream fork**: it pulls upstream Gio commits regularly via `scripts/gio-sync.sh`, isolates additions into standalone `giokit_*.go` files, and formats general bugfixes back into patches for upstream (`~eliasnaur/gio-patches@lists.sr.ht`).

## What `giokit` Shares With Upstream Gio

`giokit` does not hide or replace Gio's core architecture; `layout.Context`, `layout.Dimensions`, `op.Ops`, and `widget.Editor` remain directly in `giokit`'s public signatures. The two projects agree on the fundamentals:

- **Immediate-mode operations (`op.Ops`) instead of a retained widget tree:** Every frame emits drawing, clipping, and input operations from plain Go structs, avoiding observer lifecycles and tree-synchronization bugs.
- **Single-pass constraint layout:** Parent widgets pass `layout.Constraints` down and children return `layout.Dimensions` up, without a multi-pass CSS solver.
- **State decoupled from presentation:** Gio's split between stateful interaction (`widget.Clickable`) and stateless rendering functions is the direct basis for `giokit`'s props-struct + state-pointer contract (`ui.Button{...}.Layout(gtx, th, &clickable)`).
- **Native Go cross-platform reach:** Gio provides windowing, HarfBuzz text shaping (`go-text/typesetting`), and hardware-accelerated rendering across macOS, Windows, Linux, BSD, Android, iOS, and WebAssembly without bundling a browser engine or C++ GUI toolkit.

## Where Design Philosophy and Scope Diverge

Upstream Gio (`gioui.org`) is intentionally a **minimalist, low-level UI engine**. Its core packages provide window events, an operation buffer, a text shaper, and a GPU vector/path renderer; its only built-in widget set (`gioui.org/widget/material`) is documented as a small Material Design reference skin rather than an exhaustive desktop component library.

`giokit` targets complete, keyboard-heavy desktop, mobile, and game/media applications modeled on [GPUI](https://www.gpui.rs/), which leads to different design choices:

| Area | Upstream Gio (`gioui.org`) | `giokit` |
|---|---|---|
| **Target scope** | Low-level immediate-mode engine + minimal Material reference widgets (`widget/material`). | 40+ desktop/mobile UI components (`kit/ui`), gamepads (`kit/pad`), OS dialogs (`desktop`), persistence (`kit/store`), and media (`media`). |
| **Keyboard & focus** | Flat `Tab` order where every `widget.Clickable` is its own `Tab` stop; raw per-widget `gtx.Event` loops. | Single-`Tab`-stop active-descendant `FocusGroup`s (lists, trees, tables, tabs, menus), `:focus-visible` rings, `KeyContext` action bubbling, and `Keymap` + `CommandPalette`. |
| **Overlays** | Raw `op.Defer` (draws last, with no positioning, backdrop, or focus management). | Window-edge-aware `Popover`s (`Source.Bounds`), `Modal` focus traps, and `KeyContext` parenting so `Escape` closes the innermost layer first. |
| **Accessibility & IDs** | Optional semantic ops with 5 classes (`Button`, `CheckBox`, `Switch`, `Editor`, `List`). | Mandatory scoped IDs, separate human labels, and 20+ WAI-ARIA `semantic.ClassOp` roles audited automatically in tests. |
| **Rendering defaults** | Permissive: `clip.Stroke` anywhere, automatic OS system font fallback, no frame-order enforcement. | Opinionated for determinism and speed: bundled fonts by default, `clip.Stroke` forbidden by lint, `DrawCache` for custom paths, and strict handle-before-draw enforcement. |
| **Testing** | Unit tests inside `gio/` plus raw `gpu/headless` buffers. | `kittest` + `kittest/conform`: semantic/role input driving, virtual clock settling, automatic stale-frame detection, WCAG pixel contrast audits, and GPU path/shader counters. |

## Why Fork Gio Instead of Building Purely on `gioui.org`?

Earlier versions of `giokit` tried both alternatives before moving Gio into `gio/`:

1. **Go module `replace` directives do not distribute.**
   When `giokit` kept a patched Gio in `third_party/gioui.org` with a `replace` directive, `go get github.com/hhhapz/giokit` broke for every downstream user because Go ignores `replace` directives in dependencies. Every user had to maintain manual `replace` lines in their own `go.mod`.
2. **Staying compatible with stock `gioui.org` forced fragile workarounds and blocked GPU/input features.**
   For a period, `kit` and `kit/ui` were kept compiling on unmodified `gioui.org` while fork features were isolated to optional packages. In practice:
   - Without `input.Source.Bounds` (a 40-line addition to Gio's input router), `kit.Window` had to push a full-window pointer listener on every frame to guess where popup anchors sat, and still could not flip a keyboard-opened menu if the mouse had never moved over it.
   - Without preserving semantics on zero-gesture pointer areas, every hover row, focus group, and disabled control required extra nested clip areas just to stay visible to tests and screen readers.
   - Without `widget.Label` clipping its semantic bounds to its text, `th.Text` had to shape and measure every label twice per frame.
   - Major features could not be built outside `gio/` at all: persistent streaming video textures (`paint.Stream`) and zero-copy Linux `DMA-BUF` imports, custom fragment shaders (`paint.ShaderOp`) and sampleable render layers (`PushShaderLayer` / `LayerOp`), physical key codes (`key.Code` including numpad digits) and hardware key timestamps (`key.Event.Time`), directional gamepad focus commands (`key.MoveFocusCmd`), and GPU path/shader telemetry (`gpu.ReadStats`).
3. **Different pace and risk appetite.**
   Upstream Gio serves embedded, mobile, and custom-engine users with a deliberately small surface area and conservative mailing-list review. Carrying `gio/` in-tree lets `giokit` ship and iterate on renderer, shader, Wayland, Web, and Android fixes immediately while keeping upstream merges clean.

## Honest Trade-Offs and Costs

Using an import-rewritten fork comes with real downsides you should weigh before adopting `giokit`:

- **No drop-in compatibility with external `gioui.org/*` libraries:** Because Go treats `gioui.org/layout.Context` and `github.com/hhhapz/giokit/gio/layout.Context` as distinct types, and linking both into one binary causes duplicate cgo symbol collisions (`gio_main`, JNI exports, Objective-C classes), an application cannot mix `giokit` with third-party community libraries that import `gioui.org/...` unless those packages have their imports rewritten (or are synced into `gio/` via `scripts/gio-sync.sh`).
- **Fork-specific CLI tools:** Upstream `gioui.org/cmd/gogio` hard-codes `"gioui.org/app"` when locating Android Java and iOS Objective-C glue, so mobile builds must use `github.com/hhhapz/giokit/gio/cmd/gogio` instead.
- **Maintenance surface:** Extending `gio/gpu` (custom shaders, render layers, DMA-BUF imports) across Vulkan, OpenGL ES, WebGL, Metal, and Direct3D 11 means `giokit` takes on GPU backend maintenance and merge resolution whenever upstream refactors internal packages.

If you want a minimal, unopinionated immediate-mode canvas or rely heavily on existing `gioui.org/x` and third-party Gio packages, upstream `gioui.org` is the better choice. If you want a batteries-included, keyboard-first component set, custom shaders/video, gamepads, and automated headless UI verification with a single `go get`, `giokit`'s trade-off pays for itself.

## Summary of Changes in `gio/`

Changes relative to the upstream versions recorded in `gio/UPSTREAM` (Gio's Unlicense OR MIT license stays in `gio/LICENSE`):

| Area | Change |
|---|---|
| Vulkan & backend selection | Requests Vulkan 1.1 where supported; adds `GIOKIT_GPU` (`vulkan`, `opengl`, `warp`) backend selection for windows and headless tests. |
| Wayland | Tries Vulkan before EGL on Wayland (~30 MB lower RSS on Mesa RADV); reloads cursor themes on output scale changes; scales high-resolution scroll wheels evenly; implements Wayland file drops (`input.DropEvent`); draws when a startup `wl_surface.frame` callback goes unanswered; adds `app.GiokitTrace` hooks. |
| Labels & semantics | Clips `widget.Label` semantic bounds to laid-out text size; preserves semantics on clip areas whose pointer handler requests zero gestures; adds `semantic.Image` and WAI-ARIA role classes (`Link`, `Slider`, `Tab`, `MenuItem`, etc.) to `semantic.ClassOp`. |
| Input & focus | Adds `Source.Bounds` and `Source.FocusedTag` on `input.Source`; adds `key.MoveFocusCmd` so non-keyboard devices (gamepads) can move focus directionally. |
| Keys & timestamps | Adds physical key codes (`key.Code`, including `Numpad0`..`Numpad9`) on `key.Event` and `key.Filter` across Web, X11, Wayland, Windows, and macOS, plus `Code.Name` layout mapping; populates `key.Event.Time` from platform event timestamps. |
| Editor keys | Adds `Ctrl+Backspace`/`Delete` word deletion on Windows and Linux, selection collapse on `Left`/`Right`, and single-line `Up`/`Down` caret movement. |
| Streaming textures | Adds cross-platform `paint.Stream` (Metal, Direct3D 11, OpenGL ES, Vulkan, WebGL) plus zero-copy Linux DMA-BUF texture import on both OpenGL ES and Vulkan. |
| Custom shaders & layers | Adds `paint.ShaderOp` ([graphics-and-media.md](graphics-and-media.md)), `driver.TextureFormatRGBA32F`, `paint.PushTransformLayer`, `paint.PushShaderLayer`, `paint.LayerOp`, and `paint.Snapshot`. |
| GPU stats & fast paths | Adds `gpu.ReadStats` and `headless.Window.Stats` (path builds, shader pipelines/fallbacks, layer counters); skips clip-path generation for axis-aligned scaled images; caches Vulkan descriptor sets and allocates descriptor writes/barriers on the C stack; copies Unix GL shader sources into C memory safely; adds Direct3D 11 WARP headless fallback on Windows. |
| Web & Android | Listens for key events on the browser `window` when no text input is focused; on Android, opens an IME connection only while a text editor has focus, claims `Escape` so it does not trigger Back, and drops stable-layout bar insets when fullscreen. |

## Mobile Packaging and Linker Flags

Linker flags target the fork's import path:

```sh
go build -ldflags="-X 'github.com/hhhapz/giokit/gio/app.ID=com.example.App'" ./cmd/app
```

Package Android and iOS apps with `gio/cmd/gogio`:

```sh
go get -tool github.com/hhhapz/giokit/gio/cmd/gogio
go tool gogio -target android -appid com.example.app -icon icon.png -o app.apk ./cmd/app
```

Android builds require `ANDROID_HOME` and `ANDROID_NDK_ROOT`. Keep `~/.android/debug.keystore` (password `android`) so debug builds use a consistent signing key across `adb install -r` updates.

## Syncing With Upstream (`scripts/gio-sync.sh`)

`scripts/gio-sync.sh` rewrites `"gioui.org/` to `"github.com/hhhapz/giokit/gio/` across Go source files:

- **Snapshot commits** (`gio: upstream gioui.org@… gioui.org/shader@… gioui.org/x@…`) hold pristine rewritten upstream trees and touch only `gio/`. Each snapshot commit is parented on the previous snapshot commit; the newest one reachable from `HEAD` is the base against which local changes are diffed. Never squash a snapshot commit into another commit.
- **Update upstream:** `scripts/gio-sync.sh update <gio-ref> [shader-ref] [x-ref]` creates a new snapshot commit on top of the previous base and merges it into `HEAD`, surfacing conflicts only where `giokit` modified upstream files.
- **Cherry-pick an upstream commit:** `scripts/gio-sync.sh pick <sha>` rewrites paths and applies a single upstream commit with `git am`.
- **Export patches for upstream:** `scripts/gio-sync.sh export [rev-range]` writes `gio/` commits since the base as patches against `gioui.org` paths.
- **Verify:** `scripts/gio-sync.sh check` verifies that the latest snapshot commit matches its recorded upstream versions and that no module in the repo depends on `gioui.org`.

Rules when modifying `gio/`:
1. Regular commits may modify `gio/` alongside `kit/`; only `gio: upstream` snapshot commits are restricted to pristine upstream snapshots.
2. Put new functionality in standalone `giokit_*.go` files where possible and keep edits inside upstream files small to minimize merge conflicts.
3. Mark inline edits inside upstream files with a `giokit:` comment explaining the change.
