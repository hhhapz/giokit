// gk_param(0) is a straight-alpha linear colour.
vec4 shade(vec2 uv) {
	vec4 c = gk_param(0);
	return vec4(c.rgb*c.a, c.a);
}
