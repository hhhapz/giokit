// SPDX-License-Identifier: Unlicense OR MIT

package headless

import (
	"errors"
	"image"
	"image/color"
	"math"
	"runtime"
	"testing"

	"github.com/hhhapz/giokit/gio/f32"
	"github.com/hhhapz/giokit/gio/gpu"
	"github.com/hhhapz/giokit/gio/gpu/internal/driver"
	"github.com/hhhapz/giokit/gio/gpu/internal/rendertest/testshaders"
	"github.com/hhhapz/giokit/gio/op"
	"github.com/hhhapz/giokit/gio/op/clip"
	"github.com/hhhapz/giokit/gio/op/paint"
)

var sampleLayer = paint.NewLayerShader(testshaders.Shader_sample_layer_frag)

func TestShaderLayerConsumers(t *testing.T) {
	w := shaderLayerWindow(t)
	probe := observeLayerTargets(t, w)
	solid := paint.NewShader(testshaders.Shader_solid_frag)
	src := image.Rect(29, 61, 53, 77)
	left := image.Rect(2, 4, 50, 36)
	right := image.Rect(60, 4, 108, 36)
	bg := color.NRGBA{B: 255, A: 255}
	red := color.NRGBA{R: 255, A: 255}
	green := color.NRGBA{G: 255, A: 255}
	var ops op.Ops
	draw := func(src image.Rectangle) {
		t.Helper()
		ops.Reset()
		capture := paint.PushShaderLayer(&ops, paint.ShaderLayer{Bounds: src, CaptureOnly: true})
		// A regular ShaderOp inside the capture uses the same parameter texture.
		redClip := clip.Rect(image.Rect(src.Min.X, src.Min.Y, src.Min.X+src.Dx()/2, src.Min.Y+src.Dy()/2)).Push(&ops)
		paint.ShaderOp{Shader: solid, Params: []float32{1, 0, 0, 1}, Fallback: red}.Add(&ops)
		paint.PaintOp{}.Add(&ops)
		redClip.Pop()
		opacity := paint.PushOpacity(&ops, .5)
		paint.FillShape(&ops, green, clip.Rect(image.Rect(src.Min.X+src.Dx()/2, src.Min.Y+src.Dy()/2, src.Max.X, src.Max.Y)).Op())
		opacity.Pop()
		capture.Pop()

		// A fullscreen opaque paint can hide a self-composite while its capture
		// remains live. It must not discard the capture or its children.
		paint.Fill(&ops, bg)
		params := []float32{1, 2, 0, 1} // a flip plus a two-source-pixel offset
		paint.LayerOp{Source: capture.Source(), Bounds: left, Effect: paint.LayerEffect{Shader: sampleLayer, Params: params}}.Add(&ops)
		// The destination and source would fit in the same atlas, but the
		// opacity group's target must be different from the source's target.
		opacity = paint.PushOpacity(&ops, .5)
		params[0], params[3] = 0, 1
		paint.LayerOp{Source: capture.Source(), Bounds: right, Effect: paint.LayerEffect{Shader: sampleLayer, Params: params}}.Add(&ops)
		opacity.Pop()
		if err := w.Frame(&ops); err != nil {
			t.Fatal(err)
		}
		if probe.badSample {
			t.Fatal("sampled a layer target before its render pass ended and it was prepared")
		}
	}

	draw(src)
	before := w.Stats()
	if !requireLayerEffects(t, w) {
		if before.LayerCaptures != 0 || before.LayerEffectFallbacks != 2 {
			t.Fatalf("capture-only fallback counters: %+v", before)
		}
		return
	}
	if before.LayerCaptures != 1 || before.LayerEffects != 2 || before.LayerEffectFallbacks != 0 || before.LayerTargetAllocations != 3 {
		t.Fatalf("expected three separate targets for child opacity, capture, and consumer opacity: %+v", before)
	}
	check := func() {
		img := layerScreenshot(t, w)
		layerPixel(t, img, 44, 10, color.RGBA{R: 255, A: 255}, 0)
		layerPixel(t, img, 20, 10, color.RGBA{B: 255, A: 255}, 0)
		layerPixel(t, img, 27, 10, color.RGBA{B: 255, A: 255}, 0) // two-pixel source offset
		layerPixel(t, img, 38, 10, color.RGBA{R: 255, A: 255}, 0)
		layerPixel(t, img, 20, 28, color.RGBA{G: 188, B: 187, A: 255}, 2)
		layerPixel(t, img, 68, 10, color.RGBA{R: 188, B: 188, A: 255}, 2)
		layerPixel(t, img, 100, 28, color.RGBA{G: 137, B: 225, A: 255}, 2)
		layerPixel(t, img, 34, 67, color.RGBA{B: 255, A: 255}, 0)
	}
	check()
	for range 30 {
		draw(src)
	}
	steady := w.Stats()
	if steady.LayerTargetAllocations != before.LayerTargetAllocations || steady.PathBuilds != before.PathBuilds {
		t.Fatalf("steady draws allocated a target or uploaded a path: before %+v, after %+v", before, steady)
	}
	draw(image.Rect(17, 53, 53, 77))
	check()
	resized := w.Stats()
	if resized.LayerTargetAllocations <= steady.LayerTargetAllocations {
		t.Fatalf("growing the source did not resize a target: before %+v, after %+v", steady, resized)
	}
	draw(image.Rect(17, 53, 53, 77))
	if w.Stats().LayerTargetAllocations != resized.LayerTargetAllocations {
		t.Fatal("the resized target was not reused")
	}
}

