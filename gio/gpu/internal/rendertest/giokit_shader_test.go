// SPDX-License-Identifier: Unlicense OR MIT

package rendertest

// giokit patch: paint.ShaderOp.

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/hhhapz/giokit/gio/gpu/headless"
	"github.com/hhhapz/giokit/gio/gpu/internal/rendertest/testshaders"
	"github.com/hhhapz/giokit/gio/op"
	"github.com/hhhapz/giokit/gio/op/clip"
	"github.com/hhhapz/giokit/gio/op/paint"
	"github.com/hhhapz/giokit/gio/shader"
)

var (
	solidShader   = paint.NewShader(testshaders.Shader_solid_frag)
	uvShader      = paint.NewShader(testshaders.Shader_uv_frag)
	checkerShader = paint.NewShader(testshaders.Shader_checker_frag)
	sumShader     = paint.NewShader(testshaders.Shader_sum_frag)
)

// shaderFrame draws f into a fresh 128x128 window and returns the pixels
// and the window, which the caller releases.
func shaderFrames(t *testing.T, frames int, f func(o *op.Ops, frame int)) (*image.RGBA, *headless.Window) {
	t.Helper()
	w := newWindow(t, 128, 128)
	ops := new(op.Ops)
	for i := range frames {
		ops.Reset()
		f(ops, i)
		if err := w.Frame(ops); err != nil {
			w.Release()
			t.Fatal(err)
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	if err := w.Screenshot(img); err != nil {
		w.Release()
		t.Fatal(err)
	}
	return img, w
}

func near(a, b color.RGBA, tol int) bool {
	d := func(x, y uint8) bool { v := int(x) - int(y); return v >= -tol && v <= tol }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && d(a.A, b.A)
}

func expectPixel(t *testing.T, img *image.RGBA, x, y int, want color.RGBA, tol int) {
	t.Helper()
	if got := img.RGBAAt(x, y); !near(got, want, tol) {
		t.Errorf("pixel (%d,%d) = %v, want %v", x, y, got, want)
	}
}

func TestShaderSolid(t *testing.T) {
	img, w := shaderFrames(t, 1, func(o *op.Ops, _ int) {
		paint.ColorOp{Color: color.NRGBA{A: 0xff}}.Add(o)
		paint.PaintOp{}.Add(o)
		defer clip.Rect(image.Rect(16, 16, 64, 64)).Push(o).Pop()
		paint.ShaderOp{Shader: solidShader, Params: []float32{0, 1, 0, 1}, Fallback: red}.Add(o)
		paint.PaintOp{}.Add(o)
	})
	defer w.Release()
	expectPixel(t, img, 40, 40, color.RGBA{G: 0xff, A: 0xff}, 0)
	expectPixel(t, img, 15, 15, color.RGBA{A: 0xff}, 0)
	expectPixel(t, img, 64, 64, color.RGBA{A: 0xff}, 0)
	expectPixel(t, img, 63, 63, color.RGBA{G: 0xff, A: 0xff}, 0)
	if s := w.Stats(); s.PathBuilds != 0 {
		t.Errorf("a shader paint under clip.Rect built %d paths", s.PathBuilds)
	}
}

// TestShaderUV checks uv spans the innermost clip, even where an outer clip
// or the viewport cuts the paint.
func TestShaderUV(t *testing.T) {
	img, w := shaderFrames(t, 1, func(o *op.Ops, _ int) {
		defer clip.Rect(image.Rect(0, 0, 96, 128)).Push(o).Pop()  // cuts the right quarter
		defer clip.Rect(image.Rect(0, 0, 128, 256)).Push(o).Pop() // the viewport cuts the bottom half
		paint.ShaderOp{Shader: uvShader}.Add(o)
		paint.PaintOp{}.Add(o)
	})
	defer w.Release()
	// uv is linear; the framebuffer sRGB. At pixel centre x+0.5 of 128,
	// red is the sRGB encoding of (x+0.5)/128.
	for _, x := range []int{0, 32, 64, 95} {
		px := img.RGBAAt(x, 0)
		want := srgb8((float32(x) + .5) / 128)
		if d := int(px.R) - int(want); d < -2 || d > 2 {
			t.Errorf("red at x=%d is %d, want %d", x, px.R, want)
		}
	}
	// y spans 256 px: the visible half reaches about uv.y = 0.5.
	if px, want := img.RGBAAt(0, 127), srgb8(127.5/256); int(px.G)-int(want) < -2 || int(px.G)-int(want) > 2 {
		t.Errorf("green at y=127 is %d, want %d", px.G, want)
	}
	expectPixel(t, img, 100, 10, color.RGBA{}, 0)
}

// srgb8 encodes linear v as an 8-bit sRGB value.
func srgb8(v float32) uint8 {
	c := float64(v)
	if c <= 0.0031308 {
		c *= 12.92
	} else {
		c = 1.055*math.Pow(c, 1/2.4) - 0.055
	}
	return uint8(c*255 + .5)
}

// TestShaderPixelSpace checks gk_origin and gk_size: two paints of one
// framebuffer-space checkerboard line up.
func TestShaderPixelSpace(t *testing.T) {
	img, w := shaderFrames(t, 1, func(o *op.Ops, _ int) {
		for _, r := range []image.Rectangle{image.Rect(0, 0, 40, 128), image.Rect(40, 0, 128, 128)} {
			c := clip.Rect(r).Push(o)
			paint.ShaderOp{Shader: checkerShader}.Add(o)
			paint.PaintOp{}.Add(o)
			c.Pop()
		}
	})
	defer w.Release()
	r, b := color.RGBA{R: 0xff, A: 0xff}, color.RGBA{B: 0xff, A: 0xff}
	for _, c := range []struct {
		x, y int
		want color.RGBA
	}{{0, 0, r}, {16, 0, b}, {31, 0, b}, {32, 0, r}, {39, 0, r}, {40, 0, r}, {48, 0, b}, {40, 16, b}, {127, 127, r}} {
		expectPixel(t, img, c.x, c.y, c.want, 0)
	}
}

// TestShaderManyParams uses 256 parameters (five op chunks) and many
// paints with different parameters in one frame.
func TestShaderManyParams(t *testing.T) {
	params := make([]float32, 256)
	for i := range 64 {
		params[4*i+0] = 1 // mean 1
		params[4*i+1] = float32(i % 2)
		params[4*i+2] = 0
	}
	img, w := shaderFrames(t, 1, func(o *op.Ops, _ int) {
		for i := range 8 {
			c := clip.Rect(image.Rect(i*16, 0, i*16+16, 16)).Push(o)
			params[2] = float32(i) * 64 / 7 // mean of blue: i/7
			paint.ShaderOp{Shader: sumShader, Params: params}.Add(o)
			paint.PaintOp{}.Add(o)
			c.Pop()
		}
	})
	defer w.Release()
	for i := range 8 {
		px := img.RGBAAt(i*16+8, 8)
		if px.R != 0xff || px.G != srgb8(.5) {
			t.Errorf("paint %d: %v, want red 255 and green %d", i, px, srgb8(.5))
		}
		if want := srgb8(float32(i) / 7); int(px.B)-int(want) < -1 || int(px.B)-int(want) > 1 {
			t.Errorf("paint %d: blue %d, want %d", i, px.B, want)
		}
	}
}

// TestShaderCover draws under a clip path, through the cover variant.
func TestShaderCover(t *testing.T) {
	img, w := shaderFrames(t, 1, func(o *op.Ops, _ int) {
		defer clip.Ellipse(image.Rect(0, 0, 128, 128)).Push(o).Pop()
		paint.ShaderOp{Shader: solidShader, Params: []float32{0, 0, 1, 1}}.Add(o)
		paint.PaintOp{}.Add(o)
	})
	defer w.Release()
	expectPixel(t, img, 64, 64, color.RGBA{B: 0xff, A: 0xff}, 0)
	expectPixel(t, img, 2, 2, color.RGBA{}, 0)
}

// TestShaderInLayer draws into an opacity layer's SRGBA framebuffer.
func TestShaderInLayer(t *testing.T) {
	img, w := shaderFrames(t, 1, func(o *op.Ops, _ int) {
		paint.ColorOp{Color: color.NRGBA{A: 0xff}}.Add(o)
		paint.PaintOp{}.Add(o)
		defer paint.PushOpacity(o, .5).Pop()
		defer clip.Rect(image.Rect(0, 0, 64, 64)).Push(o).Pop()
		paint.ShaderOp{Shader: solidShader, Params: []float32{1, 1, 1, 1}}.Add(o)
		paint.PaintOp{}.Add(o)
	})
	defer w.Release()
	want := srgb8(.5)
	expectPixel(t, img, 10, 10, color.RGBA{R: want, G: want, B: want, A: 0xff}, 2)
}

// TestShaderFallback paints the fallback colour where the shader has no
// variant for the backend, and for a nil Shader.
func TestShaderFallback(t *testing.T) {
	broken := paint.NewShader(paint.ShaderSources{Name: "empty.frag", Blit: shader.Sources{Name: "empty.frag"}, Cover: shader.Sources{Name: "empty.frag"}})
	img, w := shaderFrames(t, 2, func(o *op.Ops, _ int) {
		c := clip.Rect(image.Rect(0, 0, 64, 128)).Push(o)
		paint.ShaderOp{Shader: broken, Fallback: color.NRGBA{R: 0xff, A: 0xff}}.Add(o)
		paint.PaintOp{}.Add(o)
		c.Pop()
		c = clip.Rect(image.Rect(64, 0, 128, 128)).Push(o)
		paint.ShaderOp{Fallback: color.NRGBA{G: 0xff, A: 0xff}}.Add(o)
		paint.PaintOp{}.Add(o)
		c.Pop()
	})
	defer w.Release()
	expectPixel(t, img, 10, 10, color.RGBA{R: 0xff, A: 0xff}, 0)
	expectPixel(t, img, 100, 10, color.RGBA{G: 0xff, A: 0xff}, 0)
}

// TestShaderAnimate changes parameters every frame across many paints:
// no paths and only one pipeline set get built.
func TestShaderAnimate(t *testing.T) {
	params := make([]float32, 4)
	img, w := shaderFrames(t, 30, func(o *op.Ops, frame int) {
		for i := range 200 {
			x, y := (i%20)*6, (i/20)*6
			c := clip.Rect(image.Rect(x, y, x+6, y+6)).Push(o)
			v := float32(frame) / 29
			params[0], params[1], params[2], params[3] = v, 0, 1-v, 1
			paint.ShaderOp{Shader: solidShader, Params: params}.Add(o)
			paint.PaintOp{}.Add(o)
			c.Pop()
		}
	})
	defer w.Release()
	s := w.Stats()
	if s.PathBuilds != 0 {
		t.Errorf("built %d paths", s.PathBuilds)
	}
	if s.ShaderPipelines != 1 {
		t.Errorf("built %d shader pipeline sets, want 1", s.ShaderPipelines)
	}
	expectPixel(t, img, 3, 3, color.RGBA{R: 0xff, A: 0xff}, 0)
}

// TestShaderAllocs checks that recording a ShaderOp allocates nothing once
// the ops buffer has grown.
func TestShaderAllocs(t *testing.T) {
	ops := new(op.Ops)
	params := make([]float32, 100)
	record := func() {
		ops.Reset()
		for range 200 {
			paint.ShaderOp{Shader: solidShader, Params: params}.Add(ops)
			paint.PaintOp{}.Add(ops)
		}
	}
	record()
	if n := testing.AllocsPerRun(10, record); n != 0 {
		t.Errorf("recording 200 shader paints allocated %v times", n)
	}
}
