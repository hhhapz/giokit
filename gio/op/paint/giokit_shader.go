// SPDX-License-Identifier: Unlicense OR MIT

package paint

import (
	"encoding/binary"
	"image/color"
	"math"

	"github.com/hhhapz/giokit/gio/internal/ops"
	"github.com/hhhapz/giokit/gio/op"
	"github.com/hhhapz/giokit/gio/shader"
)

// MaxShaderParams is the most float32 parameters a ShaderOp carries. It is
// 255 vec4s; the parameter texel before them holds the painted rectangle.
const MaxShaderParams = 255 * 4

// ShaderSources is one compiled paint shader: a fragment shader for plain
// rectangle paints (Blit) and one for paints under a clip path (Cover). Write
// it with `convertshaders -paint`, which wraps an app's fragment body in
// giokit's template and compiles both; see docs/shaders.md. giokit patch.
type ShaderSources struct {
	Name  string
	Blit  shader.Sources
	Cover shader.Sources
}

// Shader is a custom fragment shader for ShaderOp. The renderer builds its
// pipelines on first use and keeps them for its lifetime, keyed by the
// pointer: create each Shader once (a package variable), not per frame,
// or every new Shader costs a pipeline set until the window closes.
// A Shader is safe for use by any number of windows. giokit patch.
type Shader struct {
	src ShaderSources
}

// NewShader returns a Shader for src. The Shader borrows src's reflection
// slices: neither the caller nor users of Sources may modify them after.
func NewShader(src ShaderSources) *Shader {
	return &Shader{src: src}
}

// Sources returns the shader's compiled sources.
func (s *Shader) Sources() ShaderSources {
	return s.src
}

// ShaderOp sets a custom fragment shader as the current brush, like
// ColorOp: a following PaintOp fills the current clip with it. The shader
// sees uv 0..1 across the innermost clip's bounds (gk_size and gk_origin
// give those bounds in framebuffer pixels) and the parameters, read as
// vec4s with gk_param(i) for i below ceil(len(Params)/4); the last vec4 is
// zero-padded, and indices past it read other paints' data. It must return
// premultiplied linear RGBA.
//
// Shaders are cosmetic: when the backend has no compiled variant (Direct3D
// and Metal need fxc and xcrun at generation time), has no float textures,
// or pipeline creation fails, the paint fills with Fallback instead; the
// GPU counts it (gpu.Stats.ShaderFallbacks) and keeps the reason
// (gpu.ShaderErr). A nil Shader paints Fallback.
//
// Add copies Params into the ops, so the slice can be reused; it panics
// with more than MaxShaderParams values. Neither recording nor drawing
// allocates per paint: parameters ride in a per-frame float texture, and
// changing them never rebuilds a path or pipeline. giokit patch.
type ShaderOp struct {
	Shader   *Shader
	Params   []float32
	Fallback color.NRGBA

	// SharedParams supplies a live parameter block for this brush. When set,
	// Params overrides the range starting at ParamOffset. The block can be
	// updated between frame submissions and must contain the override range
	// on every replay. Keep it valid until all these ops have been used.
	SharedParams *[]float32
	ParamOffset  int
}

// Add the brush to o.
func (s ShaderOp) Add(o *op.Ops) {
	if s.Shader == nil {
		ColorOp{Color: s.Fallback}.Add(o)
		return
	}
	n := len(s.Params)
	if n > MaxShaderParams {
		panic("paint: ShaderOp with more than MaxShaderParams parameters")
	}
	bo := binary.LittleEndian
	var data []byte
	if s.SharedParams == nil {
		data = ops.Write1(&o.Internal, ops.TypeShaderLen, s.Shader)
		data[0] = byte(ops.TypeShader)
	} else {
		if len(*s.SharedParams) > MaxShaderParams || s.ParamOffset < 0 || s.ParamOffset > len(*s.SharedParams)-n {
			panic("paint: SharedParams override out of bounds")
		}
		data = ops.Write2(&o.Internal, ops.TypeSharedShaderLen, s.Shader, s.SharedParams)
		data[0] = byte(ops.TypeSharedShader)
		bo.PutUint32(data[ops.TypeShaderLen:], uint32(s.ParamOffset))
	}
	data[1], data[2], data[3], data[4] = s.Fallback.R, s.Fallback.G, s.Fallback.B, s.Fallback.A
	bo.PutUint32(data[5:], uint32(n))
	writeShaderParams(&o.Internal, s.Params)
}

func writeShaderParams(o *ops.Ops, params []float32) {
	bo := binary.LittleEndian
	for p := params; len(p) > 0; {
		chunk := p[:min(len(p), ops.ShaderDataChunkFloats)]
		p = p[len(chunk):]
		d := ops.Write(o, ops.TypeShaderDataLen)
		d[0] = byte(ops.TypeShaderData)
		for i, v := range chunk {
			bo.PutUint32(d[1+4*i:], math.Float32bits(v))
		}
	}
}
