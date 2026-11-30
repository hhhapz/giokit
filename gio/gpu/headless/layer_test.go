// SPDX-License-Identifier: Unlicense OR MIT

package headless

import (
	"image"
	"image/color"
	"math"
	"runtime"
	"testing"

	"github.com/hhhapz/giokit/gio/f32"
	"github.com/hhhapz/giokit/gio/op"
	"github.com/hhhapz/giokit/gio/op/clip"
	"github.com/hhhapz/giokit/gio/op/paint"
)

func TestTransformLayer(t *testing.T) {
	w, err := NewWindow(160, 120)
	if err != nil {
		t.Skipf("headless windows not supported: %v", err)
	}
	defer w.Release()
	img := image.NewRGBA(image.Rect(0, 0, 160, 120))
	blue := color.NRGBA{B: 255, A: 255}
	red := color.NRGBA{R: 255, A: 255}
	green := color.NRGBA{G: 255, A: 255}
	var ops op.Ops
	draw := func(angle float32) {
		t.Helper()
		ops.Reset()
		paint.Fill(&ops, blue)
		cl := clip.Rect(image.Rect(40, 40, 80, 70)).Push(&ops)
		transform := f32.AffineId().Rotate(f32.Pt(60, 60), angle)
		layer := paint.PushTransformLayer(&ops, image.Rect(40, 40, 80, 80), transform)
		paint.FillShape(&ops, red, clip.Rect(image.Rect(42, 42, 60, 60)).Op())
		// Model the board's clear callout, which uses a nested opacity layer.
		fade := paint.PushOpacity(&ops, .5)
		paint.FillShape(&ops, green, clip.Rect(image.Rect(60, 42, 78, 60)).Op())
		fade.Pop()
		layer.Pop()
		cl.Pop()
		// A separately transformed hit area has a clip but no paint.
		hit := op.Affine(transform).Push(&ops)
		clip.Rect(image.Rect(40, 40, 80, 80)).Push(&ops).Pop()
		hit.Pop()
		if err := w.Frame(&ops); err != nil {
			t.Fatal(err)
		}
	}
	draw(math.Pi / 2)
	before := w.Stats()
	if err := w.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	if got := img.RGBAAt(70, 50); got != (color.RGBA{R: 255, A: 255}) {
		t.Errorf("rotated red rectangle = %v", got)
	}
	if got := img.RGBAAt(70, 74); got != (color.RGBA{B: 255, A: 255}) {
		t.Errorf("outside parent clip = %v", got)
	}
	if got := img.RGBAAt(50, 50); got != (color.RGBA{B: 255, A: 255}) {
		t.Errorf("transparent corner = %v", got)
	}
	if got := img.RGBAAt(70, 64); got.G < 180 || got.G > 195 || got.B < 180 || got.B > 195 || got.A != 255 {
		t.Errorf("nested opacity over blue = %v", got)
	}
	if before.LayerFallbacks > 0 {
		if runtime.GOOS == "linux" {
			t.Fatalf("unexpected layer fallback: %+v", before)
		}
		t.Log("tested direct fallback")
		return
	}
	const frames = 1000
	for i := range frames {
		draw(float32(i) / 20)
	}
	after := w.Stats()
	if after.PathBuilds != before.PathBuilds || after.LayerTargetAllocations != before.LayerTargetAllocations {
		t.Errorf("transform rebuilt geometry or a render target: before %+v, after %+v", before, after)
	}
	if after.LayerComposites-before.LayerComposites != frames || after.LayerRepaints-before.LayerRepaints != frames {
		t.Errorf("expected one composite and repaint per frame: before %+v, after %+v", before, after)
	}
}

func TestTransformLayerPathClip(t *testing.T) {
	w, err := NewWindow(120, 120)
	if err != nil {
		t.Skipf("headless windows not supported: %v", err)
	}
	defer w.Release()
	var ops op.Ops
	cl := clip.UniformRRect(image.Rect(30, 30, 90, 90), 20).Push(&ops)
	layer := paint.PushTransformLayer(&ops, image.Rect(10, 10, 110, 110), f32.AffineId().Rotate(f32.Pt(60, 60), .3))
	paint.Fill(&ops, color.NRGBA{R: 255, A: 255})
	layer.Pop()
	cl.Pop()
	if err := w.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	if stats := w.Stats(); stats.LayerFallbacks != 1 || stats.LayerComposites != 0 {
		t.Fatalf("expected direct rendering under a path clip: %+v", stats)
	}
	img := image.NewRGBA(image.Rect(0, 0, 120, 120))
	if err := w.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	if got := img.RGBAAt(60, 60); got != (color.RGBA{R: 255, A: 255}) {
		t.Errorf("center of rounded clip = %v", got)
	}
	if got := img.RGBAAt(31, 31); got != (color.RGBA{}) {
		t.Errorf("outside rounded clip = %v", got)
	}
}
