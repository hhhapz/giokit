package gpu

// Stats are a GPU's running totals, for finding drawing that defeats the
// renderer's caches (giokit).
type Stats struct {
	// PathBuilds counts the filled shapes (clip.Outline, clip.Path, and
	// shapes made of them, like rounded rectangles and text drawn as
	// paths) flattened and uploaded as a new vertex buffer. A shape is
	// cached by the operation that drew it, so a shape drawn straight
	// into a frame's ops is built again every frame it is drawn, while
	// one replayed from a recording kept across frames is built once.
	PathBuilds uint64
	// ShaderPipelines counts the paint.Shader pipeline sets built
	// successfully: one per Shader on its first paint, never again while
	// the GPU lives.
	ShaderPipelines uint64
	// ShaderFallbacks counts shader paints drawn as their Fallback colour
	// because the backend could not draw them; ShaderErr says why.
	ShaderFallbacks uint64
}

// ShaderErr returns why g last drew a shader paint as its fallback colour,
// or nil if it never has.
func ShaderErr(g GPU) error {
	if g, ok := g.(*gpu); ok {
		return g.renderer.shaders.err
	}
	return nil
}

// ReadStats returns g's totals; zero for a GPU this package didn't make.
func ReadStats(g GPU) Stats {
	if g, ok := g.(*gpu); ok {
		return Stats{PathBuilds: g.drawOps.pathBuilds, ShaderPipelines: g.renderer.shaders.builds, ShaderFallbacks: g.renderer.shaders.fallbacks}
	}
	return Stats{}
}
