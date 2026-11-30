vec4 shade(vec2 uv) {
	vec4 args = gk_param(0);
	if (args.x == 1.0) {
		uv.x = 1.0 - uv.x + args.y / gk_source_size().x;
	} else if (args.x == 2.0) {
		uv = (uv - vec2(0.5)) * 1000.0;
	} else if (args.x == 3.0) {
		// For the padded self-composite, convert back to source content pixels.
		uv = (gk_origin() + uv*gk_size() - args.yz) / gk_source_size();
		// Occupy a few padding pixels with a visible effect without moving the source.
		if (uv.x < 0.0) {
			return vec4(0.0, 0.0, 1.0, 1.0);
		}
	}
	return gk_sample_source(uv) * args.w;
}
