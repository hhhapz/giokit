# Graphics, Shaders, and Media

## Caching Custom Vector Drawing (`kit.DrawCache`)

Gio caches a filled shape's GPU vertex buffer by the recorded op list and offset that emitted it. Because the frame's root `gtx.Ops` is reset on every frame, any `clip.Outline`, `clip.Path`, or `clip.RRect` drawn directly into `gtx.Ops` is re-flattened on the CPU and re-uploaded to the GPU on every redraw.

On screens that redraw continuously (scrolling, dragging, animations, or WebGL), wrap custom geometry in a `kit.DrawCache[K]` keyed on the values that affect its shape:

```go
type boardKey struct {
	size  image.Point
	theme string
}

// Rebuilds GPU buffers only when board size or theme changes:
v.boardCache.Draw(gtx, boardKey{size: gtx.Constraints.Max, theme: th.Name}, func(gtx layout.Context) {
	drawGridAndDecorations(gtx, th)
})
```

### Strategies for Effective `DrawCache` Keys

- **Scrolled or dragged content:** Translation (`op.Offset`) does not break Gio's path cache, whereas scale, rotation, and shear do. Record static content at `(0, 0)` and replay it under `op.Offset(image.Pt(0, -scrollY))` (`call := v.cache.Record(...)`, push offset, `call.Add(gtx.Ops)`).
- **Animated colors and fades:** The GPU frees cached geometry if a recording goes unused for even one frame, so putting a continuously changing alpha or color in `K` still rebuilds every frame. Instead, record the shape with `paint.PaintOp{}` alone (no `paint.ColorOp` inside the recording) and emit `paint.ColorOp{Color: current}.Add(gtx.Ops)` right before `call.Add(gtx.Ops)`.
- **Custom interactive controls:** Keep `th.Press`, `Clickable`, and semantic `Tag` ops *outside* the recording, and cache only the visual geometry inside `th.Press`'s callback keyed on `(size, steppedHover, st.Pressed, st.Focused)`.
- **Never use `clip.Stroke`:** Draw outlines as filled inner/outer rings (`kit.Border`) and icons as filled polygons; `clip.Stroke` tessellates on the CPU without caching.
- **Verify in tests:** Use `h.ExpectPathBuilds(maxPerFrame, fn)` in `kittest` after one warm-up frame to confirm scrolling or dragging builds near-zero paths.

## Custom Fragment Shaders (`paint.ShaderOp`)

`gio/op/paint` lets you fill any clipped rectangle with a custom GLSL fragment shader and up to `paint.MaxShaderParams` (`1020`) per-frame `float32` parameters:

```go
var caustics = paint.NewShader(shaders.Shader_caustics_frag) // allocate once at package/init scope

defer clip.Rect(bounds).Push(gtx.Ops).Pop()
paint.ShaderOp{
	Shader:   caustics,
	Params:   []float32{elapsedSeconds, intensity, float32(bounds.Dx()), float32(bounds.Dy())},
	Fallback: th.Panel,
}.Add(gtx.Ops)
paint.PaintOp{}.Add(gtx.Ops)
```

### Writing and Compiling `.frag` Files

Create one GLSL ES 3.10 file per shader (`caustics.frag`) defining `vec4 shade(vec2 uv)`:

```glsl
vec4 shade(vec2 uv) {
    vec4 p0 = gk_param(0); // Params[0..3]: x=time, y=intensity, z=w, w=h
    float wave = 0.5 + 0.5 * sin(uv.x * 12.0 + p0.x);
    vec3 rgb = vec3(0.1, 0.3, 0.5) * wave * p0.y;
    float alpha = 0.8;
    return vec4(rgb * alpha, alpha); // Premultiplied linear RGBA
}
```

| Shader Built-In | Meaning |
|---|---|
| `uv` | `0..1` across the innermost clip's bounds, even when clipped further by an ancestor or window edge. |
| `gk_param(int i)` | `Params[4*i : 4*i+4]` as a `vec4` (zero-padded in the final `vec4`). Read into a local variable once per `i` (each call is one texel fetch from the shared per-frame `RGBA32F` parameter texture). |
| `gk_origin()`, `gk_size()` | Innermost clip origin and size in framebuffer pixels. |

