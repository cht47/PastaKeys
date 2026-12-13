// Package svgraster zeichnet die SVG-Symbole von PastaKeys (icons.go) als Bild –
// für Windows, das SVG weder im Infobereich noch als Programmsymbol kennt. Nur
// Standardbibliothek, keine fremden Module.
//
// Er kann genau das, was die Symbole benutzen: svg mit viewBox, g, rect (rx),
// circle und path (M L H V C S Z, auch relativ) mit fill, stroke und stroke-width.
// Linien haben immer runde Enden und Ecken, Flächen die Regel "nonzero". Alles
// andere ist ein Fehler, damit eine Änderung am Symbol nicht unbemerkt falsch
// aussieht.
package svgraster

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
)

type pt struct{ x, y float64 }

// polyline ist ein Linienzug (in Bildpunkten); closed = Z.
type polyline struct {
	pts    []pt
	closed bool
}

type style struct {
	fill, stroke       color.NRGBA
	hasFill, hasStroke bool
	strokeWidth        float64
}

type renderer struct {
	size   int
	ss     int       // Abtastpunkte je Pixel und Richtung (Kantenglättung)
	acc    []float64 // Ergebnis, vormultipliziertes RGBA je Pixel
	cov    []float64 // Deckung der aktuellen Form je Pixel (0…1)
	scale  float64
	ox, oy float64 // viewBox-Ursprung
}

// Render zeichnet das SVG in ein Bild size×size (transparenter Hintergrund).
func Render(svg []byte, size int) (*image.NRGBA, error) {
	if size < 1 || size > 1024 {
		return nil, fmt.Errorf("Größe %d nicht unterstützt", size)
	}
	r := &renderer{size: size, ss: 8, acc: make([]float64, size*size*4), cov: make([]float64, size*size), scale: 1}
	if size > 64 {
		r.ss = 4
	}
	dec := xml.NewDecoder(bytes.NewReader(svg))
	stack := []style{{hasFill: true, fill: color.NRGBA{A: 255}, strokeWidth: 1}}
	sawRoot := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			st, attrs, err := applyStyle(stack[len(stack)-1], t.Attr)
			if err != nil {
				return nil, fmt.Errorf("<%s>: %w", t.Name.Local, err)
			}
			stack = append(stack, st)
			if !sawRoot {
				if t.Name.Local != "svg" {
					return nil, fmt.Errorf("kein <svg> am Anfang")
				}
				sawRoot = true
				if err := r.viewBox(attrs); err != nil {
					return nil, err
				}
				continue
			}
			var shape []polyline
			switch t.Name.Local {
			case "g":
				continue
			case "rect":
				shape, err = r.rect(attrs)
			case "circle":
				shape, err = r.circle(attrs)
			case "path":
				shape, err = r.path(attrs["d"])
			default:
				return nil, fmt.Errorf("Element <%s> wird nicht unterstützt", t.Name.Local)
			}
			if err != nil {
				return nil, fmt.Errorf("<%s>: %w", t.Name.Local, err)
			}
			if st.hasFill {
				r.fill(shape)
				r.composite(st.fill)
			}
			if st.hasStroke && st.strokeWidth > 0 {
				r.strokeLines(shape, st.strokeWidth*r.scale/2)
				r.composite(st.stroke)
			}
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		}
	}
	if !sawRoot {
		return nil, fmt.Errorf("kein <svg> gefunden")
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for i := 0; i < size*size; i++ {
		a := r.acc[i*4+3]
		if a <= 0 {
			continue
		}
		for c := 0; c < 3; c++ {
			img.Pix[i*4+c] = uint8(math.Round(math.Min(255, r.acc[i*4+c]/a*255)))
		}
		img.Pix[i*4+3] = uint8(math.Round(math.Min(1, a) * 255))
	}
	return img, nil
}

// ---------------------------------------------------------------------------
// Attribute
// ---------------------------------------------------------------------------

var geometryAttrs = map[string]bool{
	"xmlns": true, "width": true, "height": true, "viewBox": true,
	"x": true, "y": true, "rx": true, "cx": true, "cy": true, "r": true, "d": true,
}

