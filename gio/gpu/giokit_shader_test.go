// SPDX-License-Identifier: Unlicense OR MIT

package gpu

// giokit patch: paint.ShaderOp failure paths, on fake devices.

import (
	"errors"
	"fmt"
	"image/color"
	"os"
	"strings"
	"testing"

	"github.com/hhhapz/giokit/gio/gpu/internal/driver"
	"github.com/hhhapz/giokit/gio/op/paint"
	"github.com/hhhapz/giokit/gio/shader"
)

// paramsDevice allocates parameter textures up to maxH rows and fails
// beyond. Calling any other Device method panics.
type paramsDevice struct {
	driver.Device
	maxH  int
	calls int
}

func (d *paramsDevice) NewTexture(_ driver.TextureFormat, _, h int, _, _ driver.TextureFilter, _ driver.BufferBinding) (driver.Texture, error) {
	d.calls++
	if h > d.maxH {
		return nil, errors.New("out of memory")
	}
	return new(fakeTexture), nil
}

func (d *paramsDevice) Caps() driver.Caps { return driver.Caps{MaxTextureSize: 1 << 14} }

// fakeTexture records its release. Calling any other Texture method panics.
type fakeTexture struct {
	driver.Texture
	released bool
}

func (t *fakeTexture) Release() { t.released = true }

// TestShaderParamsGrowthFailure: a failed grow keeps the texture it had, so
// later frames that fit still draw (audit F4).
func TestShaderParamsGrowthFailure(t *testing.T) {
	d := &paramsDevice{maxH: 1}
	r := &renderer{ctx: d}
	if err := r.ensureParams(1); err != nil {
		t.Fatal(err)
	}
	old := r.shaders.params.(*fakeTexture)
	if r.ensureParams(2) == nil {
		t.Fatal("growth beyond the device succeeded")
	}
	if old.released {
		t.Fatal("a failed grow released the texture in use")
	}
	if err := r.ensureParams(1); err != nil {
		t.Fatalf("a failed grow disabled shader paints that fit: %v", err)
	}
}

// TestShaderParamsUnsupported: a device without float textures is asked
// once, then shader paints fall back without further allocation attempts.
func TestShaderParamsUnsupported(t *testing.T) {
	d := &paramsDevice{maxH: 0}
	r := &renderer{ctx: d}
	for range 3 {
		if r.ensureParams(1) == nil {
			t.Fatal("allocation succeeded on a device without float textures")
		}
	}
	if d.calls != 1 {
		t.Errorf("asked for an unsupported texture %d times, want 1", d.calls)
	}
}

// noShadersDevice cannot build the paint vertex shader, like a backend whose
// shaders were not generated, and panics when asked for any texture, like
// Metal did for RGBA32F (audit F1).
type noShadersDevice struct {
	driver.Device
}

func (noShadersDevice) NewVertexShader(src shader.Sources) (driver.VertexShader, error) {
	return nil, errors.New("no variant")
}

func (noShadersDevice) NewTexture(driver.TextureFormat, int, int, driver.TextureFilter, driver.TextureFilter, driver.BufferBinding) (driver.Texture, error) {
	panic("parameter texture requested on a device that cannot draw shaders")
}

func (noShadersDevice) Caps() driver.Caps { return driver.Caps{MaxTextureSize: 1 << 14} }

// TestShaderFallbackBeforeTextures: paints fall back to their colour, and the
// renderer never touches the parameter texture, when no pipeline builds.
func TestShaderFallbackBeforeTextures(t *testing.T) {
	r := &renderer{ctx: noShadersDevice{}}
	sh := paint.NewShader(paint.ShaderSources{Name: "x.frag"})
	var d drawOps
	d.shaders.texels = make([]float32, 8)
	d.imageOps = []imageOp{{material: material{
		material: materialShader,
		shader:   shaderMaterial{shader: sh, fallback: color.NRGBA{R: 0xff, A: 0xff}},
	}}}
	r.prepareShaders(&d)
	m := d.imageOps[0].material
	if m.material != materialColor || m.color.R != 1 || m.color.A != 1 {
		t.Errorf("paint did not fall back to its colour: %+v", m)
	}
	if r.shaders.fallbacks != 1 || r.shaders.err == nil {
		t.Errorf("fallbacks = %d, err = %v; want 1 and the vertex shader error", r.shaders.fallbacks, r.shaders.err)
	}
}

// TestShaderParamsWidth: the fragment template and the renderer agree on the
// parameter texture's width.
func TestShaderParamsWidth(t *testing.T) {
	src, err := os.ReadFile("../shader/cmd/convertshaders/giokit_paint.go")
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("const float gk_paramsWidth = %d.0;", shaderParamsWidth)
	if !strings.Contains(string(src), want) {
		t.Errorf("convertshaders' paint template does not declare %q", want)
	}
}
