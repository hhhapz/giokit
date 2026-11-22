#version 310 es

// SPDX-License-Identifier: Unlicense OR MIT

// The vertex shader of paint.ShaderOp, for both of its fragment variants
// (blit and cover). The block is 80 bytes, within Vulkan's minimum 128-byte
// push constant range; the fragment stage takes no push constants, its
// parameters come from a texture.

#extension GL_GOOGLE_include_directive : enable

precision highp float;

#include "../gio/common.h"

layout(push_constant) uniform Block {
	vec4 transform;
	// uvTransformR1.w is set if drawing into an FBO, otherwise the window.
	vec4 uvTransformR1;
	// uvTransformR2.w is the opacity.
	vec4 uvTransformR2;
	vec4 uvCoverTransform;
	// params.x is the first parameter texel of the paint's block and
	// params.y the reciprocal height of the parameter texture; params.z and
	// params.w are unused. The texture's width is fixed (gk_paramsWidth in
	// convertshaders' paint template, shaderParamsWidth in package gpu).
	vec4 params;
} _block;

layout(location = 0) in vec2 pos;
layout(location = 1) in vec2 uv;

layout(location = 0) out highp vec2 vUV;
layout(location = 1) out highp vec2 vCoverUV;
layout(location = 2) out highp vec3 vParams;
layout(location = 3) out highp float vOpacity;

void main() {
	vec2 p = pos*_block.transform.xy + _block.transform.zw;
	if (_block.uvTransformR1.w != 0.0) {
		gl_Position = vec4(transform3x2(fboTransform, vec3(p, 0)), 1);
	} else {
		gl_Position = vec4(transform3x2(windowTransform, vec3(p, 0)), 1);
	}
	vUV = transform3x2(m3x2(_block.uvTransformR1.xyz, _block.uvTransformR2.xyz), vec3(uv, 1)).xy;
	vCoverUV = uv*_block.uvCoverTransform.xy + _block.uvCoverTransform.zw;
	vParams = _block.params.xyz;
	vOpacity = _block.uvTransformR2.w;
}
