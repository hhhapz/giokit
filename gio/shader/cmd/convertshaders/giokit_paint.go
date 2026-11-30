// SPDX-License-Identifier: Unlicense OR MIT

// giokit: paint shaders (-paint), target selection (-targets) and the output
// file name (-o).

package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"text/template"
)

var (
	paintMode   = flag.Bool("paint", false, "compile paint *.frag and layer *.layer.frag fragment bodies (giokit)")
	targetsFlag = flag.String("targets", "all", "comma-separated targets: spirv,glsl (always built), hlsl, msl, or all; hlsl needs fxc under wine, msl needs xcrun")
	outFile     = flag.String("o", "shaders.go", "output Go file; generated shader files are written next to it")
)

// outDir is where generated shader files go: beside the -o file, which
// embeds them by base name.
func outDir() string { return filepath.Dir(*outFile) }

type targetSet map[string]bool

func (t targetSet) has(name string) bool { return t["all"] || t[name] }

func (conv *Converter) giokitRun(out io.Writer) error {
	targets := targetSet{}
	for _, t := range strings.Split(*targetsFlag, ",") {
		switch t = strings.TrimSpace(t); t {
		case "all", "spirv", "glsl", "hlsl", "msl":
			targets[t] = true
		default:
			return fmt.Errorf("unknown target %q (want spirv, glsl, hlsl, msl or all)", t)
		}
	}
	conv.fxc.Skip = !targets.has("hlsl")
	conv.msl.Skip = !targets.has("msl")
	if !*paintMode {
		return conv.Run(out)
	}
	return conv.runPaint(out)
}

// paintTemplate wraps an app's fragment body. Its interface is documented in
// docs/shaders.md; keep the two in sync. Parameters live in a float texture
// gk_paramsWidth texels wide: texel 0 of an op's block holds its rectangle
// (origin, size) in framebuffer pixels, the app's vec4s follow. vParams.x is
// the block's first texel and vParams.y the reciprocal texture height. The
// vertex shader is shader/giokit/paint.vert.
var paintTemplate = template.Must(template.New("paint").Parse(`#version 310 es

precision highp float;
precision highp sampler2D;

layout(location = 0) in highp vec2 vUV;
{{- if .Layer}}
layout(location = 1) in highp vec4 vClip;
layout(location = 2) in highp vec4 vSourceRect;
layout(location = 3) in highp vec3 vSource;
layout(location = 4) in highp vec2 vParams;
layout(binding = 0) uniform highp sampler2D gk_source;
layout(binding = 1) uniform highp sampler2D gk_params;
{{- else}}
{{- if .Cover}}
layout(location = 1) in highp vec2 vCoverUV;
layout(binding = 1) uniform sampler2D cover;
{{- end}}
layout(location = 2) in highp vec3 vParams;
layout(location = 3) in highp float vOpacity;

layout(binding = 0) uniform highp sampler2D gk_params;
{{- end}}

layout(location = 0) out vec4 fragColor;

const float gk_paramsWidth = 1024.0;

vec4 gk_texel(float i) {
	float k = floor(vParams.x + 0.5) + i;
	float y = floor(k / gk_paramsWidth);
	float x = k - y*gk_paramsWidth;
	return texture(gk_params, vec2((x + 0.5)/gk_paramsWidth, (y + 0.5)*vParams.y));
}

// gk_param returns parameter vec4 i (ShaderOp.Params[4i:4i+4]).
vec4 gk_param(int i) { return gk_texel(float(i) + 1.0); }
// gk_origin and gk_size are the painted rectangle in framebuffer pixels.
vec2 gk_origin() { return gk_texel(0.0).xy; }
vec2 gk_size() { return gk_texel(0.0).zw; }
{{- if .Layer}}

vec2 gk_source_size() { return vSource.xy; }

vec4 gk_sample_source(vec2 uv) {
	// Keep both taps of a linear-filtered read inside the source's allocation.
	// Clamp between the two transparent guard texels on each side.
	vec2 edge = vec2(vSource.z - 1.0) / vSource.xy;
	vec2 p = clamp(uv, -edge, vec2(1.0) + edge);
	return texture(gk_source, p * vSourceRect.xy + vSourceRect.zw);
}
{{- end}}

#line 1
{{.Body}}

void main() {
{{- if .Layer}}
	if (any(lessThan(vClip, vec4(0.0)))) {
		discard;
	}
	fragColor = shade(vUV);
{{- else}}
	vec4 c = shade(vUV);
{{- if .Cover}}
	c *= min(abs(texture(cover, vCoverUV).r), 1.0);
{{- end}}
	fragColor = c*vOpacity;
{{- end}}
}
`))

