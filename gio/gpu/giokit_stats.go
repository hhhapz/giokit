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
	// PathVertexBytes counts bytes submitted for those path uploads.
	PathVertexBytes uint64
	// ShaderPipelines counts the paint.Shader pipeline sets built
	// successfully: one per Shader on its first paint, never again while
	// the GPU lives.
	ShaderPipelines uint64
	// ShaderFallbacks counts shader paints drawn as their Fallback colour
	// because the backend could not draw them; ShaderErr says why.
	ShaderFallbacks uint64
	// LayerRepaints counts affine layers rendered into an offscreen target.
	LayerRepaints uint64
	// LayerComposites counts affine layer quads drawn from that target.
	LayerComposites uint64
	// LayerFallbacks counts layers that could not be captured and either
	// drew directly or were omitted when capture-only.
	LayerFallbacks uint64
	// LayerTargetAllocations counts new and resized layer atlas textures,
	// including textures used by opacity layers.
	LayerTargetAllocations uint64
	// LayerCaptures counts shader layer sources rendered into an offscreen target.
	LayerCaptures uint64
	// LayerEffects counts composites drawn with a custom layer shader.
	LayerEffects uint64
	// LayerEffectFallbacks counts attempted layer draws that used the plain
	// composite, drew directly, or were skipped for a missing source or path clip.
	LayerEffectFallbacks uint64
}

// ShaderErr returns the reason for the latest shader paint or layer effect
// fallback, or nil if there has been none.
func ShaderErr(g GPU) error {
	if g, ok := g.(*gpu); ok {
		return g.renderer.shaders.err
	}
	return nil
}

// ReadStats returns g's totals; zero for a GPU this package didn't make.
func ReadStats(g GPU) Stats {
	if g, ok := g.(*gpu); ok {
		l := &g.renderer.affine
		return Stats{
			PathBuilds: g.drawOps.pathBuilds, PathVertexBytes: g.drawOps.pathVertexBytes,
			ShaderPipelines: g.renderer.shaders.builds, ShaderFallbacks: g.renderer.shaders.fallbacks,
			LayerRepaints: l.repaints, LayerComposites: l.composites, LayerFallbacks: l.fallbacks,
			LayerTargetAllocations: l.targets,
			LayerCaptures:          l.captures, LayerEffects: l.effectDraws, LayerEffectFallbacks: l.effectFallbacks,
		}
	}
	return Stats{}
}