func TestShaderLayerReplayAndAtlasEdges(t *testing.T) {
	w := shaderLayerWindow(t)
	var recording op.Ops
	sourceBounds := image.Rect(0, 0, 24, 16)
	rec := op.Record(&recording)
	capture := paint.PushShaderLayer(&recording, paint.ShaderLayer{Bounds: sourceBounds, CaptureOnly: true})
	paint.PaintOp{}.Add(&recording) // inherit the colour of each call site
	capture.Pop()
	replay := rec.Stop()
	var ops op.Ops
	red := color.NRGBA{R: 255, A: 255}
	green := color.NRGBA{G: 255, A: 255}
	paint.ColorOp{Color: red}.Add(&ops)
	replay.Add(&ops)
	first := paint.LayerOp{Source: capture.Source(), Bounds: image.Rect(4, 4, 28, 20), Effect: paint.LayerEffect{Shader: sampleLayer, Params: []float32{0, 0, 0, 1}}}
	first.Add(&ops)
	paint.ColorOp{Color: green}.Add(&ops)
	replay.Add(&ops)
	second := first
	second.Bounds = image.Rect(32, 4, 56, 20)
	second.Add(&ops)
	outside := first
	outside.Bounds = image.Rect(60, 4, 84, 20)
	outside.Effect.Params = []float32{2, 0, 0, 1}
	outside.Add(&ops)
	if err := w.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	if !requireLayerEffects(t, w) {
		return
	}
	st := w.Stats()
	if st.LayerCaptures != 2 || st.LayerTargetAllocations != 1 || st.LayerEffects != 3 || st.LayerEffectFallbacks != 0 {
		t.Fatalf("expected two fresh captures sharing one atlas: %+v", st)
	}
	img := layerScreenshot(t, w)
	layerPixel(t, img, 16, 12, color.RGBA{R: 255, A: 255}, 0)
	layerPixel(t, img, 44, 12, color.RGBA{G: 255, A: 255}, 0)
	for y := 4; y < 20; y++ {
		for x := 60; x < 84; x++ {
			layerPixel(t, img, x, y, color.RGBA{}, 0)
		}
	}
	ops.Reset()
	first.Add(&ops)
	if err := w.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	layerPixel(t, layerScreenshot(t, w), 16, 12, color.RGBA{}, 0)
	if got := w.Stats(); got.LayerEffectFallbacks != st.LayerEffectFallbacks+1 || got.LayerEffects != st.LayerEffects || w.ShaderErr() == nil {
		t.Fatalf("stale source did not use the missing-source fallback: %+v", got)
	}
}

