package main

import "testing"

// Die Tastaturreihen so, wie sie auf der Tastatur aufgedruckt sind –
// bewusst unabhängig davon, wie buildLayout die Tabelle aufbaut.
type keyRow struct {
	codes        []uint16
	plain, shift string
}

func checkRows(t *testing.T, layout map[rune]stroke, rows []keyRow) {
	t.Helper()
	for _, row := range rows {
		plain, shift := []rune(row.plain), []rune(row.shift)
		if len(plain) != len(row.codes) || len(shift) != len(row.codes) {
			t.Fatalf("Testtabelle kaputt: %q / %q", row.plain, row.shift)
		}
		for i, code := range row.codes {
			for _, c := range []struct {
				r     rune
				shift bool
			}{{plain[i], false}, {shift[i], true}} {
				if c.r == '·' { // Tottaste oder nicht belegt – separat geprüft
					continue
				}
				got, ok := layout[c.r]
				if !ok {
					t.Errorf("%q fehlt", c.r)
					continue
				}
				if got.code != code || got.shift != c.shift || got.altgr {
					t.Errorf("%q: Taste %d shift=%v altgr=%v, erwartet Taste %d shift=%v",
						c.r, got.code, got.shift, got.altgr, code, c.shift)
				}
			}
		}
	}
}

func seq(from, to uint16) []uint16 {
	var s []uint16
	for c := from; c <= to; c++ {
		s = append(s, c)
	}
	return s
}

// Keine zwei Zeichen dürfen auf dieselbe Tastenkombination fallen.
func checkUnique(t *testing.T, layout map[rune]stroke) {
	t.Helper()
	seen := map[stroke]rune{}
	for r, s := range layout {
		if o, dup := seen[s]; dup {
			t.Errorf("%q und %q liegen beide auf %+v", r, o, s)
		}
		seen[s] = r
	}
}

func TestLayoutDE(t *testing.T) {
	l, err := buildLayout("de")
	if err != nil {
		t.Fatal(err)
	}
	checkRows(t, l, []keyRow{
		{seq(2, 12), "1234567890ß", `!"§$%&/()=?`},
		{seq(16, 27), "qwertzuiopü+", "QWERTZUIOPÜ*"},
		{append(seq(30, 40), 43), "asdfghjklöä#", "ASDFGHJKLÖÄ'"},
		{append([]uint16{key102nd}, seq(44, 53)...), "<yxcvbnm,.-", ">YXCVBNM;:_"},
		{[]uint16{41}, "·", "°"},
	})
	for r, code := range map[rune]uint16{'²': 3, '³': 4, '{': 8, '[': 9, ']': 10, '}': 11,
		'\\': 12, '@': 16, '€': 18, '~': 27, '|': key102nd, 'µ': 50} {
		if s := l[r]; s.code != code || !s.altgr || s.shift {
			t.Errorf("%q: %+v, erwartet AltGr+Taste %d", r, s, code)
		}
	}
	for r, want := range map[rune]stroke{
		'^': {code: 41, dead: true},
		'´': {code: 13, dead: true},
		'`': {code: 13, shift: true, dead: true},
	} {
		if l[r] != want {
			t.Errorf("%q: %+v, erwartet %+v", r, l[r], want)
		}
	}
	checkUnique(t, l)
}

func TestLayoutUS(t *testing.T) {
	l, err := buildLayout("us")
	if err != nil {
		t.Fatal(err)
	}
	checkRows(t, l, []keyRow{
		{seq(2, 13), "1234567890-=", "!@#$%^&*()_+"},
		{seq(16, 27), "qwertyuiop[]", "QWERTYUIOP{}"},
		{append(seq(30, 41), 43), "asdfghjkl;'`\\", `ASDFGHJKL:"~|`},
		{seq(44, 53), "zxcvbnm,./", "ZXCVBNM<>?"},
	})
	checkUnique(t, l)
}

func TestToStrokesURL(t *testing.T) {
	l, _ := buildLayout("de")
	strokes, bad := toStrokes("https://code.claude.com/docs/en/desktop-linux", l)
	if len(bad) > 0 {
		t.Fatalf("nicht tippbar: %v", bad)
	}
	slash := stroke{code: 8, shift: true} // Shift+7
	n := 0
	for _, s := range strokes {
		if s == slash {
			n++
		}
	}
	if n != 5 {
		t.Errorf("%d Schrägstriche als Shift+7, erwartet 5", n)
	}
}
