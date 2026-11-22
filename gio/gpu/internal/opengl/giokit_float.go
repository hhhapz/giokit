// SPDX-License-Identifier: Unlicense OR MIT

package opengl

import (
	"errors"

	"github.com/hhhapz/giokit/gio/internal/gl"
)

// glRGBA32F is GL_RGBA32F (OpenGL 3.0, OpenGL ES 3.0, WebGL 2).
const glRGBA32F = 0x8814

// rgba32fTriple returns the texture triple of driver.TextureFormatRGBA32F
// (giokit patch: paint.ShaderOp parameters). OpenGL ES 2 and WebGL 1 would
// need OES_texture_float; they report an error, and shader paints fall back
// to their fill colour.
func (b *Backend) rgba32fTriple() (textureTriple, error) {
	if b.gles && b.glver[0] < 3 {
		return textureTriple{}, errors.New("opengl: float textures need OpenGL ES 3")
	}
	return textureTriple{glRGBA32F, gl.RGBA, gl.FLOAT}, nil
}

// bytesPerPixel is the size of one texel as uploaded.
func (t *texture) bytesPerPixel() int {
	if t.triple.internalFormat == glRGBA32F {
		return 16
	}
	return 4
}