func TestShaderLayerAffinePaddingAndFallback(t *testing.T) {
	w := shaderLayerWindow(t)
	red := color.NRGBA{R: 255, A: 255}
	green := color.NRGBA{G: 255, A: 255}
	bounds := image.Rect(24, 26, 48, 42)
	angle := f32.AffineId().Rotate(f32.Pt(36, 34), math.Pi/2)
	effect := paint.LayerEffect{Shader: sampleLayer, Params: []float32{3, 24, 26, 1}}
	// Preserve valid reflection, but make the generated backend variants absent.
	missing := sampleLayer.Sources()
	missing.SPIRV, missing.GLSL100ES, missing.GLSL150 = "", "", ""
	missing.DXBC, missing.MetalLib = "", ""
	invalid := paint.NewLayerShader(missing)
	var ops op.Ops
	draw := func(effect paint.LayerEffect, padding int, cl func(*op.Ops) clip.Stack) {
		t.Helper()
		ops.Reset()
		deferClip := cl(&ops)
		capture := paint.PushShaderLayer(&ops, paint.ShaderLayer{Bounds: bounds, Padding: padding, Transform: angle, Effect: effect})
		paint.Fill(&ops, red) // clipped to content, including on direct fallback
		paint.FillShape(&ops, green, clip.Rect(image.Rect(38, 34, 48, 42)).Op())
		capture.Pop()
		deferClip.Pop()
		if err := w.Frame(&ops); err != nil {
			t.Fatal(err)
		}
	}
	cl := clip.Rect(image.Rect(30, 17, 50, 43)).Push
	draw(effect, 4, cl)
	if !requireLayerEffects(t, w) {
		layerPixel(t, layerScreenshot(t, w), 40, 28, color.RGBA{R: 255, A: 255}, 0)
		return
	}
	img := layerScreenshot(t, w)
	layerPixel(t, img, 40, 21, color.RGBA{B: 255, A: 255}, 0) // shader writes inside padding
	layerPixel(t, img, 40, 17, color.RGBA{}, 0)
	layerPixel(t, img, 40, 28, color.RGBA{R: 255, A: 255}, 0)
	layerPixel(t, img, 32, 40, color.RGBA{G: 255, A: 255}, 0)
	layerPixel(t, img, 28, 40, color.RGBA{}, 0) // clipped by the ancestor, even under rotation
	layerPixel(t, img, 32, 43, color.RGBA{}, 0)
	angle = f32.AffineId().Rotate(f32.Pt(36, 34), .37)
	draw(effect, 4, clip.Rect(image.Rectangle{Max: w.Size()}).Push)
	img = layerScreenshot(t, w)
	for _, sample := range []struct {
		at   f32.Point
		want color.RGBA
	}{
		{f32.Pt(29, 29), color.RGBA{R: 255, A: 255}},
		{f32.Pt(45, 38), color.RGBA{G: 255, A: 255}},
		{f32.Pt(21, 31), color.RGBA{B: 255, A: 255}},
		{f32.Pt(18, 31), color.RGBA{}},
	} {
		p := angle.Transform(sample.at)
		layerPixel(t, img, int(p.X), int(p.Y), sample.want, 0)
	}
	angle = f32.AffineId().Rotate(f32.Pt(36, 34), math.Pi/2)

	draw(paint.LayerEffect{Shader: invalid}, 4, cl)
	img = layerScreenshot(t, w)
	layerPixel(t, img, 40, 21, color.RGBA{}, 0)
	layerPixel(t, img, 40, 28, color.RGBA{R: 255, A: 255}, 0)
	before := w.Stats()
	if before.LayerCaptures != 3 || before.LayerEffects != 2 || before.LayerEffectFallbacks != 1 || w.ShaderErr() == nil {
		t.Fatalf("missing shader did not use the plain captured composite: %+v", before)
	}

	draw(effect, 4, clip.UniformRRect(image.Rect(25, 17, 48, 48), 12).Push)
	layerPixel(t, layerScreenshot(t, w), 40, 28, color.RGBA{R: 255, A: 255}, 1)
	mid := w.Stats()
	if mid.LayerCaptures != before.LayerCaptures || mid.LayerFallbacks != before.LayerFallbacks+1 || mid.LayerEffectFallbacks != before.LayerEffectFallbacks+1 {
		t.Fatalf("path clip did not use direct paint: before %+v, after %+v", before, mid)
	}

	draw(effect, 1<<28, cl) // reject the oversized target before attempting to allocate it
	layerPixel(t, layerScreenshot(t, w), 40, 28, color.RGBA{R: 255, A: 255}, 0)
	after := w.Stats()
	if after.LayerTargetAllocations != mid.LayerTargetAllocations || after.LayerFallbacks != mid.LayerFallbacks+1 {
		t.Fatalf("oversized layer did not use direct paint: before %+v, after %+v", mid, after)
	}
}

func TestShaderLayerTargetAllocationFailure(t *testing.T) {
	w := shaderLayerWindow(t)
	probe := observeLayerTargets(t, w)
	red := color.NRGBA{R: 255, A: 255}
	var ops op.Ops
	draw := func(size int) {
		t.Helper()
		ops.Reset()
		layer := paint.PushShaderLayer(&ops, paint.ShaderLayer{
			Bounds: image.Rect(5, 5, size, size),
			Effect: paint.LayerEffect{Shader: sampleLayer, Params: []float32{0, 0, 0, 0}},
		})
		paint.Fill(&ops, red)
		layer.Pop()
		if err := w.Frame(&ops); err != nil {
			t.Fatal(err)
		}
	}
	draw(20)
	if !requireLayerEffects(t, w) {
		return
	}
	layerPixel(t, layerScreenshot(t, w), 10, 10, color.RGBA{}, 0)
	before := w.Stats()

	probe.failAllocation = true
	draw(60)
	layerPixel(t, layerScreenshot(t, w), 10, 10, color.RGBA{R: 255, A: 255}, 0)
	after := w.Stats()
	if after.LayerEffects != before.LayerEffects || after.LayerEffectFallbacks != before.LayerEffectFallbacks+1 || !errors.Is(w.ShaderErr(), errTestLayerAllocation) {
		t.Fatalf("expected direct fallback on allocation failure: before %+v, after %+v, error %v", before, after, w.ShaderErr())
	}
	// The old target still fits and must work even while allocation is failing.
	draw(20)
	layerPixel(t, layerScreenshot(t, w), 10, 10, color.RGBA{}, 0)
	if got := w.Stats(); got.LayerEffects != before.LayerEffects+1 || got.LayerTargetAllocations != before.LayerTargetAllocations {
		t.Fatalf("failed grow discarded a reusable target: before %+v, after %+v", before, got)
	}
}

