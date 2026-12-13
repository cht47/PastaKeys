package main

import (
	"image/color"
	"testing"

	"pastakeys/internal/svgraster"
)

// Unter Windows werden die SVG-Symbole selbst gezeichnet. Der Test läuft auf
// allen Plattformen, damit eine Änderung an icons.go, die der kleine Renderer
// nicht kann, schon beim Linux-Build auffällt.
func TestIconsRender(t *testing.T) {
	svgs := map[string][]byte{"app": appIconSVG()}
	for s := range stateColors {
		svgs["tray"+string(rune('0'+s))] = trayIconSVG(s)
	}
	for name, svg := range svgs {
		for _, size := range []int{16, 32, 256} {
			if _, err := svgraster.Render(svg, size); err != nil {
				t.Errorf("%s/%d: %v", name, size, err)
			}
		}
	}
	img, _ := svgraster.Render(appIconSVG(), 64)
	if c := img.NRGBAAt(1, 1); c.A != 0 {
		t.Errorf("Ecke nicht transparent: %v", c)
	}
	// Gehäuse der Tastatur links unten (frei von Tasten und Nudeln)
	if c := img.NRGBAAt(5, 45); c != (color.NRGBA{0x3d, 0x38, 0x46, 255}) {
		t.Errorf("Tastatur: %v", c)
	}
}
