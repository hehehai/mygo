package platform

import "strings"

// SaveExtension is the extension, without its dot, that a save dialog adds
// to a name typed without one (Windows' IFileDialog::SetDefaultExtension):
// that of the default file name name, else the first extension of the
// first filter that has one; "" for none. Only letters and digits make an
// extension ("tar.gz" gives "gz"), and a name that is all extension, as
// ".env", has none.
func SaveExtension(name string, filters []FileFilter) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	if i := strings.LastIndexByte(name, '.'); i > 0 {
		if ext := name[i+1:]; plainExtension(ext) {
			return ext
		}
	}
	for _, f := range filters {
		for _, e := range f.Extensions {
			if e = strings.TrimPrefix(e, "."); plainExtension(e) {
				return e
			}
		}
	}
	return ""
}

func plainExtension(ext string) bool {
	if ext == "" || len(ext) > 16 {
		return false
	}
	for _, r := range ext {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}