func applyStyle(st style, attrs []xml.Attr) (style, map[string]string, error) {
	m := map[string]string{}
	for _, a := range attrs {
		name := a.Name.Local
		if a.Name.Space == "xmlns" || name == "xmlns" {
			continue
		}
		v := strings.TrimSpace(a.Value)
		switch name {
		case "fill":
			c, ok, err := parseColor(v)
			if err != nil {
				return st, nil, err
			}
			st.fill, st.hasFill = c, ok
		case "stroke":
			c, ok, err := parseColor(v)
			if err != nil {
				return st, nil, err
			}
			st.stroke, st.hasStroke = c, ok
		case "stroke-width":
			w, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return st, nil, fmt.Errorf("stroke-width %q", v)
			}
			st.strokeWidth = w
		case "stroke-linecap", "stroke-linejoin":
			// immer rund gezeichnet
		default:
			if !geometryAttrs[name] {
				return st, nil, fmt.Errorf("Attribut %q wird nicht unterstützt", name)
			}
			m[name] = v
		}
	}
	return st, m, nil
}

func parseColor(v string) (color.NRGBA, bool, error) {
	switch v {
	case "none":
		return color.NRGBA{}, false, nil
	case "black":
		return color.NRGBA{A: 255}, true, nil
	case "white":
		return color.NRGBA{255, 255, 255, 255}, true, nil
	}
	if strings.HasPrefix(v, "#") {
		h := v[1:]
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		if n, err := strconv.ParseUint(h, 16, 32); err == nil && len(h) == 6 {
			return color.NRGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}, true, nil
		}
	}
	return color.NRGBA{}, false, fmt.Errorf("Farbe %q wird nicht unterstützt", v)
}

func num(attrs map[string]string, name string) (float64, error) {
	v, ok := attrs[name]
	if !ok {
		return 0, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, fmt.Errorf("%s=%q", name, v)
	}
	return f, nil
}

func (r *renderer) viewBox(attrs map[string]string) error {
	vb := strings.Fields(strings.ReplaceAll(attrs["viewBox"], ",", " "))
	if len(vb) == 0 {
		w, err := num(attrs, "width")
		if err != nil || w <= 0 {
			return fmt.Errorf("<svg> braucht viewBox oder width")
		}
		r.scale = float64(r.size) / w
		return nil
	}
	if len(vb) != 4 {
		return fmt.Errorf("viewBox %q", attrs["viewBox"])
	}
	var f [4]float64
	for i, s := range vb {
		var err error
		if f[i], err = strconv.ParseFloat(s, 64); err != nil {
			return fmt.Errorf("viewBox %q", attrs["viewBox"])
		}
	}
	if f[2] <= 0 || f[3] <= 0 {
		return fmt.Errorf("viewBox %q", attrs["viewBox"])
	}
	r.ox, r.oy = f[0], f[1]
	r.scale = float64(r.size) / math.Max(f[2], f[3])
	return nil
}

// tr rechnet SVG-Koordinaten in Bildpunkte um.
func (r *renderer) tr(x, y float64) pt { return pt{(x - r.ox) * r.scale, (y - r.oy) * r.scale} }

// segs: wie viele Teilstücke ein Bogen/eine Kurve der Länge l (Bildpunkte) braucht.
func segs(l float64) int {
	n := int(math.Ceil(l / 1.5))
	return max(4, min(n, 256))
}

// ---------------------------------------------------------------------------
// Formen -> Linienzüge
// ---------------------------------------------------------------------------

func (r *renderer) rect(a map[string]string) ([]polyline, error) {
	var v [5]float64
	for i, n := range []string{"x", "y", "width", "height", "rx"} {
		var err error
		if v[i], err = num(a, n); err != nil {
			return nil, err
		}
	}
	x, y, w, h, rx := v[0], v[1], v[2], v[3], math.Min(v[4], math.Min(v[2], v[3])/2)
	if w <= 0 || h <= 0 {
		return nil, nil
	}
	var p polyline
	p.closed = true
	if rx <= 0 {
		p.pts = []pt{r.tr(x, y), r.tr(x+w, y), r.tr(x+w, y+h), r.tr(x, y+h)}
		return []polyline{p}, nil
	}
	n := segs(rx * r.scale * math.Pi / 2)
	corner := func(cx, cy, a0 float64) {
		for i := 0; i <= n; i++ {
			a := a0 + float64(i)/float64(n)*math.Pi/2
			p.pts = append(p.pts, r.tr(cx+rx*math.Cos(a), cy+rx*math.Sin(a)))
		}
	}
	corner(x+w-rx, y+rx, -math.Pi/2)
	corner(x+w-rx, y+h-rx, 0)
	corner(x+rx, y+h-rx, math.Pi/2)
	corner(x+rx, y+rx, math.Pi)
	return []polyline{p}, nil
}