type paintShader struct {
	Name     string // file base name, e.g. caustics.frag
	Variants []paintVariant
}

type paintVariant struct {
	field string
	src   shaderSources
}

func (conv *Converter) runPaint(out io.Writer) error {
	paths, err := filepath.Glob(filepath.Join(conv.shadersDir, "*.frag"))
	if err != nil {
		return err
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		return fmt.Errorf("no *.frag files in %s", conv.shadersDir)
	}
	results := make([]paintShader, len(paths))
	errs := make([]error, len(paths))
	var workers Workers
	for i, p := range paths {
		workers.Go(func() {
			results[i], errs[i] = conv.paintShader(p)
		})
	}
	workers.Wait()
	if err := errors.Join(errs...); err != nil {
		return err
	}

	dir := outDir()
	var decls, embeds, inits bytes.Buffer
	var usesRuntime, usesPaint bool
	var skipped []string
	realOut := out
	out = &decls
	for _, r := range results {
		ident := "Shader_" + strings.ReplaceAll(r.Name, ".", "_")
		if err := removeStale(dir, r.Name); err != nil {
			return err
		}
		layer := len(r.Variants) == 1
		if layer {
			fmt.Fprintf(out, "// %s is the layer shader compiled from %s.\n", ident, r.Name)
			fmt.Fprintf(out, "var %s = shader.Sources{\n", ident)
		} else {
			usesPaint = true
			fmt.Fprintf(out, "// %s is the paint shader compiled from %s.\n", ident, r.Name)
			fmt.Fprintf(out, "var %s = paint.ShaderSources{\n\tName: %q,\n", ident, r.Name)
		}
		for _, v := range r.Variants {
			access := ident
			if !layer {
				access += "." + v.field
				fmt.Fprintf(out, "\t%s: shader.Sources{\n", v.field)
			}
			fmt.Fprintf(out, "Name: %#v,\n", v.src.Name)
			if inp := v.src.Reflect.Inputs; len(inp) > 0 {
				fmt.Fprintf(out, "Inputs: %#v,\n", inp)
			}
			if u := v.src.Reflect.Uniforms; u.Size > 0 {
				fmt.Fprintf(out, "Uniforms: shader.UniformsReflection{Locations: %#v, Size: %d},\n", u.Locations, u.Size)
			}
			if tex := v.src.Reflect.Textures; len(tex) > 0 {
				fmt.Fprintf(out, "Textures: %#v,\n", tex)
			}
			if !layer {
				fmt.Fprintf(out, "\t},\n")
			}
			variant := strings.ToLower(v.field)
			files := []struct {
				data       []byte
				ext, field string
				cond       string
			}{
				{v.src.SPIRV, "spirv", "SPIRV", ""},
				{v.src.GLSL100ES, "glsl100es", "GLSL100ES", ""},
				{v.src.GLSL150, "glsl150", "GLSL150", ""},
				{v.src.DXBC, "dxbc", "DXBC", ""},
				{v.src.MetalLibs.MacOS, "metallibmacos", "MetalLib", `runtime.GOOS == "darwin"`},
				{v.src.MetalLibs.IOS, "metallibios", "MetalLib", `runtime.GOOS == "ios" && runtime.GOARCH != "amd64"`},
				{v.src.MetalLibs.IOSSimulator, "metallibiossimulator", "MetalLib", `runtime.GOOS == "ios" && runtime.GOARCH == "amd64"`},
			}
			for _, f := range files {
				if len(f.data) == 0 {
					skippedByFlag := (f.ext == "dxbc" && conv.fxc.Skip) || (f.field == "MetalLib" && conv.msl.Skip)
					if !skippedByFlag && f.ext != "metallibios" && f.ext != "metallibiossimulator" {
						skipped = append(skipped, r.Name+" "+variant+" "+f.ext)
					}
					continue
				}
				base := fmt.Sprintf("z%s.%s.%s", r.Name, variant, f.ext)
				if err := os.WriteFile(filepath.Join(dir, base), f.data, 0o644); err != nil {
					return err
				}
				vname := strings.ReplaceAll(base, ".", "_")
				fmt.Fprintf(&embeds, "//go:embed %s\nvar %s string\n\n", base, vname)
				assign := fmt.Sprintf("%s.%s = %s\n", access, f.field, vname)
				if f.cond != "" {
					usesRuntime = true
					assign = fmt.Sprintf("if %s {\n%s}\n", f.cond, assign)
				}
				inits.WriteString(assign)
			}
		}
		fmt.Fprintf(out, "}\n\n")
	}
	out = realOut
	fmt.Fprintf(out, "// Code generated by convertshaders -paint. DO NOT EDIT.\n\n")
	fmt.Fprintf(out, "package %s\n\nimport (\n", conv.packageName)
	if usesRuntime {
		fmt.Fprintf(out, "\t\"runtime\"\n")
	}
	fmt.Fprintf(out, "\t_ \"embed\"\n\n")
	if usesPaint {
		fmt.Fprintf(out, "\t\"github.com/hhhapz/giokit/gio/op/paint\"\n")
	}
	fmt.Fprintf(out, "\t\"github.com/hhhapz/giokit/gio/shader\"\n)\n\n")
	out.Write(decls.Bytes())
	out.Write(embeds.Bytes())
	fmt.Fprintf(out, "func init() {\n")
	out.Write(inits.Bytes())
	fmt.Fprintf(out, "}\n")
	if len(skipped) > 0 {
		fmt.Fprintf(os.Stderr, "convertshaders: not generated (tool missing; those backends paint the Fallback): %s\n", strings.Join(skipped, ", "))
	}
	return nil
}

