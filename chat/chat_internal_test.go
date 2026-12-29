package chat

import (
	"strings"
	"testing"

	"maragu.dev/is"
)

func TestBareName(t *testing.T) {
	long := strings.Repeat("x", 255)
	for _, test := range []struct{ name, path, want string }{
		{"a name", "harbour.png", "harbour.png"},
		{"a path", "/Users/robin/My photos/harbour.png", "harbour.png"},
		{"a path from the home directory", "~/harbour.png", "harbour.png"},
		{"a path upwards", "../../harbour.png", "harbour.png"},
		{"a path of Windows", `C:\Users\robin\harbour.png`, "harbour.png"},
		{"a path with both separators", `photos/2026\harbour.png`, "harbour.png"},
		{"a path that ends in a separator", "photos/", ""},
		{"a path that ends in the folder itself", "photos/.", ""},
		{"a path that ends in the folder above", `photos\..`, ""},
		{"a name of three dots", "photos/...", "..."},
		{"a name of 255 bytes", "photos/" + long, long},
		{"a name of 256 bytes", "photos/" + long + "x", ""},
		{"a name of 86 characters and 258 bytes", strings.Repeat("\u6e2f", 86), ""},
		{"a name that is not UTF-8", "photos/b\xe5d.png", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			is.Equal(t, test.want, bareName(test.path))
		})
	}
}

func TestIsSafeName(t *testing.T) {
	for _, name := range []string{"harbour.png", "harbour", "My harbour (2).png", "Harbour at 3.15\u202fPM.png", "b\u00e5d \u2693\ufe0f.png", "a..b", "~", "-", " ", "\U0001f469\u200d\U0001f680.png", "\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645.txt"} {
		is.True(t, isSafeName(name), name)
	}
	for _, name := range []string{
		"", ".", "..", "...", ".zshenv", "/harbour.png", "../harbour.png", "photos/harbour.png", "photos/..", "harbour.png/",
		`\harbour.png`, `..\harbour.png`, `C:\harbour.png`, "harbour\n.png", "harbour\x00.png", "\x1b[2J", "\u009b2J", "harbour\x7f",
		"gnp.\u202eharbour", "gnp.\u2067harbour", "harbour.png\u200b", "\ufeffharbour.png", "har\u00adbour.png", "harbour.png\u2028",
	} {
		is.True(t, !isSafeName(name), name)
	}
}
