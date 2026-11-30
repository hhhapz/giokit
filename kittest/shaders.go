package kittest

import "github.com/hhhapz/giokit/gio/gpu"

// GPUStats returns the running totals of the harness's GPU (gpu.Stats).
func (h *Harness) GPUStats() gpu.Stats { return h.win.Stats() }

// ShaderErr returns the latest shader paint or layer effect fallback reason,
// or nil if there has been none.
func (h *Harness) ShaderErr() error { return h.win.ShaderErr() }

// ExpectShadersDrawn runs act and fails the test if any shader paint in the
// frames it drew fell back to its Fallback colour, reporting why. Use it to
// prove an effect drew rather than its fallback: on backends that cannot
// draw shaders (Direct3D and Metal until their variants are generated) it
// fails too, so gate it on the platforms that should.
func (h *Harness) ExpectShadersDrawn(act func()) {
	h.tb.Helper()
	h.requireTest("ExpectShadersDrawn")
	f0 := h.GPUStats().ShaderFallbacks
	act()
	if n := h.GPUStats().ShaderFallbacks - f0; n > 0 {
		h.tb.Errorf("%d shader paints fell back to their colour: %v", n, h.ShaderErr())
	}
}
