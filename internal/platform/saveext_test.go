package platform

import "testing"

// A save dialog adds the default name's extension to a name typed without
// one, as Refto's board export suggests "Board.png" and the user types
// "poster" (Refto #197); without one, the first filter's.
func TestSaveExtension(t *testing.T) {
	png := []FileFilter{{Name: "PNG", Extensions: []string{"png"}}}
	for _, c := range []struct {
		name    string
		filters []FileFilter
		want    string
	}{
		{"画板 2.png", nil, "png"},
		{"Board@2x.png", nil, "png"},
		{`C:\Users\a\Pictures\Board.pdf`, png, "pdf"},
		{"/tmp/notes.tar.gz", nil, "gz"},
		{"Board", png, "png"},
		{"Board", []FileFilter{{Name: "All", Extensions: []string{"*"}}, {Name: "Text", Extensions: []string{".txt"}}}, "txt"},
		{"Board", []FileFilter{{Name: "Pictures", MIMETypes: []string{"image/png"}}}, ""},
		{"Board", nil, ""},
		{".env", nil, ""},
		{"Board.", nil, ""},
		{"a.b c", nil, ""},
		{"", nil, ""},
	} {
		if got := SaveExtension(c.name, c.filters); got != c.want {
			t.Errorf("SaveExtension(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}