func (r *renderer) circle(a map[string]string) ([]polyline, error) {
	var v [3]float64
	for i, n := range []string{"cx", "cy", "r"} {
		var err error
		if v[i], err = num(a, n); err != nil {
			return nil, err
		}
	}
	if v[2] <= 0 {
		return nil, nil
	}
	n := max(16, segs(2*math.Pi*v[2]*r.scale))
	p := polyline{closed: true}
	for i := 0; i < n; i++ {
		ang := 2 * math.Pi * float64(i) / float64(n)
		p.pts = append(p.pts, r.tr(v[0]+v[2]*math.Cos(ang), v[1]+v[2]*math.Sin(ang)))
	}
	return []polyline{p}, nil
}

// path versteht M L H V C S Z (groß = absolut, klein = relativ).
func (r *renderer) path(d string) ([]polyline, error) {
	toks, err := tokenize(d)
	if err != nil {
		return nil, err
	}
	var out []polyline
	var cur *polyline
	var x, y, sx, sy float64 // aktueller Punkt, Anfang des Teilpfads (SVG-Koordinaten)
	var c2x, c2y float64     // zweiter Kontrollpunkt der letzten Kurve (für S)
	lastCurve := false
	i := 0
	var cmd byte
	nums := func(n int) ([]float64, error) {
		if i+n > len(toks) {
			return nil, fmt.Errorf("Pfad: zu wenige Zahlen nach %c", cmd)
		}
		v := make([]float64, n)
		for j := 0; j < n; j++ {
			if toks[i+j].cmd != 0 {
				return nil, fmt.Errorf("Pfad: zu wenige Zahlen nach %c", cmd)
			}
			v[j] = toks[i+j].v
		}
		i += n
		return v, nil
	}
	lineTo := func(nx, ny float64) {
		if cur == nil {
			out = append(out, polyline{pts: []pt{r.tr(x, y)}})
			cur = &out[len(out)-1]
		}
		cur.pts = append(cur.pts, r.tr(nx, ny))
		x, y = nx, ny
	}
	for i < len(toks) {
		if toks[i].cmd != 0 {
			cmd = toks[i].cmd
			i++
		} else if cmd == 0 {
			return nil, fmt.Errorf("Pfad beginnt nicht mit einem Befehl")
		}
		rel := cmd >= 'a'
		bx, by := 0.0, 0.0
		if rel {
			bx, by = x, y
		}
		curve := false
		switch cmd | 0x20 { // klein geschrieben
		case 'm':
			v, err := nums(2)
			if err != nil {
				return nil, err
			}
			x, y = bx+v[0], by+v[1]
			sx, sy = x, y
			out = append(out, polyline{pts: []pt{r.tr(x, y)}})
			cur = &out[len(out)-1]
			// weitere Zahlenpaare nach M sind Linien
			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		case 'l':
			v, err := nums(2)
			if err != nil {
				return nil, err
			}
			lineTo(bx+v[0], by+v[1])
		case 'h':
			v, err := nums(1)
			if err != nil {
				return nil, err
			}
			lineTo(bx+v[0], y)
		case 'v':
			v, err := nums(1)
			if err != nil {
				return nil, err
			}
			lineTo(x, by+v[0])
		case 'c', 's':
			var x1, y1, x2, y2, ex, ey float64
			if cmd|0x20 == 'c' {
				v, err := nums(6)
				if err != nil {
					return nil, err
				}
				x1, y1, x2, y2, ex, ey = bx+v[0], by+v[1], bx+v[2], by+v[3], bx+v[4], by+v[5]
			} else {
				v, err := nums(4)
				if err != nil {
					return nil, err
				}
				x1, y1 = x, y
				if lastCurve { // Spiegelung des letzten Kontrollpunkts
					x1, y1 = 2*x-c2x, 2*y-c2y
				}
				x2, y2, ex, ey = bx+v[0], by+v[1], bx+v[2], by+v[3]
			}
			x0, y0 := x, y
			l := (math.Hypot(x1-x0, y1-y0) + math.Hypot(x2-x1, y2-y1) + math.Hypot(ex-x2, ey-y2)) * r.scale
			n := segs(l)
			for k := 1; k <= n; k++ {
				t := float64(k) / float64(n)
				u := 1 - t
				px := u*u*u*x0 + 3*u*u*t*x1 + 3*u*t*t*x2 + t*t*t*ex
				py := u*u*u*y0 + 3*u*u*t*y1 + 3*u*t*t*y2 + t*t*t*ey
				lineTo(px, py)
			}
			c2x, c2y = x2, y2
			curve = true
		case 'z':
			if cur != nil {
				cur.closed = true
			}
			cur = nil
			x, y = sx, sy
		default:
			return nil, fmt.Errorf("Pfadbefehl %c wird nicht unterstützt", cmd)
		}
		lastCurve = curve
	}
	return out, nil
}

