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

## Transformed paint groups

Use `paint.PushTransformLayer(ops, bounds, transform)` to move or rotate a
collection of paints together. The bounds are in the coordinate system the
paints use inside the layer. The renderer clips the source to those bounds,
draws into a transparent texture, and applies the transform to a textured
quad. Ancestor transforms and clips apply to that quad. Shader coordinates
inside the layer use the source coordinate system before composition.

Layer contents repaint every frame, using renderer-owned targets. Keep
the bounds close to the content. Paints under arbitrary path clips, or on a
backend without the affine layer pipeline, draw directly under the transform.
That fallback can rebuild paths and uses the ordinary transformed shader
coordinates. `gpu.ReadStats` reports repaints, composites, target allocations,
and direct fallbacks.

Register input and semantics outside the paint layer. Push the same
`op.Affine` around those operations to have Gio map pointer events back to
the source coordinates.

## Sampleable paint groups

`paint.PushShaderLayer` captures a bounded group once in the current frame.
It can shade its own composite, and any number of later `paint.LayerOp`s
can sample the same capture. A `.layer.frag` file is a layer fragment body.
The same `convertshaders -paint` command builds ordinary `.frag` and
`.layer.frag` files in one directory. Wrap the generated layer source in
`paint.NewLayerShader` once per effect.

```go
var ripple = paint.NewLayerShader(shaders.Shader_ripple_layer_frag)

group := paint.PushShaderLayer(ops, paint.ShaderLayer{
    Bounds: well, Padding: 4, Transform: motion,
    Effect: paint.LayerEffect{Shader: ripple, Params: params},
})
drawWell(ops)
group.Pop()

paint.LayerOp{Source: group.Source(), Bounds: preview}.Add(ops)
```

The source contains only paints inside `Bounds`, in the source coordinate
system. `Padding` surrounds it with transparent pixels and expands the
self-composite by the same number of pixels. The padded source must fit
within the backend's maximum texture dimensions. `Transform` and the enclosing
transform and clip apply to the composite. `LayerOp.Bounds` independently
defines the destination rectangle before its transform. Set `CaptureOnly`
to omit the self-composite, for example when preparing a softened texture
for several panels. A nil effect shader uses the plain composite. Later
consumers always see the original capture pixels, including when the
self-composite runs an effect.

| Layer `shade(vec2 uv)` input | Meaning |
|---|---|
| `uv` | 0..1 across the local destination, including any self-composite padding. The enclosing clip and affine transform leave these coordinates intact. |
| `gk_origin()`, `gk_size()` | Local destination origin and size in pixels, before the affine transform. Ordinary `ShaderOp` keeps its framebuffer-coordinate contract. |
| `gk_source_size()` | Unpadded source width and height in pixels. Divide a pixel displacement by this size for a source UV displacement. |
| `gk_sample_source(vec2 uv)` | Sample the source with `(0,0)` at the top left of its unpadded content and `(1,1)` at the bottom right. Filtering is bilinear. Samples outside the content see transparent padding and clamp to transparent guard texels within the capture's atlas region. |
| `gk_param(int i)` | The same per-paint parameter contract as `ShaderOp`. |

Samples and results are premultiplied linear RGBA. For a padded self-composite,
map the destination back to source UVs with
`(gk_origin() + uv*gk_size() - sourceMin) / gk_source_size()`, where `sourceMin`
is the original `Bounds.Min` supplied as parameters.

Capture references resolve in execution order. A capture becomes available
at `Pop`. Replaying a recording executes a fresh capture each time, and
later consumers bind to the latest completed instance of that reference in
the current frame. A failed replay makes that reference unavailable until
the next successful capture. A consumer with an absent source, including a
reference from a previous frame without a replay, skips the draw. A failed
shader or parameter upload uses the plain composite. Under an enclosing
path clip, without capture support, or if a target cannot be allocated, a
self-composite paints directly and the capture is unavailable to later
consumers. A standalone `LayerOp` under a path clip skips the draw.

Capture targets are renderer-owned and reused when their sizes fit. The
renderer finishes and prepares each source pass before its consumers and
keeps their destination attachments separate. Diagnostics are
`LayerCaptures`, `LayerEffects`, `LayerFallbacks`, `LayerEffectFallbacks`, and
`LayerTargetAllocations` in `gpu.ReadStats`, `Window.GPUStats`, and
`kit.App.LastFrame`. Headless rendering also exposes the latest fallback
reason through `ShaderErr`.
