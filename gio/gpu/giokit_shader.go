// SPDX-License-Identifier: Unlicense OR MIT

package gpu

// giokit patch: paint.ShaderOp, custom fragment shaders. See
// docs/gio-patches.md and docs/shaders.md.
//
// A shader paint is drawn like a colour fill (one quad, or the cover
// pipeline under a clip path) through pipelines built per *paint.Shader on
// first use. Its parameters do not travel as uniforms: each paint appends a
// block to a per-frame RGBA32F texture (texel 0 its rectangle, then the
// app's vec4s), uploaded once before any render pass, and the draw passes
// the block's first texel through the vertex push constants. So any number
// of parameters work on every backend, and changing them per frame builds
// no path or pipeline.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/hhhapz/giokit/gio/gpu/internal/driver"
	"github.com/hhhapz/giokit/gio/internal/byteslice"
	"github.com/hhhapz/giokit/gio/internal/f32"
	"github.com/hhhapz/giokit/gio/internal/f32color"
	"github.com/hhhapz/giokit/gio/internal/ops"
	"github.com/hhhapz/giokit/gio/op/paint"
	"github.com/hhhapz/giokit/gio/shader"
	"github.com/hhhapz/giokit/gio/shader/giokit"
)

const (
	// shaderParamsWidth is the parameter texture's width in texels; the
	// fragment template (convertshaders' paintTemplate) hardcodes it.
	shaderParamsWidth = 1024
	// shaderParamsMaxRows bounds the texture height (32 MiB at most) and so
	// the parameters collected per frame: paints past it fall back to their
	// colour. 2048 is the smallest maximum texture size of OpenGL ES 3 and
	// WebGL 2; devices reporting less lower it further.
	shaderParamsMaxRows = 2048
)

// shaderBrush is the current paint.ShaderOp in a drawState.
type shaderBrush struct {
	shader   *paint.Shader
	fallback color.NRGBA
	// params indexes drawOps.shaders.scratch.
	start, end int
}

// shaderMaterial is a shader paint in a material.
type shaderMaterial struct {
	pipes    *shaderPipelines // resolved by prepareShaders
	shader   *paint.Shader
	fallback color.NRGBA
	base     int // first texel of the paint's block; -1 past shaderParamsMaxRows
}

// shaderOps is the frame's shader parameters.
type shaderOps struct {
	scratch []float32 // ShaderOp parameters as decoded
	texels  []float32 // the parameter texture, 4 floats per texel
}

func (s *shaderOps) reset() {
	s.scratch = s.scratch[:0]
	s.texels = s.texels[:0]
}

// decodeShaderOp reads a shader op and its inline parameters, and overlays
// them on the current shared block if the op has one.
func (d *drawOps) decodeShaderOp(r *ops.Reader, data []byte, refs []any) shaderBrush {
	start, end := d.decodeShaderParams(r, int(binary.LittleEndian.Uint32(data[5:])))
	if len(refs) == 2 {
		shared := *refs[1].(*[]float32)
		offset := int(binary.LittleEndian.Uint32(data[ops.TypeShaderLen:]))
		if len(shared) > paint.MaxShaderParams || offset > len(shared)-(end-start) {
			panic("gpu: SharedParams override out of bounds")
		}
		d.shaders.scratch = append(d.shaders.scratch, shared...)
		copy(d.shaders.scratch[end+offset:], d.shaders.scratch[start:end])
		start, end = end, len(d.shaders.scratch)
	}
	b := shaderBrush{
		shader:   refs[0].(*paint.Shader),
		fallback: color.NRGBA{R: data[1], G: data[2], B: data[3], A: data[4]},
		start:    start,
		end:      end,
	}
	return b
}

func (d *drawOps) decodeShaderParams(r *ops.Reader, n int) (start, end int) {
	start = len(d.shaders.scratch)
	bo := binary.LittleEndian
	for n > 0 {
		enc, ok := r.Decode()
		if !ok || ops.OpType(enc.Data[0]) != ops.TypeShaderData {
			panic("gpu: ShaderOp without its parameters")
		}
		k := min(n, ops.ShaderDataChunkFloats)
		for i := range k {
			d.shaders.scratch = append(d.shaders.scratch, math.Float32frombits(bo.Uint32(enc.Data[1+4*i:])))
		}
		n -= k
	}
	return start, len(d.shaders.scratch)
}

// shaderMaterial fills in the shader part of m, a paint of b over the
// pixel-aligned clip bounds within the innermost clip's bounds rect, and
// appends its parameter block.
func (d *drawOps) shaderMaterial(m *material, b shaderBrush, rect f32.Rectangle, clip image.Rectangle) {
	m.material = materialShader
	sz := rect.Size()
	if sz.X <= 0 || sz.Y <= 0 {
		sz = f32.Pt(1, 1)
	}
	cmin := f32.Pt(float32(clip.Min.X), float32(clip.Min.Y))
	csz := f32.Pt(float32(clip.Dx()), float32(clip.Dy()))
	m.uvTrans = f32.AffineId().
		Scale(f32.Point{}, f32.Pt(csz.X/sz.X, csz.Y/sz.Y)).
		Offset(f32.Pt((cmin.X-rect.Min.X)/sz.X, (cmin.Y-rect.Min.Y)/sz.Y))
	m.shader = shaderMaterial{shader: b.shader, fallback: b.fallback, base: d.shaderParamBlock(rect.Min, sz, b.start, b.end)}
}

