// SPDX-License-Identifier: Unlicense OR MIT

//go:build linux || freebsd

package vulkan

// sameResources reports whether the textures and buffers at p's bindings
// are those of the set bound last (giokit patch).
func (p *descPool) sameResources(texBinds [texUnits]*Texture, bufBinds [storageUnits]*Buffer) bool {
	for _, b := range p.texBinds {
		if texBinds[b] != p.lastTex[b] {
			return false
		}
	}
	for _, b := range p.imgBinds {
		if texBinds[b] != p.lastTex[b] {
			return false
		}
	}
	for _, b := range p.bufBinds {
		if bufBinds[b] != p.lastBuf[b] {
			return false
		}
	}
	return true
}
