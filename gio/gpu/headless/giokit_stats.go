package headless

import "github.com/hhhapz/giokit/gio/gpu"

// Stats returns the window's GPU totals (giokit); zero before its first
// frame.
func (w *Window) Stats() gpu.Stats {
	if w.gpu == nil {
		return gpu.Stats{}
	}
	return gpu.ReadStats(w.gpu)
}

// ShaderErr returns why the window last drew a shader paint as its fallback
// colour, or nil if it never has (giokit).
func (w *Window) ShaderErr() error {
	if w.gpu == nil {
		return nil
	}
	return gpu.ShaderErr(w.gpu)
}
