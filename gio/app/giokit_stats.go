package app

import (
	"sync/atomic"
	"time"

	"github.com/hhhapz/giokit/gio/gpu"
)

// giokit: frame statistics for performance overlays. The renderer may run
// on another goroutine than the one handling events, so it publishes them
// through atomics.

// GPUStats are a window's figures from its renderer.
type GPUStats struct {
	// Render is how long the last frame took to encode and submit to the
	// GPU, on the CPU; not the GPU's own time, which no backend reports.
	Render time.Duration
	// PathBuilds is the running count of filled shapes flattened and
	// uploaded (see gpu.Stats); the difference between two readings is
	// the shapes built in between, the renderer's cache misses.
	PathBuilds uint64
	// Layer counters are running totals from gpu.Stats.
	LayerCaptures, LayerEffects                                  uint64
	LayerFallbacks, LayerEffectFallbacks, LayerTargetAllocations uint64
	// Animating reports whether the last frame asked for the next one
	// straight away (an animation running). The time until the next frame
	// is then that frame's pace; otherwise the window waited for input or
	// a timer, and the gap says nothing about how fast frames are drawn.
	Animating bool
}

type gpuStats struct {
	render    atomic.Int64 // ns
	paths     atomic.Uint64
	animating atomic.Bool

	captures, effects, fallbacks, effectFallbacks, targets atomic.Uint64
}

// GPUStats returns the renderer's figures for the last frame drawn; zero
// before the first frame. Safe from any goroutine.
func (w *Window) GPUStats() GPUStats {
	s := &w.giokitGPU
	return GPUStats{
		Render: time.Duration(s.render.Load()), PathBuilds: s.paths.Load(), Animating: s.animating.Load(),
		LayerCaptures: s.captures.Load(), LayerEffects: s.effects.Load(),
		LayerFallbacks: s.fallbacks.Load(), LayerEffectFallbacks: s.effectFallbacks.Load(),
		LayerTargetAllocations: s.targets.Load(),
	}
}

// recordGPU publishes a frame's figures; the renderer calls it.
func (w *Window) recordGPU(render time.Duration) {
	w.giokitGPU.render.Store(int64(render))
	if w.gpu != nil {
		s := gpu.ReadStats(w.gpu)
		w.giokitGPU.paths.Store(s.PathBuilds)
		w.giokitGPU.captures.Store(s.LayerCaptures)
		w.giokitGPU.effects.Store(s.LayerEffects)
		w.giokitGPU.fallbacks.Store(s.LayerFallbacks)
		w.giokitGPU.effectFallbacks.Store(s.LayerEffectFallbacks)
		w.giokitGPU.targets.Store(s.LayerTargetAllocations)
	}
}
