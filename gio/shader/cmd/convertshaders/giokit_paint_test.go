// SPDX-License-Identifier: Unlicense OR MIT

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// TestOutputDir generates into a directory other than the shaders' and the
// working directory, in both modes: every file the output embeds must sit
// beside it (audit F6: the normal mode wrote them beside the inputs and
// looked for them in the working directory).
func TestOutputDir(t *testing.T) {
	for _, tool := range []string{"glslangValidator", "spirv-cross", "spirv-opt"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not installed", tool)
		}
	}
	shaders := map[bool]struct{ name, src string }{
		false: {"min.vert", "#version 310 es\nlayout(location = 0) in vec2 pos;\nvoid main() { gl_Position = vec4(pos, 0, 1); }\n"},
		true:  {"min.frag", "vec4 shade(vec2 uv) { return gk_param(0)*uv.x; }\n"},
	}
	for _, paint := range []bool{false, true} {
		root := t.TempDir()
		in, out := filepath.Join(root, "in"), filepath.Join(root, "out")
		for _, d := range []string{in, out} {
			if err := os.Mkdir(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		sh := shaders[paint]
		if err := os.WriteFile(filepath.Join(in, sh.name), []byte(sh.src), 0o644); err != nil {
			t.Fatal(err)
		}
		*paintMode, *targetsFlag, *outFile = paint, "spirv,glsl", filepath.Join(out, "shaders.go")
		conv := NewConverter(WorkDir(t.TempDir()), "x", in)
		var buf bytes.Buffer
		if err := conv.giokitRun(&buf); err != nil {
			t.Fatalf("paint=%v: %v", paint, err)
		}
		embeds := regexp.MustCompile(`//go:embed (\S+)`).FindAllStringSubmatch(buf.String(), -1)
		if len(embeds) == 0 {
			t.Fatalf("paint=%v: output embeds nothing:\n%s", paint, buf.String())
		}
		for _, m := range embeds {
			if _, err := os.Stat(filepath.Join(out, m[1])); err != nil {
				t.Errorf("paint=%v: embedded %s is not beside the output", paint, m[1])
			}
		}
		if ents, _ := os.ReadDir(in); len(ents) != 1 {
			t.Errorf("paint=%v: generated files written beside the inputs", paint)
		}
	}
}