// removeStale deletes the generated files of shader name, so a target that
// is no longer built does not leave an old, mismatched binary behind.
func removeStale(dir, name string) error {
	for _, variant := range []string{"blit", "cover", "layer"} {
		for _, ext := range []string{"spirv", "glsl100es", "glsl150", "dxbc", "metallibmacos", "metallibios", "metallibiossimulator"} {
			p := filepath.Join(dir, fmt.Sprintf("z%s.%s.%s", name, variant, ext))
			if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

func (conv *Converter) paintShader(path string) (paintShader, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return paintShader{}, err
	}
	r := paintShader{Name: filepath.Base(path)}
	layer := strings.HasSuffix(r.Name, ".layer.frag")
	variants := []string{"Blit", "Cover"}
	if layer {
		variants = []string{"Layer"}
	}
	for _, field := range variants {
		var src bytes.Buffer
		if err := paintTemplate.Execute(&src, struct {
			Cover bool
			Layer bool
			Body  string
		}{field == "Cover", layer, string(body)}); err != nil {
			return r, err
		}
		name := strings.ToLower(field)
		s, err := conv.paintVariant(path, name, src.Bytes())
		if err != nil {
			return r, fmt.Errorf("--- %s (%s) ---\n%w", path, name, err)
		}
		r.Variants = append(r.Variants, paintVariant{field, s})
	}
	return r, nil
}

// paintVariant compiles one wrapped fragment shader for every enabled
// target, like Converter.Shader does for one template variant.
func (conv *Converter) paintVariant(path, variant string, src []byte) (shaderSources, error) {
	s := shaderSources{Name: filepath.Base(path)}
	var err error
	if s.SPIRV, err = conv.glslvalidator.Convert(path, variant, "vulkan", src); err != nil {
		return s, err
	}
	if s.SPIRV, err = spirvOpt(s.SPIRV); err != nil {
		return s, err
	}
	if s.GLSL100ES, s.Reflect, err = conv.ShaderVariant(path, variant, src, "es", "100"); err != nil {
		return s, err
	}
	if s.GLSL150, _, err = conv.ShaderVariant(path, variant, src, "glsl", "150"); err != nil {
		return s, err
	}
	if !conv.msl.Skip {
		metal, _, err := conv.ShaderVariant(path, variant, src, "msl", "10000")
		if err != nil {
			return s, err
		}
		metalIOS, _, err := conv.ShaderVariant(path, variant, src, "mslios", "10000")
		if err != nil {
			return s, err
		}
		if s.MetalLibs, err = conv.msl.Compile(path, variant, metal, metalIOS); err != nil && !errors.Is(err, exec.ErrNotFound) {
			return s, err
		}
	}
	if !conv.fxc.Skip {
		hlsl, _, err := conv.ShaderVariant(path, variant, src, "hlsl", "40")
		if err != nil {
			return s, err
		}
		if s.DXBC, err = conv.fxc.Compile(path, variant, hlsl, "main", "4_0"); err != nil && !errors.Is(err, exec.ErrNotFound) {
			return s, err
		}
	}
	return s, nil
}
