// SPDX-License-Identifier: Unlicense OR MIT

// Package giokit holds the shaders giokit adds to Gio's renderer
// for paint.ShaderOp and transformed paint layers. Regenerating them
// leaves upstream's compiled shaders untouched.
package giokit

//go:generate go run ../cmd/convertshaders -package giokit -dir . -targets spirv,glsl
