// SPDX-License-Identifier: Unlicense OR MIT

package gpu

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/hhhapz/giokit/gio/gpu/internal/driver"
	"github.com/hhhapz/giokit/gio/internal/byteslice"
	"github.com/hhhapz/giokit/gio/internal/f32"
	"github.com/hhhapz/giokit/gio/internal/ops"
	"github.com/hhhapz/giokit/gio/layout"
	"github.com/hhhapz/giokit/gio/op/paint"
	"github.com/hhhapz/giokit/gio/shader"
	"github.com/hhhapz/giokit/gio/shader/giokit"
)

// layerScope saves the geometry state on entering a transformed paint layer.
// An index of -1 means no target is allocated for the subtree.
type layerScope struct {
	index    int
	t        f32.Affine2D
	path     *pathOp
	viewport f32.Rectangle
	source   paint.LayerSource
	capture  bool
}

type layerQuad struct {
	bounds    image.Rectangle
	transform f32.Affine2D
	clip      image.Rectangle
	source    int // index of the captured paintLayer
	self      bool
	shader    *paint.LayerShader
	base      int // index of the effect's parameter block
	pipes     *layerPipelines
}

type layerPipelines struct {
	pipes [2]*pipeline // output, then offscreen
	err   error
}

type layerRenderer struct {
	vert            driver.VertexShader
	tried           bool
	plain           layerPipelines
	effectPipelines map[*paint.LayerShader]*layerPipelines
	uniforms        struct {
		x, y, sourceRect, clipRect, sourceInfo, params [4]float32
	}
	repaints, composites, fallbacks, targets uint64
	captures, effectDraws, effectFallbacks   uint64
}

var (
	errLayerSource = errors.New("gpu: layer source unavailable in this frame")
	errLayerClip   = errors.New("gpu: layer composite under a path clip")
	errLayerTarget = errors.New("gpu: shader layer capture unavailable")
	errLayerParams = errors.New("gpu: layer effect parameters exceed the frame's limit")
)

func decodeLayerGeometry(data []byte) (image.Rectangle, f32.Affine2D) {
	bo := binary.LittleEndian
	var bounds [4]int
	for i := range bounds {
		bounds[i] = int(int32(bo.Uint32(data[1+4*i:])))
	}
	var t [6]float32
	for i := range t {
		t[i] = math.Float32frombits(bo.Uint32(data[17+4*i:]))
	}
	return image.Rectangle{Min: image.Pt(bounds[0], bounds[1]), Max: image.Pt(bounds[2], bounds[3])}, f32.NewAffine2D(t[0], t[1], t[2], t[3], t[4], t[5])
}

func (r *renderer) affineLayers() bool {
	l := &r.affine
	if !l.tried {
		l.tried = true
		// A failed driver returns a nil pointer: keep it out of the interface,
		// or release's nil check would pass and call through it.
		vert, err := r.ctx.NewVertexShader(giokit.Shader_layer_vert)
		l.plain.err = err
		if err == nil {
			l.vert = vert
		}
		if l.plain.err == nil {
			l.plain.err = r.buildLayerPipelines(&l.plain, giokit.Shader_layer_frag)
		}
	}
	return l.plain.err == nil
}

func (r *renderer) buildLayerPipelines(p *layerPipelines, src shader.Sources) error {
	l := &r.affine
	fs, err := r.ctx.NewFragmentShader(src)
	if err != nil {
		return err
	}
	defer fs.Release()
	for i, format := range [...]driver.TextureFormat{driver.TextureFormatOutput, driver.TextureFormatSRGBA} {
		pipe, err := r.ctx.NewPipeline(driver.PipelineDesc{
			VertexShader: l.vert, FragmentShader: fs,
			VertexLayout: driver.VertexLayout{
				Inputs: []driver.InputDesc{
					{Type: shader.DataTypeFloat, Size: 2},
					{Type: shader.DataTypeFloat, Size: 2, Offset: 8},
				},
				Stride: 16,
			},
			BlendDesc: driver.BlendDesc{
				SrcFactor: driver.BlendFactorOne,
				DstFactor: driver.BlendFactorOneMinusSrcAlpha,
			},
			PixelFormat: format,
			Topology:    driver.TopologyTriangleStrip,
		})
		if err != nil {
			p.release()
			return err
		}
		p.pipes[i] = &pipeline{pipe, newUniformBuffer(r.ctx, byteslice.View(&l.uniforms))}
	}
	return nil
}

