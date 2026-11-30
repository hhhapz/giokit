#version 310 es

// SPDX-License-Identifier: Unlicense OR MIT

#extension GL_GOOGLE_include_directive : enable

precision highp float;
#include "../gio/common.h"

layout(push_constant) uniform Block {
	vec4 x; // xyz: affine X row, w: offscreen target
	vec4 y;
	vec4 sourceRect; // xy: UV scale, zw: UV offset in the layer atlas
	vec4 clipRect; // min.xy and max.xy in logical clip space
	vec4 sourceInfo; // xy: content size in pixels, z: padding including the guard
	vec4 params; // x: first texel, y: reciprocal height of the parameter texture
} _block;

layout(location = 0) in vec2 pos;
layout(location = 1) in vec2 uv;

layout(location = 0) out highp vec2 vUV;
layout(location = 1) out highp vec4 vClip;
layout(location = 2) out highp vec4 vSourceRect;
layout(location = 3) out highp vec3 vSource;
layout(location = 4) out highp vec2 vParams;

void main() {
	vec3 q = vec3(pos, 1.0);
	vec2 p = vec2(dot(_block.x.xyz, q), dot(_block.y.xyz, q));
	m3x2 t = _block.x.w != 0.0 ? fboTransform : windowTransform;
	gl_Position = vec4(transform3x2(t, vec3(p, 0.0)), 1.0);
	vUV = uv;
	vClip = vec4(p - _block.clipRect.xy, _block.clipRect.zw - p);
	vSourceRect = _block.sourceRect;
	vSource = _block.sourceInfo.xyz;
	vParams = _block.params.xy;
}
