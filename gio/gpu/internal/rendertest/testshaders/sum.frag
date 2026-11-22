// The mean of 64 parameter vec4s, past one 60-float op chunk.
vec4 shade(vec2 uv) {
	vec4 s = vec4(0.0);
	for (int i = 0; i < 64; i++) {
		s += gk_param(i);
	}
	s /= 64.0;
	return vec4(s.rgb, 1.0);
}
