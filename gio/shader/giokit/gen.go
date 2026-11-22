// SPDX-License-Identifier: Unlicense OR MIT

// Package giokit holds the shaders giokit adds to Gio's renderer: the vertex
// shader of paint.ShaderOp. They live apart from package gio so that
// regenerating them never touches upstream's compiled shaders.
package giokit

//go:generate go run ../cmd/convertshaders -package giokit -dir . -targets spirv,glsl
