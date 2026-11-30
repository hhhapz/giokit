// SPDX-License-Identifier: Unlicense OR MIT

package paint

import (
	"github.com/hhhapz/giokit/gio/internal/ops"
	"github.com/hhhapz/giokit/gio/op"
)

// Snapshot records the immediate drawing from src in dst without its input,
// semantics or deferred overlays. The result survives resets of src and the
// recordings it calls. Referenced resources such as image textures are reused.
// dst and src must be different lists. Keep dst until the returned call is no
// longer needed.
func Snapshot(dst, src *op.Ops) op.CallOp {
	var reader ops.Reader
	reader.Reset(&src.Internal)
	recording := op.Record(dst)
	for enc, ok := reader.Decode(); ok && !reader.Deferred(); enc, ok = reader.Decode() {
		switch ops.OpType(enc.Data[0]) {
		case ops.TypeTransform, ops.TypePopTransform, ops.TypeClip, ops.TypePopClip, ops.TypeStroke,
			ops.TypeColor, ops.TypeImage, ops.TypeLinearGradient, ops.TypePaint,
			ops.TypePushOpacity, ops.TypePopOpacity, ops.TypePushTransformLayer, ops.TypePopTransformLayer,
			ops.TypePushShaderLayer, ops.TypeLayer, ops.TypeShader, ops.TypeSharedShader, ops.TypeShaderData:
			var data []byte
			switch len(enc.Refs) {
			case 0:
				data = ops.Write(&dst.Internal, len(enc.Data))
			case 1:
				data = ops.Write1(&dst.Internal, len(enc.Data), enc.Refs[0])
			case 2:
				data = ops.Write2(&dst.Internal, len(enc.Data), enc.Refs[0], enc.Refs[1])
			}
			copy(data, enc.Data)
		case ops.TypePath:
			copy(ops.Write(&dst.Internal, len(enc.Data)), enc.Data)
			// A path's variable-length data must end in its own macro.
			if aux, ok := reader.Decode(); ok && ops.OpType(aux.Data[0]) == ops.TypeAux {
				path := op.Record(dst)
				copy(ops.Write(&dst.Internal, len(aux.Data)), aux.Data)
				path.Stop().Add(dst)
			}
		}
	}
	return recording.Stop()
}
