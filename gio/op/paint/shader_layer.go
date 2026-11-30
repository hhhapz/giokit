// SPDX-License-Identifier: Unlicense OR MIT

package paint

import (
	"encoding/binary"
	"image"
	"math"

	"github.com/hhhapz/giokit/gio/f32"
	"github.com/hhhapz/giokit/gio/internal/ops"
	"github.com/hhhapz/giokit/gio/op"
	"github.com/hhhapz/giokit/gio/shader"
)

// LayerShader is an immutable fragment shader for LayerEffect. Create it
// once and share it between windows. Each renderer caches its pipelines.
type LayerShader struct{ src shader.Sources }

// NewLayerShader uses a .layer.frag body compiled by convertshaders -paint.
// The shader borrows src's reflection slices for its lifetime.
func NewLayerShader(src shader.Sources) *LayerShader { return &LayerShader{src: src} }

// Sources returns the compiled fragment shader. Its reflection slices are read-only.
func (s *LayerShader) Sources() shader.Sources { return s.src }

// LayerEffect shades a layer quad. A nil Shader draws the source as-is.
// Params are copied into the ops and may contain up to MaxShaderParams floats.
type LayerEffect struct {
	Shader *LayerShader
	Params []float32
}

// LayerSource identifies a capture in the current frame's paint stream.
// The zero value is absent. Copying it does not retain pixels or GPU resources.
type LayerSource struct{ id *byte }

// ShaderLayer captures paints inside Bounds. Padding adds transparent pixels
// around the source and extends the self-composite by the same amount.
// Transform positions that composite. CaptureOnly omits the self-composite.
type ShaderLayer struct {
	Bounds      image.Rectangle
	Padding     int
	Transform   f32.Affine2D
	Effect      LayerEffect
	CaptureOnly bool
}

// ShaderLayerStack ends a shader layer and carries its source reference.
type ShaderLayerStack struct {
	stack  TransformLayerStack
	source LayerSource
}

// PushShaderLayer records a bounded paint capture. Register input and semantics
// separately. On an unsupported target or under a path clip, the paints draw
// directly under Transform. CaptureOnly layers are omitted in that case.
// An unavailable effect on a captured layer uses the plain composite.
func PushShaderLayer(o *op.Ops, layer ShaderLayer) ShaderLayerStack {
	if layer.Padding < 0 || layer.Padding > math.MaxInt32 {
		panic("paint: shader layer padding out of range")
	}
	n := layer.Effect.paramCount()
	source := LayerSource{id: new(byte)}
	id, macroID := ops.PushOp(&o.Internal, ops.OpacityStack)
	data := ops.Write2(&o.Internal, ops.TypePushShaderLayerLen, source, layer.Effect.Shader)
	data[0] = byte(ops.TypePushShaderLayer)
	encodeLayerGeometry(data, layer.Bounds, layer.Transform)
	extra := data[ops.TypePushTransformLayerLen:]
	binary.LittleEndian.PutUint32(extra, uint32(layer.Padding))
	extra[4] = 0
	if layer.CaptureOnly {
		extra[4] = 1
	}
	binary.LittleEndian.PutUint32(extra[5:], uint32(n))
	writeShaderParams(&o.Internal, layer.Effect.Params[:n])
	return ShaderLayerStack{stack: TransformLayerStack{ops: &o.Internal, id: id, macroID: macroID}, source: source}
}

// Source returns the capture reference. Consumers resolve it after Pop in
// execution order. Each replay publishes a fresh capture at Pop, replacing
// the previous replay for subsequent consumers in that frame.
func (s ShaderLayerStack) Source() LayerSource { return s.source }

// Pop ends the source paints and draws the composite unless CaptureOnly was set.
func (s ShaderLayerStack) Pop() { s.stack.Pop() }

// LayerOp draws a captured source across Bounds before applying Transform.
// It uses the latest completed capture of Source in the current frame. An
// absent source or an enclosing path clip skips the draw. If Effect is
// unavailable, it draws the source as-is. LayerOp does not change the brush.
type LayerOp struct {
	Source    LayerSource
	Bounds    image.Rectangle
	Transform f32.Affine2D
	Effect    LayerEffect
}

// Add records the composite and copies its effect parameters into o.
func (l LayerOp) Add(o *op.Ops) {
	n := l.Effect.paramCount()
	data := ops.Write2(&o.Internal, ops.TypeLayerLen, l.Source, l.Effect.Shader)
	data[0] = byte(ops.TypeLayer)
	encodeLayerGeometry(data, l.Bounds, l.Transform)
	binary.LittleEndian.PutUint32(data[ops.TypePushTransformLayerLen:], uint32(n))
	writeShaderParams(&o.Internal, l.Effect.Params[:n])
}

func (e LayerEffect) paramCount() int {
	if len(e.Params) > MaxShaderParams {
		panic("paint: LayerEffect with more than MaxShaderParams parameters")
	}
	if e.Shader == nil {
		return 0
	}
	return len(e.Params)
}
