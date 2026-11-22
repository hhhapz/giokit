// A 16 px checkerboard in framebuffer pixels, continuous across paints.
vec4 shade(vec2 uv) {
	vec2 px = gk_origin() + uv*gk_size();
	vec2 cell = floor(px/16.0);
	if (mod(cell.x + cell.y, 2.0) < 0.5) {
		return vec4(1.0, 0.0, 0.0, 1.0);
	}
	return vec4(0.0, 0.0, 1.0, 1.0);
}
