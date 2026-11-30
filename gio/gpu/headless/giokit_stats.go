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

// ShaderErr returns the reason for the latest shader paint or layer effect
// fallback, or nil if there has been none (giokit).
func (w *Window) ShaderErr() error {
	if w.gpu == nil {
		return nil
	}
	return gpu.ShaderErr(w.gpu)
}
