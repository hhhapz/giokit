// SPDX-License-Identifier: Unlicense OR MIT

package gl

import "syscall/js"

var float32Array = js.Global().Get("Float32Array")

// typedArrayOf copies data into the shared buffer and returns the view
// WebGL requires for ty: texSubImage2D rejects a Uint8Array for FLOAT
// texels with INVALID_OPERATION (giokit patch: paint.ShaderOp parameters).
func (f *Functions) typedArrayOf(ty Enum, data []byte) js.Value {
	ba := f.byteArrayOf(data)
	if ty != FLOAT || len(data) == 0 {
		return ba
	}
	return float32Array.New(f.arrayBuf, 0, len(data)/4)
}