func (p *layerPipelines) release() {
	for _, pipe := range p.pipes {
		if pipe != nil {
			pipe.Release()
		}
	}
	p.pipes = [2]*pipeline{}
}

func (l *layerRenderer) release() {
	l.plain.release()
	for _, p := range l.effectPipelines {
		p.release()
	}
	if l.vert != nil {
		l.vert.Release()
	}
}

func (r *renderer) beginTransformLayer(d *drawOps, state *drawState, viewport f32.Rectangle, enc ops.EncodedOp, reader *ops.Reader) (layerScope, f32.Rectangle) {
	bounds, transform := decodeLayerGeometry(enc.Data)
	s := layerScope{index: -1, t: state.t, path: state.cpath, viewport: viewport}
	var effect *paint.LayerShader
	var start, end, padding int
	var captureOnly bool
	if ops.OpType(enc.Data[0]) == ops.TypePushShaderLayer {
		extra := enc.Data[ops.TypePushTransformLayerLen:]
		s.source, s.capture = enc.Refs[0].(paint.LayerSource), true
		effect = enc.Refs[1].(*paint.LayerShader)
		padding, captureOnly = int(binary.LittleEndian.Uint32(extra)), extra[4] != 0
		start, end = d.decodeShaderParams(reader, int(binary.LittleEndian.Uint32(extra[5:])))
	}
	if bounds.Empty() || viewport.Empty() {
		return s, f32.Rectangle{}
	}

	composite := state.t.Mul(transform)
	// The two transparent guard texels keep both bilinear taps inside the region.
	margin := int64(padding) + 2
	maxSize := r.layers.maxDims
	fits := int64(bounds.Max.X)-int64(bounds.Min.X)+2*margin <= int64(maxSize.X) &&
		int64(bounds.Max.Y)-int64(bounds.Min.Y)+2*margin <= int64(maxSize.Y) &&
		int64(bounds.Min.X)-margin >= math.MinInt32 && int64(bounds.Min.Y)-margin >= math.MinInt32 &&
		int64(bounds.Max.X)+margin <= math.MaxInt32 && int64(bounds.Max.Y)+margin <= math.MaxInt32
	err := d.layerTargetErr
	if err == nil {
		switch {
		case !fits:
			err = errLayerTarget
		case state.cpath != nil && !state.cpath.rect:
			err = errLayerClip
		case !r.affineLayers():
			err = r.affine.plain.err
		}
	}
	if err != nil {
		d.layerFallbacks++
		if effect != nil && !captureOnly {
			d.layerEffectFallback(err)
		}
		if captureOnly {
			return s, f32.Rectangle{}
		}
		state.t = composite
		t, off := transformOffset(composite)
		verts, rect, _ := d.boundsForTransformedRect(f32.FRect(bounds), t, false)
		d.addClipPath(state, verts, opKey{Key: enc.Key}.SetTransform(t), rect, off)
		return s, viewport
	}

	allocated := bounds.Inset(-int(margin))
	d.hasAffineLayers = true
	s.index = len(d.layers)
	d.layers = append(d.layers, paintLayer{
		parent: d.activeLayer(), opStart: len(d.imageOps),
		clip: allocated, content: bounds, transformed: true, capture: s.capture,
	})
	if captureOnly {
		d.imageOps = append(d.imageOps, imageOp{})
	} else {
		q := layerQuad{
			bounds: bounds.Inset(-padding), transform: composite, clip: layerClip(*state, viewport),
			source: s.index, self: true,
		}
		d.appendLayerQuad(q, allocated.Inset(1), effect, start, end)
	}
	d.activeLayers = append(d.activeLayers, s.index)
	state.t, state.cpath = f32.AffineId(), nil
	return s, f32.FRect(bounds)
}

