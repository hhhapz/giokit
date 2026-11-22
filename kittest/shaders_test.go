package kittest

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/hhhapz/giokit/gio/layout"
	"github.com/hhhapz/giokit/gio/op/paint"
	"github.com/hhhapz/giokit/gio/shader"
)

// TestShaderStats: a shader with no variant for any backend falls back, and
// the harness reports how often and why. (Shaders that draw are covered in
// gio/gpu/internal/rendertest, whose compiled test shaders are internal.)
func TestShaderStats(t *testing.T) {
	src := shader.Sources{Name: "missing.frag"}
	broken := paint.NewShader(paint.ShaderSources{Name: "missing.frag", Blit: src, Cover: src})
	h := NewT(t, 100, 100, func(gtx layout.Context) {
		paint.ShaderOp{Shader: broken, Fallback: color.NRGBA{R: 255, A: 255}}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
	})
	if h == nil {
		return
	}
	h.Wait(16 * time.Millisecond)
	st := h.GPUStats()
	if st.ShaderFallbacks == 0 || st.ShaderPipelines != 0 {
		t.Errorf("stats %+v: want fallbacks and no pipelines built", st)
	}
	if err := h.ShaderErr(); err == nil || !strings.Contains(err.Error(), "missing.frag") {
		t.Errorf("ShaderErr = %v, want the failure naming missing.frag", err)
	}
	fake := new(fakeTB)
	h.tb = fake
	h.ExpectShadersDrawn(func() { h.Wait(16 * time.Millisecond) })
	h.tb = t
	if len(fake.errors) == 0 || !strings.Contains(fake.errors[0], "missing.frag") {
		t.Error("ExpectShadersDrawn passed over frames whose shader paints fell back")
	}
}
