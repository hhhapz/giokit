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
| `gk_param(int i)` | `Params[4i:4i+4]` as a vec4 (zero-padded) |
| `gk_origin()`, `gk_size()` | the innermost clip's bounds in framebuffer pixels |

Return **premultiplied, linear** RGBA. Gio blends One/OneMinusSrcAlpha into linear framebuffers, so port sRGB, straight-alpha prototypes by linearising colours and multiplying rgb by alpha. Precision is `highp` throughout. Wrap time on the CPU (for example modulo a long period) so `sin` stays accurate.

Compile from the package directory:

```sh
go run github.com/hhhapz/giokit/gio/shader/cmd/convertshaders -paint -package shaders -dir . -targets spirv,glsl
```

That writes `shaders.go` (`Shader_<file>_frag`, a `paint.ShaderSources`) and `z*.frag.{blit,cover}.*` files next to it; commit all of them. It needs `glslangValidator`, `spirv-opt` and `spirv-cross` on `PATH`. Add `hlsl` (fxc under wine) and `msl` (xcrun) to `-targets` for Direct3D and Metal.

## Limits

- **Parameters:** up to `paint.MaxShaderParams` (1020) float32s per op. They go into a per-frame RGBA32F texture, uploaded once per frame, so there is no push-constant budget. Each `gk_param` call is one texel fetch, so read parameters once into locals.
- **Cost:** a paint costs what a colour fill costs: one quad, no allocation, no path under `clip.Rect`. Each `*Shader` builds its pipelines once, on first use (`gpu.Stats.ShaderPipelines`).
- **Rotation:** under a rotated or sheared transform, `uv` spans the axis-aligned bounds.
- **Fallback:** the paint fills with `Fallback`, and never errors, when the backend has no compiled variant or pipeline creation fails. It also falls back where float textures are missing (OpenGL ES 2, WebGL 1).

## Backends

| Backend | Status |
|---|---|
| Vulkan (Linux, Android) | Works; tested headless |
| OpenGL ES 3 / EGL (Linux, Android) | Works; tested headless |
| WebGL 2 | Same GLSL ES path; builds, not yet run in a browser |
| macOS OpenGL (GLSL 150) | Generated, untested |
| Direct3D 11, Metal | Always the fallback for now: no DXBC/metallib for giokit's vertex shader, and no RGBA32F format in those backends |