func (d *drawOps) shaderParamBlock(origin, sz f32.Point, start, end int) int {
	t := d.shaders.texels
	base := len(t) / 4
	if n := 1 + (end-start+3)/4; base+n > shaderParamsMaxRows*shaderParamsWidth {
		return -1
	}
	t = append(t, origin.X, origin.Y, sz.X, sz.Y)
	t = append(t, d.shaders.scratch[start:end]...)
	for len(t)%4 != 0 {
		t = append(t, 0)
	}
	d.shaders.texels = t
	return base
}

// shaderPipelines are the pipelines of one paint.Shader: [fbo][cover].
type shaderPipelines struct {
	pipes [2][2]*pipeline
	err   error
}

// shaderUniforms is the block of shader/giokit/paint.vert.
type shaderUniforms struct {
	transform        [4]float32
	uvTransformR1    [4]float32 // w: drawing into an FBO
	uvTransformR2    [4]float32 // w: opacity
	uvCoverTransform [4]float32
	params           [4]float32 // x: first texel, y: 1/texture height
}

// shaderRenderer holds the GPU state of shader paints.
type shaderRenderer struct {
	vert     driver.VertexShader
	vertErr  error
	pipes    map[*paint.Shader]*shaderPipelines
	uniforms shaderUniforms
	params   driver.Texture
	paramsH  int
	// paramsErr is set when the device has no float textures: the first
	// allocation failed. Later failures (growth) are per frame.
	paramsErr error

	// For ReadStats and ShaderErr.
	builds    uint64 // pipeline sets built successfully
	fallbacks uint64 // shader paints drawn as their fallback colour
	err       error  // why the latest fallback happened
}

func (s *shaderRenderer) release() {
	for _, p := range s.pipes {
		p.release()
	}
	s.pipes = nil
	if s.vert != nil {
		s.vert.Release()
		s.vert = nil
	}
	if s.params != nil {
		s.params.Release()
		s.params = nil
	}
}

func (p *shaderPipelines) release() {
	for i := range p.pipes {
		for j, pp := range p.pipes[i] {
			if pp != nil {
				pp.Release()
				p.pipes[i][j] = nil
			}
		}
	}
}

// pipelinesFor returns the pipelines of sh, building them on first use. A
// failure is remembered: the shader's paints fall back from then on.
func (r *renderer) pipelinesFor(sh *paint.Shader) *shaderPipelines {
	s := &r.shaders
	if p, ok := s.pipes[sh]; ok {
		return p
	}
	if s.pipes == nil {
		s.pipes = make(map[*paint.Shader]*shaderPipelines)
	}
	p := new(shaderPipelines)
	s.pipes[sh] = p
	src := sh.Sources()
	if err := r.buildPipelines(p, src); err != nil {
		p.err = fmt.Errorf("gpu: shader %q: %w", src.Name, err)
		p.release()
		return p
	}
	s.builds++
	return p
}

func (r *renderer) buildPipelines(p *shaderPipelines, src paint.ShaderSources) error {
	s := &r.shaders
	if s.vert == nil && s.vertErr == nil {
		// A failed driver returns a nil pointer: keep it out of the interface,
		// or release's nil check would pass and call through it.
		if vert, err := r.ctx.NewVertexShader(giokit.Shader_paint_vert); err != nil {
			s.vertErr = err
		} else {
			s.vert = vert
		}
	}
	if s.vertErr != nil {
		return s.vertErr
	}
	for j, fsrc := range [2]shader.Sources{src.Blit, src.Cover} {
		fsh, err := r.ctx.NewFragmentShader(fsrc)
		if err != nil {
			return err
		}
		for i, format := range []driver.TextureFormat{driver.TextureFormatOutput, driver.TextureFormatSRGBA} {
			pipe, err := r.ctx.NewPipeline(driver.PipelineDesc{
				VertexShader:   s.vert,
				FragmentShader: fsh,
				BlendDesc: driver.BlendDesc{
					SrcFactor: driver.BlendFactorOne,
					DstFactor: driver.BlendFactorOneMinusSrcAlpha,
				},
				VertexLayout: driver.VertexLayout{
					Inputs: []driver.InputDesc{
						{Type: shader.DataTypeFloat, Size: 2, Offset: 0},
						{Type: shader.DataTypeFloat, Size: 2, Offset: 4 * 2},
					},
					Stride: 4 * 4,
				},
				PixelFormat: format,
				Topology:    driver.TopologyTriangleStrip,
			})
			if err != nil {
				fsh.Release()
				return err
			}
			p.pipes[i][j] = &pipeline{pipe, newUniformBuffer(r.ctx, byteslice.View(&s.uniforms))}
		}
		fsh.Release()
	}
	return nil
}