func shaderLayerWindow(t *testing.T) *Window {
	t.Helper()
	w, err := NewWindow(128, 96)
	if err != nil {
		t.Skipf("headless windows not supported: %v", err)
	}
	t.Cleanup(w.Release)
	return w
}

func requireLayerEffects(t *testing.T, w *Window) bool {
	t.Helper()
	st := w.Stats()
	if st.LayerEffects != 0 {
		return true
	}
	if runtime.GOOS == "linux" || runtime.GOOS == "js" || w.ShaderErr() == nil {
		t.Fatalf("sampleable layer did not draw: %+v, %v", st, w.ShaderErr())
	}
	t.Logf("backend fell back: %v", w.ShaderErr())
	return false
}

func layerScreenshot(t *testing.T, w *Window) *image.RGBA {
	t.Helper()
	img := image.NewRGBA(image.Rectangle{Max: w.Size()})
	if err := w.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	return img
}

func layerPixel(t *testing.T, img *image.RGBA, x, y int, want color.RGBA, tolerance int) {
	t.Helper()
	got := img.RGBAAt(x, y)
	diff := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
	if max(diff(got.R, want.R), diff(got.G, want.G), diff(got.B, want.B), diff(got.A, want.A)) > tolerance {
		t.Errorf("pixel (%d,%d) = %v, want %v ±%d", x, y, got, want, tolerance)
	}
}

var errTestLayerAllocation = errors.New("test: layer target allocation failed")

type layerDeviceProbe struct {
	driver.Device
	target         driver.Texture
	ready          map[driver.Texture]bool
	badSample      bool
	failAllocation bool
}

func (d *layerDeviceProbe) NewTexture(format driver.TextureFormat, width, height int, min, mag driver.TextureFilter, bindings driver.BufferBinding) (driver.Texture, error) {
	layer := format == driver.TextureFormatSRGBA && min == driver.FilterLinear &&
		bindings == driver.BufferBindingTexture|driver.BufferBindingFramebuffer
	if layer && d.failAllocation {
		return nil, errTestLayerAllocation
	}
	tex, err := d.Device.NewTexture(format, width, height, min, mag, bindings)
	if layer && err == nil {
		d.ready[tex] = false
	}
	return tex, err
}

func (d *layerDeviceProbe) BeginRenderPass(tex driver.Texture, desc driver.LoadDesc) {
	d.target = tex
	if _, ok := d.ready[tex]; ok {
		d.ready[tex] = false
	}
	d.Device.BeginRenderPass(tex, desc)
}

func (d *layerDeviceProbe) EndRenderPass() {
	d.Device.EndRenderPass()
	d.target = nil
}

func (d *layerDeviceProbe) PrepareTexture(tex driver.Texture) {
	if _, ok := d.ready[tex]; ok {
		d.ready[tex] = d.target == nil
	}
	d.Device.PrepareTexture(tex)
}

func (d *layerDeviceProbe) BindTexture(unit int, tex driver.Texture) {
	if ready, ok := d.ready[tex]; ok && (!ready || tex == d.target) {
		d.badSample = true
	}
	d.Device.BindTexture(unit, tex)
}

func (*layerDeviceProbe) Release() {} // the original renderer owns the device

func observeLayerTargets(t *testing.T, w *Window) *layerDeviceProbe {
	t.Helper()
	probe := &layerDeviceProbe{Device: w.dev, ready: make(map[driver.Texture]bool)}
	original := w.gpu
	if err := contextDo(w.ctx, func() error {
		var err error
		w.gpu, err = gpu.NewWithDevice(probe)
		return err
	}); err != nil {
		w.gpu = original
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := contextDo(w.ctx, func() error {
			w.gpu.Release()
			w.gpu = original
			return nil
		}); err != nil {
			t.Error(err)
		}
	})
	return probe
}