func (d *drawOps) endTransformLayer(state *drawState, s layerScope) {
	state.t, state.cpath = s.t, s.path
	if s.index >= 0 {
		d.endPaintLayer(s.index)
	}
	if s.capture {
		if d.layerSources == nil {
			d.layerSources = make(map[paint.LayerSource]int)
		}
		// A failed replay also supersedes the last completed instance.
		d.layerSources[s.source] = s.index
	}
}

func (d *drawOps) activeLayer() int {
	if n := len(d.activeLayers); n > 0 {
		return d.activeLayers[n-1]
	}
	return -1
}

func (d *drawOps) endPaintLayer(idx int) {
	l := &d.layers[idx]
	l.opEnd = len(d.imageOps)
	d.activeLayers = d.activeLayers[:len(d.activeLayers)-1]
	visible := !l.clip.Empty()
	if l.transformed {
		img := &d.imageOps[l.opStart]
		img.layerOps = l.opEnd - l.opStart - 1
		visible = !img.clip.Empty()
	}
	if l.parent >= 0 && visible {
		parent := &d.layers[l.parent]
		parent.pass = max(parent.pass, l.pass+1)
		if !l.transformed && !parent.transformed {
			parent.clip = parent.clip.Union(l.clip)
		}
	}
}

func (d *drawOps) addImageOp(img imageOp) {
	if idx := d.activeLayer(); idx >= 0 && !d.layers[idx].transformed {
		l := &d.layers[idx]
		l.clip = l.clip.Union(img.clip)
	}
	d.imageOps = append(d.imageOps, img)
}

func layerClip(state drawState, viewport f32.Rectangle) image.Rectangle {
	if state.cpath != nil {
		viewport = viewport.Intersect(state.cpath.intersect)
	}
	return viewport.Round()
}

func (d *drawOps) addLayerQuad(state drawState, viewport f32.Rectangle, enc ops.EncodedOp, reader *ops.Reader) {
	extra := enc.Data[ops.TypePushTransformLayerLen:]
	start, end := d.decodeShaderParams(reader, int(binary.LittleEndian.Uint32(extra)))
	bounds, transform := decodeLayerGeometry(enc.Data)
	q := layerQuad{bounds: bounds, transform: state.t.Mul(transform), clip: layerClip(state, viewport)}
	if bounds.Empty() || q.outputBounds(bounds).Empty() {
		return
	}
	if state.cpath != nil && !state.cpath.rect {
		d.layerEffectFallback(errLayerClip)
		return
	}
	source, ok := d.layerSources[enc.Refs[0].(paint.LayerSource)]
	if !ok || source < 0 {
		d.layerEffectFallback(errLayerSource)
		return
	}
	q.source = source
	if idx := d.activeLayer(); idx >= 0 {
		l := &d.layers[idx]
		l.pass = max(l.pass, d.layers[source].pass+1)
	}
	d.appendLayerQuad(q, bounds, enc.Refs[1].(*paint.LayerShader), start, end)
}

func (d *drawOps) appendLayerQuad(q layerQuad, extent image.Rectangle, effect *paint.LayerShader, start, end int) {
	visible := q.outputBounds(extent)
	if !visible.Empty() && effect != nil {
		q.shader = effect
		q.base = d.shaderParamBlock(layout.FPt(q.bounds.Min), layout.FPt(q.bounds.Size()), start, end)
	}
	d.layerQuads = append(d.layerQuads, q)
	d.addImageOp(imageOp{clip: visible, layerQuad: len(d.layerQuads)})
}

func (q layerQuad) outputBounds(bounds image.Rectangle) image.Rectangle {
	r := f32.FRect(bounds)
	t := q.transform
	p := t.Transform(r.Min)
	out := f32.Rectangle{Min: p, Max: p}
	for _, corner := range [...]f32.Point{r.Max, f32.Pt(r.Min.X, r.Max.Y), f32.Pt(r.Max.X, r.Min.Y)} {
		p := t.Transform(corner)
		out.Min.X, out.Min.Y = min(out.Min.X, p.X), min(out.Min.Y, p.Y)
		out.Max.X, out.Max.Y = max(out.Max.X, p.X), max(out.Max.Y, p.Y)
	}
	return out.Round().Intersect(q.clip)
}

