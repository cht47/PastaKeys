package svgraster

import (
	"image/color"
	"strings"
	"testing"
)

func at(t *testing.T, svg string, size, x, y int) color.NRGBA {
	t.Helper()
	img, err := Render([]byte(svg), size)
	if err != nil {
		t.Fatal(err)
	}
	return img.NRGBAAt(x, y)
}

func TestFillAndEdges(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect x="2" y="2" width="6" height="6" fill="#ff0000"/></svg>`
	if c := at(t, svg, 10, 5, 5); c != (color.NRGBA{255, 0, 0, 255}) {
		t.Errorf("innen: %v", c)
	}
	if c := at(t, svg, 10, 0, 0); c.A != 0 {
		t.Errorf("außen: %v", c)
	}
	// Rand genau auf halbem Pixel: halb gedeckt
	svg = `<svg viewBox="0 0 10 10"><rect x="2.5" y="0" width="5" height="10" fill="#0000ff"/></svg>`
	if c := at(t, svg, 10, 2, 5); c.A < 120 || c.A > 135 || c.B != 255 {
		t.Errorf("Kante: %v", c)
	}
}

func TestStrokeAndInheritance(t *testing.T) {
	svg := `<svg viewBox="0 0 20 20"><g fill="none" stroke="#00ff00" stroke-width="4" stroke-linecap="round">
	  <path d="M2 10 L18 10"/></g></svg>`
	if c := at(t, svg, 20, 10, 10); c != (color.NRGBA{0, 255, 0, 255}) {
		t.Errorf("auf der Linie: %v", c)
	}
	if c := at(t, svg, 20, 10, 15); c.A != 0 {
		t.Errorf("neben der Linie: %v", c)
	}
	if c := at(t, svg, 20, 0, 10); c.A == 0 { // rundes Ende reicht 2 über den Endpunkt hinaus
		t.Errorf("rundes Ende fehlt: %v", c)
	}
}

func TestCurvesAndCircle(t *testing.T) {
	svg := `<svg viewBox="0 0 64 64"><path d="M8 29 C10 15 20 13 22 24 S34 9 38 22 Z" fill="#c01c28"/><circle cx="32" cy="17" r="6.5" fill="#865e3c"/></svg>`
	if c := at(t, svg, 64, 32, 17); c != (color.NRGBA{0x86, 0x5e, 0x3c, 255}) {
		t.Errorf("Kreismitte: %v", c)
	}
	if c := at(t, svg, 64, 16, 22); c.R != 0xc0 || c.A != 255 {
		t.Errorf("in der Kurvenfläche: %v", c)
	}
}

func TestUnsupported(t *testing.T) {
	for _, svg := range []string{
		`<svg viewBox="0 0 1 1"><ellipse/></svg>`,
		`<svg viewBox="0 0 1 1"><rect transform="rotate(4)"/></svg>`,
		`<svg viewBox="0 0 1 1"><path d="M0 0 A1 1 0 0 1 1 1"/></svg>`,
		`<svg viewBox="0 0 1 1"><rect fill="red"/></svg>`,
		`<g/>`,
	} {
		if _, err := Render([]byte(svg), 16); err == nil {
			t.Errorf("kein Fehler für %s", svg)
		} else if !strings.Contains(err.Error(), "unterstützt") && !strings.Contains(err.Error(), "svg") {
			t.Logf("%s -> %v", svg, err)
		}
	}
}
