// SPDX-License-Identifier: Unlicense OR MIT

// Package testshaders holds the paint shaders of rendertest's
// paint.ShaderOp tests (giokit patch).
package testshaders

//go:generate go run ../../../../shader/cmd/convertshaders -paint -package testshaders -dir . -targets spirv,glsl