// prepareShaders resolves the pipelines of the frame's shader paints,
// turning those that cannot draw into fills of their fallback colour, and
// uploads the parameter texture. It runs before any render pass. Pipelines
// come first: a backend that cannot build them is never asked for the
// float texture, which some backends cannot make.
func (r *renderer) prepareShaders(d *drawOps) {
	imgs := d.imageOps
	s := &r.shaders
	drawn := r.prepareLayerEffects(d.layerQuads)
	for i := range imgs {
		m := &imgs[i].material
		if m.material != materialShader {
			continue
		}
		if m.shader.base < 0 {
			r.shaderFallback(m, errors.New("gpu: shader parameters exceed the frame's limit"))
			continue
		}
		p := r.pipelinesFor(m.shader.shader)
		if p.err != nil {
			r.shaderFallback(m, p.err)
			continue
		}
		m.shader.pipes = p
		drawn = true
	}
	if !drawn {
		return
	}
	texels := len(d.shaders.texels) / 4
	rows := (texels + shaderParamsWidth - 1) / shaderParamsWidth
	if err := r.ensureParams(rows); err != nil {
		for i := range imgs {
			if m := &imgs[i].material; m.material == materialShader {
				r.shaderFallback(m, err)
			}
		}
		for i := range d.layerQuads {
			if l := &d.layerQuads[i]; l.pipes != nil {
				r.layerEffectFallback(err)
				l.pipes = nil
			}
		}
		return
	}
	t := d.shaders.texels
	for len(t) < rows*shaderParamsWidth*4 {
		t = append(t, 0)
	}
	d.shaders.texels = t
	s.params.Upload(image.Point{}, image.Pt(shaderParamsWidth, rows), byteslice.Slice(t), 0)
	r.ctx.PrepareTexture(s.params)
}

// shaderFallback turns m into a fill of its fallback colour, recording why.
func (r *renderer) shaderFallback(m *material, err error) {
	m.material = materialColor
	m.color = f32color.LinearFromSRGB(m.shader.fallback)
	m.uvTrans = f32.AffineId()
	r.shaders.fallbacks++
	r.shaders.err = err
}

// ensureParams makes the parameter texture at least rows high. A device
// without float textures fails once and for all; a failed grow keeps the
// current texture, so later frames that fit it still draw.
func (r *renderer) ensureParams(rows int) error {
	s := &r.shaders
	if s.paramsErr != nil {
		return s.paramsErr
	}
	if s.params != nil && s.paramsH >= rows {
		return nil
	}
	maxRows := min(shaderParamsMaxRows, r.ctx.Caps().MaxTextureSize)
	if rows > maxRows {
		return fmt.Errorf("gpu: shader parameters need %d texture rows, the device has %d", rows, maxRows)
	}
	h := 1
	for h < rows {
		h *= 2
	}
	h = min(h, maxRows)
	t, err := r.ctx.NewTexture(driver.TextureFormatRGBA32F, shaderParamsWidth, h, driver.FilterNearest, driver.FilterNearest, driver.BufferBindingTexture)
	if err != nil {
		err = fmt.Errorf("gpu: shader parameter texture (%dx%d RGBA32F): %w", shaderParamsWidth, h, err)
		if s.params == nil {
			s.paramsErr = err
		}
		return err
	}
	if s.params != nil {
		s.params.Release()
	}
	s.params, s.paramsH = t, h
	return nil
}

// drawShader draws one shader paint; cover selects the clip-path variant,
// whose cover texture the caller has bound.
func (r *renderer) drawShader(m material, fbo, cover bool, scale, off, coverScale, coverOff f32.Point) {
	fboIdx, variant := 0, 0
	if fbo {
		fboIdx = 1
	}
	if cover {
		variant = 1
	}
	p := m.shader.pipes.pipes[fboIdx][variant]
	r.ctx.BindPipeline(p.pipeline)
	r.ctx.BindVertexBuffer(r.blitter.quadVerts, 0)
	r.ctx.BindTexture(0, r.shaders.params)
	u := &r.shaders.uniforms
	t1, t2, t3, t4, t5, t6 := m.uvTrans.Elems()
	var fb float32
	if fbo {
		fb = 1
	}
	u.transform = [4]float32{scale.X, scale.Y, off.X, off.Y}
	u.uvTransformR1 = [4]float32{t1, t2, t3, fb}
	u.uvTransformR2 = [4]float32{t4, t5, t6, m.opacity}
	u.uvCoverTransform = [4]float32{coverScale.X, coverScale.Y, coverOff.X, coverOff.Y}
	u.params = [4]float32{float32(m.shader.base), 1 / float32(r.shaders.paramsH), 0, 0}
	p.UploadUniforms(r.ctx)
	r.ctx.DrawArrays(0, 4)
}
