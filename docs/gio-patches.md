# Gio Fork (`gio/`)

`giokit` carries an in-tree fork of [Gio](https://gioui.org) in `gio/`, imported as `github.com/hhhapz/giokit/gio/...`. Installing `giokit` with `go get github.com/hhhapz/giokit` brings it along automatically without a `replace` directive.

Applications import `github.com/hhhapz/giokit/gio/app`, `github.com/hhhapz/giokit/gio/layout`, and sibling packages instead of `gioui.org/...`. `gio/` contains upstream `gioui.org`, the `gioui.org/shader` packages Gio uses (`shader`, `shader/gio`, `cmd/convertshaders`), `gioui.org/x/styledtext`, and `gogio` from `gioui.org/cmd`. `gio/UPSTREAM` records the exact upstream versions, and Gio's dual license (Unlicense OR MIT) remains in `gio/LICENSE`.

Nothing in an application's dependency graph may import upstream `gioui.org`: two copies of Gio cannot link into the same binary (their cgo symbols collide), and their Go types are distinct. Any Gio helper package needed by `giokit` is synced into `gio/` via `scripts/gio-sync.sh` rather than imported from `gioui.org`.

Linker flags target the fork's import path:

```sh
go build -ldflags="-X 'github.com/hhhapz/giokit/gio/app.ID=com.example.App'" ./cmd/app
```

## Mobile Packaging (`gogio`)

Package Android and iOS builds with the fork's `gogio` (`gio/cmd/gogio`), since stock `gogio` looks up `gioui.org/app` to locate Gio's Java and Objective-C runtime glue:

```sh
go get -tool github.com/hhhapz/giokit/gio/cmd/gogio
go tool gogio -target android -appid com.example.app -icon icon.png -o app.apk ./cmd/app
```

Android builds require `ANDROID_HOME` (with a platform SDK and build-tools installed) and `ANDROID_NDK_ROOT`. Keep a persistent `~/.android/debug.keystore` (password `android`) so debug builds are signed with the same key across rebuilds and `adb install -r` can update an installed APK in place.

## Syncing With Upstream (`scripts/gio-sync.sh`)

`scripts/gio-sync.sh` rewrites `"gioui.org/` to `"github.com/hhhapz/giokit/gio/` across Go source files:

- **Snapshot commits** (`gio: upstream gioui.org@… gioui.org/shader@… gioui.org/x@…`) contain pristine rewritten upstream trees and touch only `gio/`. Each snapshot commit is parented on the previous snapshot commit; the newest one reachable from `HEAD` is the base against which local changes are diffed. Never squash a snapshot commit into another commit.
- **Update upstream:** `scripts/gio-sync.sh update <gio-ref> [shader-ref] [x-ref]` creates a new snapshot commit on top of the previous base and merges it into `HEAD`, surfacing conflicts only where `giokit` modified upstream files.
- **Cherry-pick an upstream commit:** `scripts/gio-sync.sh pick <sha>` rewrites paths and applies a single upstream commit with `git am`.
- **Export patches for upstream:** `scripts/gio-sync.sh export [rev-range]` writes `gio/` commits since the base as patches against `gioui.org` paths.
- **Verify:** `scripts/gio-sync.sh check` verifies that the latest snapshot commit matches its recorded upstream versions and that no module in the repo depends on `gioui.org`.

Guidelines when editing `gio/`:
1. Regular commits may modify `gio/` alongside `kit/`; only `gio: upstream` snapshot commits are restricted to pristine upstream snapshots.
2. Put new functionality in standalone `giokit_*.go` files where possible and keep edits inside upstream files minimal to keep merges clean.
3. Mark inline edits inside upstream files with a `giokit:` comment explaining the change.

## Summary of Changes Over Upstream

| Area | Change |
|---|---|
| Vulkan & backend selection | Requests Vulkan 1.1 where supported; adds `GIOKIT_GPU` (`vulkan`, `opengl`, `warp`) backend selection for windows and headless tests. |
| Wayland | Tries Vulkan before EGL on Wayland; reloads cursor themes on output scale changes; scales high-resolution scroll wheels evenly; implements Wayland file drops (`input.DropEvent`); draws when a startup `wl_surface.frame` callback goes unanswered; adds `app.GiokitTrace` hooks. |
| Labels & semantics | Clips `widget.Label` semantic bounds to laid-out text size; preserves semantics on clip areas whose pointer handler requests zero gestures; adds `semantic.Image` and WAI-ARIA role classes (`Link`, `Slider`, `Tab`, `MenuItem`, etc.) to `semantic.ClassOp`. |
| Input & focus | Adds `Source.Bounds` and `Source.FocusedTag` on `input.Source`; adds `key.MoveFocusCmd` so non-keyboard devices (gamepads) can move focus directionally. |
| Keys & timestamps | Adds physical key codes (`key.Code`, including `Numpad0`..`Numpad9`) on `key.Event` and `key.Filter` across Web, X11, Wayland, Windows, and macOS, plus `Code.Name` layout mapping; populates `key.Event.Time` from platform event timestamps. |
| Editor keys | Adds `Ctrl+Backspace`/`Delete` word deletion on Windows and Linux, selection collapse on `Left`/`Right`, and single-line `Up`/`Down` caret movement. |
| Streaming textures | Adds cross-platform `paint.Stream` (Metal, Direct3D 11, OpenGL ES, Vulkan, WebGL) plus zero-copy Linux DMA-BUF texture import on both OpenGL ES and Vulkan. |
| Custom shaders & layers | Adds `paint.ShaderOp` ([graphics-and-media.md](graphics-and-media.md)), `driver.TextureFormatRGBA32F`, `paint.PushTransformLayer`, `paint.PushShaderLayer`, `paint.LayerOp`, and `paint.Snapshot`. |
| GPU stats & fast paths | Adds `gpu.ReadStats` and `headless.Window.Stats` (path builds, shader pipelines/fallbacks, layer counters); skips clip-path generation for axis-aligned scaled images; caches Vulkan descriptor sets and allocates descriptor writes/barriers on the C stack; copies Unix GL shader sources into C memory safely; adds Direct3D 11 WARP headless fallback on Windows. |
| Web & Android | Listens for key events on the browser `window` when no text input is focused; on Android, opens an IME connection only while a text editor has focus, claims `Escape` so it does not trigger Back, and drops stable-layout bar insets when fullscreen. |

## Selected Details

### Vulkan, Wayland, and `GIOKIT_GPU`

On Linux and FreeBSD, building with Vulkan requires `vulkan-headers` (`-tags novulkan` builds OpenGL only); `libvulkan` itself is loaded dynamically at runtime with automatic fallback to EGL. `vk.CreateInstance` requests Vulkan 1.1 when supported by the loader (required for DMA-BUF import) and falls back to 1.0.

On Wayland, window creation tries Vulkan before EGL (saving ~30 MB of RSS per process on Mesa RADV compared to Gallium GL), while X11 retains upstream's OpenGL default. `GIOKIT_GPU=vulkan` or `GIOKIT_GPU=opengl` overrides the choice for Wayland windows and `gpu/headless` tests; on Windows, `GIOKIT_GPU=warp` selects the Direct3D 11 WARP software rasterizer.

Wayland windows also reload `wl_cursor_theme` and update cursor surface buffer scale whenever the output scale changes (`reloadCursors`), scale high-resolution wheel sub-steps uniformly (`app/giokit_scroll.go`; see [pitfalls.md #22](pitfalls.md#22-high-resolution-wheel-skipped-17px-once-per-click-wayland)), deliver `text/uri-list` drag-and-drop files as `input.DropEvent` matching macOS and Windows, and schedule a fallback draw if a compositor leaves an initial `wl_surface.frame` callback unanswered.

### Desktop Editing Keys (`widget/editor.go`, `widget/text.go`)

| Key | `giokit/gio` | Upstream Gio |
|---|---|---|
| `Ctrl+Backspace` / `Ctrl+Delete` (Windows, Linux) | Deletes previous / next word | Ignored (`Ctrl` is swallowed by the shortcut branch) |
| `Left` / `Right` with active selection | Collapses caret to left / right edge of selection | Clears selection and moves caret one character from its old end |
| `Up` / `Down` in a single-line editor | Moves caret to start / end of line | Calls `MoveLines` on the single line, leaving caret in place |

### Streaming Images (`paint.Stream`) and Zero-Copy DMA-BUF Import

An `ImageOp` in Gio is immutable: displaying video with `paint.NewImageOp` per frame allocates a new texture, uploads CPU pixels, and builds mipmaps every frame.

`paint.Stream` (`NewStream`, `Submit(StreamFrame)`, `Close`, `Size`, `Add`, `ImportState`, `Filter`, `OnFrame`) lets any goroutine submit frames where the newest frame wins and superseded frames have their `Release` callback run immediately. Across Metal, Direct3D 11, OpenGL ES, Vulkan, and WebGL, the renderer keeps a single persistent texture per stream (linear or nearest filter, no mipmaps), resizing it only when frame dimensions change and uploading only when the sequence number advances.

On Linux, when `StreamFrame.DMABuf` is populated, both GPU backends import the hardware surface with zero copies:
- **OpenGL ES (`gpu/internal/opengl/dmabuf_linux.go`):** Imports the fd via `eglCreateImageKHR` (`EGL_LINUX_DMA_BUF_EXT`), allocates immutable storage with `glEGLImageTargetTexStorageEXT`, and wraps it in an `SRGB8_ALPHA8` `glTextureViewOES` so it samples as sRGB.
- **Vulkan (`internal/vk/giokit_dmabuf.go`, `gpu/internal/vulkan/dmabuf.go`):** Enables `VK_EXT_external_memory_dma_buf`, `VK_EXT_image_drm_format_modifier`, and `VK_EXT_queue_family_foreign` on Vulkan 1.1, imports single-plane `ABGR8888`/`XBGR8888`/`ARGB8888`/`XRGB8888` buffers into dedicated memory with an sRGB image view, exports implicit write fences via `DMA_BUF_IOCTL_EXPORT_SYNC_FILE` (Linux 6.0+) before acquiring from `VK_QUEUE_FAMILY_FOREIGN_EXT`, and releases images back to the foreign queue at `EndFrame`.

Up to 12 imported buffer IDs are cached per stream, and bound DMA-BUF frames are reference-counted (`Hold`/`Unhold`) so multiple windows can sample the same stream safely. When zero-copy import is unsupported or fails, `Stream` sets `ImportUnsupported` and producers fall back to CPU uploads.
