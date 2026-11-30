#version 310 es

// SPDX-License-Identifier: Unlicense OR MIT

precision mediump float;

layout(binding = 0) uniform sampler2D tex;
layout(location = 0) in highp vec2 vUV;
layout(location = 1) in highp vec4 vClip;
layout(location = 2) in highp vec4 vSourceRect;
layout(location = 0) out vec4 fragColor;

void main() {
	if (any(lessThan(vClip, vec4(0.0)))) {
		discard;
	}
	fragColor = texture(tex, vUV * vSourceRect.xy + vSourceRect.zw);
}