type token struct {
	cmd byte // 0 = Zahl
	v   float64
}

func tokenize(d string) ([]token, error) {
	var out []token
	for i := 0; i < len(d); {
		c := d[i]
		switch {
		case c == ' ' || c == ',' || c == '\t' || c == '\n' || c == '\r':
			i++
		case strings.IndexByte("MmLlHhVvCcSsZz", c) >= 0:
			out = append(out, token{cmd: c})
			i++
		case strings.IndexByte("AaQqTt", c) >= 0:
			return nil, fmt.Errorf("Pfadbefehl %c wird nicht unterstützt", c)
		default:
			j := i
			if d[j] == '-' || d[j] == '+' {
				j++
			}
			dot := false
			for j < len(d) && (d[j] >= '0' && d[j] <= '9' || d[j] == '.' && !dot) {
				dot = dot || d[j] == '.'
				j++
			}
			if j < len(d) && (d[j] == 'e' || d[j] == 'E') {
				j++
				if j < len(d) && (d[j] == '-' || d[j] == '+') {
					j++
				}
				for j < len(d) && d[j] >= '0' && d[j] <= '9' {
					j++
				}
			}
			v, err := strconv.ParseFloat(d[i:j], 64)
			if err != nil || j == i {
				return nil, fmt.Errorf("Pfad: unerwartetes Zeichen %q", d[i:min(i+10, len(d))])
			}
			out = append(out, token{v: v})
			i = j
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Zeichnen
// ---------------------------------------------------------------------------

// fill: Deckung der Fläche (alle Linienzüge geschlossen, Regel nonzero) mit
// Abtastzeilen.
func (r *renderer) fill(shape []polyline) {
	type edge struct{ x0, y0, x1, y1 float64 }
	var edges []edge
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, p := range shape {
		n := len(p.pts)
		for k := 0; k < n; k++ {
			a, b := p.pts[k], p.pts[(k+1)%n]
			if a.y == b.y {
				continue
			}
			edges = append(edges, edge{a.x, a.y, b.x, b.y})
			minY, maxY = math.Min(minY, math.Min(a.y, b.y)), math.Max(maxY, math.Max(a.y, b.y))
		}
	}
	if len(edges) == 0 {
		return
	}
	ss := float64(r.ss)
	weight := 1 / (ss * ss)
	type cross struct {
		x   float64
		dir int
	}
	var xs []cross
	sy0 := max(0, int(math.Floor(minY*ss)))
	sy1 := min(r.size*r.ss-1, int(math.Ceil(maxY*ss)))
	for sy := sy0; sy <= sy1; sy++ {
		y := (float64(sy) + 0.5) / ss
		xs = xs[:0]
		for _, e := range edges {
			lo, hi, dir := e.y0, e.y1, 1
			if lo > hi {
				lo, hi, dir = hi, lo, -1
			}
			if y < lo || y >= hi {
				continue
			}
			t := (y - e.y0) / (e.y1 - e.y0)
			xs = append(xs, cross{e.x0 + t*(e.x1-e.x0), dir})
		}
		sort.Slice(xs, func(a, b int) bool { return xs[a].x < xs[b].x })
		row := (sy / r.ss) * r.size
		wind := 0
		for k := 0; k+1 < len(xs); k++ {
			wind += xs[k].dir
			if wind == 0 {
				continue
			}
			// Abtastspalten mit Mitte in [xa, xb)
			sx0 := max(0, int(math.Ceil(xs[k].x*ss-0.5)))
			sx1 := min(r.size*r.ss, int(math.Ceil(xs[k+1].x*ss-0.5)))
			for sx := sx0; sx < sx1; sx++ {
				r.cov[row+sx/r.ss] += weight
			}
		}
	}
}

// strokeLines: Deckung der Linien mit halber Breite hw (runde Enden und Ecken:
// ein Abtastpunkt gehört dazu, wenn er höchstens hw von einem Teilstück entfernt ist).
func (r *renderer) strokeLines(shape []polyline, hw float64) {
	type seg struct{ a, b pt }
	var segsList []seg
	for _, p := range shape {
		for k := 0; k+1 < len(p.pts); k++ {
			segsList = append(segsList, seg{p.pts[k], p.pts[k+1]})
		}
		if p.closed && len(p.pts) > 2 {
			segsList = append(segsList, seg{p.pts[len(p.pts)-1], p.pts[0]})
		}
		if len(p.pts) == 1 {
			segsList = append(segsList, seg{p.pts[0], p.pts[0]})
		}
	}
	if len(segsList) == 0 {
		return
	}
	ss, fs := r.ss, float64(r.ss)
	lim := r.size*ss - 1
	// Abtastraster nur über dem Bereich der Linien
	bx0, by0, bx1, by1 := lim, lim, 0, 0
	type box struct{ x0, y0, x1, y1 int }
	boxes := make([]box, len(segsList))
	for k, s := range segsList {
		b := box{
			max(0, int(math.Floor((math.Min(s.a.x, s.b.x)-hw)*fs))),
			max(0, int(math.Floor((math.Min(s.a.y, s.b.y)-hw)*fs))),
			min(lim, int(math.Ceil((math.Max(s.a.x, s.b.x)+hw)*fs))),
			min(lim, int(math.Ceil((math.Max(s.a.y, s.b.y)+hw)*fs))),
		}
		boxes[k] = b
		bx0, by0, bx1, by1 = min(bx0, b.x0), min(by0, b.y0), max(bx1, b.x1), max(by1, b.y1)
	}
	if bx1 < bx0 || by1 < by0 {
		return
	}
	gw := bx1 - bx0 + 1
	hit := make([]bool, gw*(by1-by0+1)) // Abtastpunkte, die schon zählen
	hw2 := hw * hw
	weight := 1 / (fs * fs)
	for k, s := range segsList {
		b := boxes[k]
		dx, dy := s.b.x-s.a.x, s.b.y-s.a.y
		l2 := dx*dx + dy*dy
		for sy := b.y0; sy <= b.y1; sy++ {
			py := (float64(sy) + 0.5) / fs
			for sx := b.x0; sx <= b.x1; sx++ {
				key := (sy-by0)*gw + sx - bx0
				if hit[key] {
					continue
				}
				px := (float64(sx) + 0.5) / fs
				t := 0.0
				if l2 > 0 {
					t = math.Max(0, math.Min(1, ((px-s.a.x)*dx+(py-s.a.y)*dy)/l2))
				}
				ex, ey := px-(s.a.x+t*dx), py-(s.a.y+t*dy)
				if ex*ex+ey*ey <= hw2 {
					hit[key] = true
					r.cov[(sy/ss)*r.size+sx/ss] += weight
				}
			}
		}
	}
}

// composite legt die aktuelle Deckung in Farbe c über das Bild und setzt sie zurück.
func (r *renderer) composite(c color.NRGBA) {
	ca := float64(c.A) / 255
	cr, cg, cb := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	for i, cov := range r.cov {
		if cov <= 0 {
			continue
		}
		a := math.Min(1, cov) * ca
		p := r.acc[i*4 : i*4+4]
		p[0] = cr*a + p[0]*(1-a)
		p[1] = cg*a + p[1]*(1-a)
		p[2] = cb*a + p[2]*(1-a)
		p[3] = a + p[3]*(1-a)
		r.cov[i] = 0
	}
}
