package standin

import (
	"embed"
)

//go:embed demo
var demo embed.FS

// Demo script, for trying the program by hand. It has an answer to everything.
func Demo() (Script, error) {
	return LoadScript(demo, "demo/script.json")
}