func (d *drawOps) layerEffectFallback(err error) {
	d.layerEffectFallbacks++
	d.layerEffectErr = err
}

func (r *renderer) layerEffectFallback(err error) {
	r.affine.effectFallbacks++
	r.shaders.err = err
}

func (r *renderer) prepareLayerEffects(quads []layerQuad) (drawn bool) {
	l := &r.affine
	for i := range quads {
		q := &quads[i]
		if q.shader == nil {
			continue
		}
		if q.base < 0 {
			r.layerEffectFallback(errLayerParams)
			continue
		}
		p := l.effectPipelines[q.shader]
		if p == nil {
			if l.effectPipelines == nil {
				l.effectPipelines = make(map[*paint.LayerShader]*layerPipelines)
			}
			p = new(layerPipelines)
			src := q.shader.Sources()
			if err := r.buildLayerPipelines(p, src); err != nil {
				p.err = fmt.Errorf("gpu: layer shader %q: %w", src.Name, err)
			}
			l.effectPipelines[q.shader] = p
		}
		if p.err != nil {
			r.layerEffectFallback(p.err)
			continue
		}
		q.pipes, drawn = p, true
	}
	return drawn
}

func (r *renderer) drawLayerQuad(d *drawOps, q *layerQuad, isFBO bool, opOff, viewport image.Point) {
	l := &r.affine
	src := &d.layers[q.source]
	target := r.layerFBOs.fbos[src.place.Idx]
	bounds, sample := q.bounds, src.content
	pipes := q.pipes
	if pipes == nil {
		pipes = &l.plain
		if q.self {
			bounds = src.clip.Inset(1)
			sample = bounds
		}
	}
	w, h := float32(viewport.X), float32(viewport.Y)
	half := layout.FPt(bounds.Size()).Mul(.5)
	center := layout.FPt(bounds.Min).Add(half)
	tr := f32.AffineId().Scale(f32.Point{}, half).Offset(center)
	tr = q.transform.Mul(tr).Offset(layout.FPt(opOff))
	tr = tr.Scale(f32.Point{}, f32.Pt(2/w, 2/h)).Offset(f32.Pt(-1, -1))
	a, b, c, e, f, g := tr.Elems()
	u := &l.uniforms
	u.x, u.y = [4]float32{a, b, c, 0}, [4]float32{e, f, g, 0}
	p := pipes.pipes[0]
	if isFBO {
		p = pipes.pipes[1]
		u.x[3] = 1
	}
	scale, offset := texSpaceTransform(f32.FRect(sample.Add(src.place.Pos.Sub(src.clip.Min))), target.size)
	u.sourceRect = [4]float32{scale.X, scale.Y, offset.X, offset.Y}
	clip := q.clip.Add(opOff)
	u.clipRect = [4]float32{2*float32(clip.Min.X)/w - 1, 2*float32(clip.Min.Y)/h - 1, 2*float32(clip.Max.X)/w - 1, 2*float32(clip.Max.Y)/h - 1}
	r.ctx.BindPipeline(p.pipeline)
	r.ctx.BindVertexBuffer(r.blitter.quadVerts, 0)
	r.ctx.BindTexture(0, target.tex)
	if q.pipes != nil {
		u.sourceInfo = [4]float32{float32(src.content.Dx()), float32(src.content.Dy()), float32(src.content.Min.X - src.clip.Min.X), 0}
		u.params = [4]float32{float32(q.base), 1 / float32(r.shaders.paramsH), 0, 0}
		r.ctx.BindTexture(1, r.shaders.params)
		l.effectDraws++
	}
	p.UploadUniforms(r.ctx)
	r.ctx.DrawArrays(0, 4)
	l.composites++
}
