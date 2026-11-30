// SPDX-License-Identifier: Unlicense OR MIT

package paint

import (
	"encoding/binary"
	"image"
	"math"

	"github.com/hhhapz/giokit/gio/f32"
	"github.com/hhhapz/giokit/gio/internal/ops"
	"github.com/hhhapz/giokit/gio/op"
)

// TransformLayerStack ends a layer opened by [PushTransformLayer].
type TransformLayerStack struct {
	ops     *ops.Ops
	id      ops.StackID
	macroID uint32
}

// PushTransformLayer draws into a transparent layer in the coordinate system
// of bounds, then applies transform to the result. The enclosing transform
// and clip apply to the composite. Layer contents repaint each frame, with
// shader coordinates measured before composition.
//
// This affects paints only. Register input separately under the same
// transform if it should follow the paint. On a backend without affine layer
// support, under a path clip, or when the bounds exceed the maximum target
// size, paints are transformed directly.
func PushTransformLayer(o *op.Ops, bounds image.Rectangle, transform f32.Affine2D) TransformLayerStack {
	id, macroID := ops.PushOp(&o.Internal, ops.OpacityStack)
	data := ops.Write(&o.Internal, ops.TypePushTransformLayerLen)
	data[0] = byte(ops.TypePushTransformLayer)
	encodeLayerGeometry(data, bounds, transform)
	return TransformLayerStack{ops: &o.Internal, id: id, macroID: macroID}
}

func encodeLayerGeometry(data []byte, bounds image.Rectangle, transform f32.Affine2D) {
	bo := binary.LittleEndian
	for i, v := range [...]int{bounds.Min.X, bounds.Min.Y, bounds.Max.X, bounds.Max.Y} {
		bo.PutUint32(data[1+4*i:], uint32(v))
	}
	a, b, c, d, e, f := transform.Elems()
	for i, v := range [...]float32{a, b, c, d, e, f} {
		bo.PutUint32(data[17+4*i:], math.Float32bits(v))
	}
}

// Pop ends the layer and composites its paints.
func (s TransformLayerStack) Pop() {
	ops.PopOp(s.ops, ops.OpacityStack, s.id, s.macroID)
	data := ops.Write(s.ops, ops.TypePopTransformLayerLen)
	data[0] = byte(ops.TypePopTransformLayer)
}