Authoring rules:
- Return **premultiplied linear RGBA** (`highp`). Convert sRGB colors to linear and multiply `rgb` by `alpha`.
- Wrap `time` values on the CPU (e.g. modulo a period) so `sin`/`cos` stay accurate over long sessions.
- Because `convertshaders` cross-compiles to GLSL ES 1.00 and GLSL 1.50 as well as SPIR-V, use constant loop bounds and avoid bitwise/unsigned operations, `texelFetch`, and dynamic array indexing outside constant-bounded loops.

Compile shaders into Go sources (requires `glslangValidator`, `spirv-opt`, and `spirv-cross` on `PATH`) and commit the generated files:

```sh
go run github.com/hhhapz/giokit/gio/shader/cmd/convertshaders -paint -package shaders -dir . -targets spirv,glsl
```

Backends that support `RGBA32F` parameter textures and compiled variants (Vulkan, OpenGL ES 3 / EGL, WebGL 2) execute the shader; other backends (OpenGL ES 2, WebGL 1, and currently Direct3D 11 and Metal) cleanly fill `ShaderOp.Fallback` without error. Use `h.ExpectShadersDrawn(fn)` in `kittest` to assert that shader draws did not fall back.

## Transform Layers and Sampleable Post-Processing Layers

### Moving or Rotating Complex Groups (`paint.PushTransformLayer`)

Scaling or rotating vector paths directly re-flattens their geometry every frame. `paint.PushTransformLayer(ops, bounds, affine)` renders a group into a renderer-managed texture clipped to `bounds` and composites it as a single transformed quad:

```go
layer := paint.PushTransformLayer(gtx.Ops, cardBounds, motionTransform)
drawCardVisuals(gtx)
layer.Pop()
```

Keep input handlers (`Clickable`, `Tag`) outside the paint layer, wrapped in a matching `op.Affine` so Gio maps pointer events back to local coordinates.

### Post-Processing and Multi-Sampling (`paint.PushShaderLayer` and `paint.LayerOp`)

`paint.PushShaderLayer` captures a bounded group once in the current frame so you can apply a `.layer.frag` effect (blur, refraction, ripple, drop-glow) and/or sample that capture multiple times later in the frame via `paint.LayerOp`:

```go
var ripple = paint.NewLayerShader(shaders.Shader_ripple_layer_frag) // compiled by the same convertshaders -paint command

group := paint.PushShaderLayer(gtx.Ops, paint.ShaderLayer{
	Bounds:    wellRect,
	Padding:   8, // Transparent border pixels around Bounds for filter bleed
	Transform: transform,
	Effect:    paint.LayerEffect{Shader: ripple, Params: params},
})
drawScene(gtx)
group.Pop()

// Optionally sample the raw un-effected capture again elsewhere in the frame:
paint.LayerOp{Source: group.Source(), Bounds: minimapRect}.Add(gtx.Ops)
```

In a `.layer.frag` file, `shade(vec2 uv)` additionally has access to `gk_source_size()` (unpadded source dimensions in pixels) and `gk_sample_source(vec2 uv)` (bilinear sample of the captured source where `(0,0)`..`(1,1)` spans the unpadded `Bounds`, clamping to transparent guard texels outside). Set `CaptureOnly: true` on `ShaderLayer` when preparing a shared backdrop or blur source without drawing a self-composite.

## Streaming Video (`paint.Stream`, `kit/x/video`, and `media`)

Never call `paint.NewImageOp` per frame for video, camera feeds, or remote desktop streams (every `NewImageOp` allocates a new GPU texture and generates mipmaps). Instead, push frames from a background goroutine into a `*paint.Stream` and lay it out with `video.Video`.

### Playing Video with Hardware Decoding

Install the `media` module (`go get github.com/hhhapz/giokit/media@latest`), wire `stream.OnFrame = app.Invalidate`, and decode on a worker goroutine:

