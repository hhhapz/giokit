# Custom Fragment Shaders (`paint.ShaderOp`)

A fork patch (see [gio-patches.md](gio-patches.md)). It paints a rectangle with an app-written fragment shader, using parameters that can change every frame.

```go
var caustics = paint.NewShader(shaders.Shader_caustics_frag) // once, package level

defer clip.Rect(r).Push(ops).Pop()
paint.ShaderOp{Shader: caustics, Params: params, Fallback: bg}.Add(ops)
paint.PaintOp{}.Add(ops)
```

## Authoring

Write a fragment body in GLSL ES 3.10 that defines `vec4 shade(vec2 uv)`, one file per shader (`caustics.frag`). The template that wraps it provides:

| Name | Meaning |
|---|---|
| `uv` | 0..1 across the innermost clip's bounds, even where an outer clip or the window cuts the paint |
| `gk_param(int i)` | `Params[4i:4i+4]` as a vec4, for `i` below `ceil(len(Params)/4)`; the last vec4 is zero-padded, and larger indices read other paints' data |
| `gk_origin()`, `gk_size()` | the innermost clip's bounds in framebuffer pixels |

Return **premultiplied, linear** RGBA. Gio blends One/OneMinusSrcAlpha into linear framebuffers, so port sRGB, straight-alpha prototypes by linearising colours and multiplying rgb by alpha. Precision is `highp` throughout. Wrap time on the CPU (for example modulo a long period) so `sin` stays accurate.

The body is written in GLSL ES 3.10 but is also cross-compiled to GLSL ES 1.00 (OpenGL ES, WebGL) and GLSL 1.50, so keep to what those can express. Loops need constant bounds. Avoid bitwise and unsigned-integer operations, `texelFetch`, and arrays indexed by non-constant expressions outside loops. `spirv-cross` reports anything it cannot translate when you generate.

Compile from the package directory:

```sh
go run github.com/hhhapz/giokit/gio/shader/cmd/convertshaders -paint -package shaders -dir . -targets spirv,glsl
```

That writes `shaders.go` (`Shader_<file>_frag`, a `paint.ShaderSources`) and `z*.frag.{blit,cover}.*` files next to it; commit all of them. With `-o dir/file.go`, both go into `dir`. It needs `glslangValidator`, `spirv-opt` and `spirv-cross` on `PATH`. Add `hlsl` (fxc under wine) and `msl` (xcrun) to `-targets` for Direct3D and Metal.

## Limits

- **Parameters:** up to `paint.MaxShaderParams` (1020) float32s per op, so there is no push-constant budget. They go into a per-frame RGBA32F texture 1024 texels wide (16 KiB per row), uploaded once per frame. The texture holds at most 2048 rows (32 MiB, about two million texels), or less where the device's maximum texture size is lower; paints past that fall back. Each `gk_param` call is one texel fetch, so read parameters once into locals.
- **Cost:** neither recording nor drawing allocates per paint, and a paint under `clip.Rect` builds no path. A frame of shader paints allocates as much as a frame of colour fills (`TestShaderFrameAllocs`). The fragment shader's own work, including its texel fetches, is extra. Each `*Shader` builds its four pipelines once, synchronously, on its first paint (`gpu.Stats.ShaderPipelines`), and keeps them until the window closes. Create Shaders once; recreating them (for example on reload) grows that set.
- **Rotation:** under a rotated or sheared transform, `uv` spans the axis-aligned bounds.
- **Fallback:** the paint fills with `Fallback`, and never errors, when the backend has no compiled variant, has no float textures (OpenGL ES 2, WebGL 1), or fails to build the pipelines. A frame that would need a larger parameter texture than the device can allocate also falls back; later frames that fit draw again.
- **Diagnostics:** `gpu.Stats.ShaderFallbacks` counts fallen-back paints and `gpu.ShaderErr` (`headless.Window.ShaderErr`) gives the latest reason. Tests use them to tell a drawn effect from its fallback.

## Backends

| Backend | Status |
|---|---|
| Vulkan (Linux, Android) | Works; tested headless on Linux |
| OpenGL ES 3 / EGL (Linux, Android) | Works; tested headless on Linux |
| WebGL 2 | Works; checked by hand in headless Chromium (SwiftShader), not covered by automated tests |
| macOS OpenGL (GLSL 150) | Generated, untested |
| Direct3D 11, Metal | Always the fallback for now: no DXBC/metallib for giokit's vertex shader, and those backends refuse RGBA32F textures. Their tests check the fallback instead. |

Android and native Windows/macOS rendering have not been run on devices.