```go
// Setup once:
v.stream = paint.NewStream()
v.stream.OnFrame = app.Invalidate

// Producer goroutine:
func playVideo(ctx context.Context, path string, stream *paint.Stream) error {
	f, err := media.OpenFile(path)
	if err != nil {
		return err
	}
	defer f.Close()

	dec, err := media.NewDecoder(f.Codec(), media.Options{
		Hardware: media.HardwareAuto, // Uses zero-copy VA-API DMA-BUF where supported, else software
		DMABuf:   stream.ImportState() != paint.ImportUnsupported,
		Config:   f.Config(),
	})
	if err != nil {
		return err
	}
	defer dec.Close()

	for ctx.Err() == nil {
		pkt, err := f.Read()
		if errors.Is(err, io.EOF) {
			return dec.Flush(func(fr media.Frame) { stream.Submit(fr.StreamFrame()) })
		}
		if err != nil {
			return err
		}
		if err := dec.Decode(pkt, func(fr media.Frame) {
			stream.Submit(fr.StreamFrame()) // Stream owns and releases fr automatically
		}); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// In layout(gtx):
video.Video{
	ID:     "player",
	Stream: v.stream,
	Fit:    video.FitContain, // FitContain, FitCover, FitFill, or FitNone
	Label:  "Preview video",
}.Layout(gtx, th, &v.videoState)
```

- **Mapping pointer coordinates onto video frames:** For remote-desktop clients, crop tools, or interactive video overlays, call `framePt, ok := v.videoState.ToFrame(windowPt)` (`ok` is `false` inside letterbox bars) and `widgetPt, ok := v.videoState.FromFrame(framePt)`.
- **Hardware decode backends:** `media` supports VA-API on Linux (zero-copy `DMA-BUF` import on both Vulkan and OpenGL ES, or CPU readback), D3D11VA on Windows, and VideoToolbox on macOS. Set `GIOKIT_VIDEO=software`, `readback`, `zerocopy`, `vaapi`, `d3d11va`, or `videotoolbox` to override `media.HardwareAuto` at runtime.

## Streaming PCM Audio (`media/audio`)

`github.com/hhhapz/giokit/media/audio` plays live PCM audio streams through the OS default output via `miniaudio` (loading PipeWire, PulseAudio, ALSA, CoreAudio, or WASAPI dynamically at runtime with no extra system build dependencies):

```go
player, err := audio.New(audio.Config{
	SampleRate: 48000,
	Channels:   2,
})
if err != nil {
	return err
}
defer player.Close()

// Write interleaved float32 or int16 PCM samples from your decode goroutine:
_, _ = player.Write(pcmBytes)
```

## Shipping Self-Contained Binaries with Static FFmpeg

By default, `media` links system FFmpeg via `pkg-config` (apt/dnf on Linux, Homebrew on macOS, MSYS2 on Windows). To ship a standalone binary without requiring users to install FFmpeg, build a minimal LGPL v2.1 static FFmpeg + `dav1d` archive once per platform and pass `-tags ffmpeg_static`:

```sh
./scripts/ffmpeg-static.sh                      # Builds into build/ffmpeg/<goos>-<goarch>
go build -tags ffmpeg_static ./cmd/yourapp
```

When `media` is consumed from the Go module cache (outside a local `giokit` checkout), build static FFmpeg into a custom prefix and point cgo at it:

```sh
FFMPEG_PREFIX=/opt/ffmpeg-static ./scripts/ffmpeg-static.sh
export CGO_CFLAGS=-I/opt/ffmpeg-static/include
export CGO_LDFLAGS=-L/opt/ffmpeg-static/lib
go build -tags ffmpeg_static ./cmd/yourapp
```

Requirements and licensing for `-tags ffmpeg_static`:
- Build tools needed on the build host: `curl`, `make`, `pkg-config`, `meson`, `ninja`, and `nasm` on `x86_64` (run from MSYS2 `MINGW64`/`UCRT64` on Windows). On Linux, `libva` and `libva-drm` remain dynamically linked so vendor VA drivers load at runtime.
- Go does not hash `.a` archives into its build cache; pass `-a` to `go build` (or run `go clean -cache`) after rebuilding static FFmpeg.
- `scripts/ffmpeg-static.sh` builds strictly without `--enable-gpl` or `--enable-nonfree` (LGPL v2.1+). When distributing a statically linked binary, include FFmpeg's `COPYING.LGPLv2.1` and `dav1d`'s BSD-2-Clause notices, the FFmpeg source archive + `scripts/ffmpeg-static.sh`, and your app's source or object files for relinking.
