package main

// Zeichen -> Tasten: Layouttabellen und der Ablauf eines Tastendrucks, für alle
// Plattformen. Die Tastennummern sind Linux-Keycodes. Die ersten 88 davon sind
// zugleich die PC-Scancodes, mit denen Windows tippt (input_windows.go) – die
// Tabellen gelten deshalb unverändert für beide.

import (
	"fmt"
	"time"
)

// Ereignistypen wie bei Linux-uinput. vkbd mit emit/syn/Close liefert jede
// Plattform selbst (typer_linux.go, input_windows.go).
const (
	evSyn     = 0x00
	evKey     = 0x01
	synReport = 0

	keyTab       = 15
	keyEnter     = 28
	keyLeftShift = 42
	keySpace     = 57
	key102nd     = 86 // <>| auf deutschen Tastaturen
	keyRightAlt  = 100
)

// tap drückt eine Taste inkl. Modifier. Modifier gehen separat und mit kurzer
// Pause raus, damit noVNC/WebMKS sie sicher vor der eigentlichen Taste sehen.
func (k *vkbd) tap(code uint16, mods []uint16) error {
	for _, m := range mods {
		if err := k.emit(evKey, m, 1); err != nil {
			return err
		}
	}
	if len(mods) > 0 {
		k.syn()
		time.Sleep(k.hold)
	}
	if err := k.emit(evKey, code, 1); err != nil {
		return err
	}
	k.syn()
	time.Sleep(k.hold)
	k.emit(evKey, code, 0)
	k.syn()
	if len(mods) > 0 {
		time.Sleep(k.hold)
		for i := len(mods) - 1; i >= 0; i-- {
			k.emit(evKey, mods[i], 0)
		}
		k.syn()
	}
	return nil
}

// releaseMods löst Shift/AltGr sicherheitshalber (z.B. nach Abbruch).
func (k *vkbd) releaseMods() {
	k.emit(evKey, keyLeftShift, 0)
	k.emit(evKey, keyRightAlt, 0)
	k.syn()
}

func (k *vkbd) typeStroke(s stroke, deadSpace bool) error {
	var mods []uint16
	if s.shift {
		mods = append(mods, keyLeftShift)
	}
	if s.altgr {
		mods = append(mods, keyRightAlt)
	}
	if err := k.tap(s.code, mods); err != nil {
		return err
	}
	if s.dead && deadSpace {
		time.Sleep(k.hold)
		return k.tap(keySpace, nil)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Layouts: Zeichen -> Linux-Keycode + Modifier
// ---------------------------------------------------------------------------

type stroke struct {
	code  uint16
	shift bool
	altgr bool
	dead  bool // Tottaste: danach Leertaste, damit das Zeichen selbst erscheint
}

var usLetters = map[rune]uint16{
	'q': 16, 'w': 17, 'e': 18, 'r': 19, 't': 20, 'y': 21, 'u': 22, 'i': 23, 'o': 24, 'p': 25,
	'a': 30, 's': 31, 'd': 32, 'f': 33, 'g': 34, 'h': 35, 'j': 36, 'k': 37, 'l': 38,
	'z': 44, 'x': 45, 'c': 46, 'v': 47, 'b': 48, 'n': 49, 'm': 50,
}

func buildLayout(name string) (map[rune]stroke, error) {
	m := map[rune]stroke{}
	plain := func(r rune, c uint16) { m[r] = stroke{code: c} }
	shift := func(r rune, c uint16) { m[r] = stroke{code: c, shift: true} }
	altgr := func(r rune, c uint16) { m[r] = stroke{code: c, altgr: true} }

	letters := map[rune]uint16{}
	for r, c := range usLetters {
		letters[r] = c
	}
	if name == "de" {
		letters['y'], letters['z'] = 44, 21 // QWERTZ
	}
	for r, c := range letters {
		plain(r, c)
		shift(r-'a'+'A', c)
	}
	plain('0', 11)
	for i := 1; i <= 9; i++ {
		plain(rune('0'+i), uint16(1+i))
	}
	plain(' ', keySpace)
	plain('\t', keyTab)
	plain('\n', keyEnter)

	switch name {
	case "us":
		for i, r := range []rune("!@#$%^&*()") {
			shift(r, uint16(2+i))
		}
		for _, x := range []struct {
			n, s rune
			c    uint16
		}{
			{'-', '_', 12}, {'=', '+', 13}, {'[', '{', 26}, {']', '}', 27},
			{';', ':', 39}, {'\'', '"', 40}, {'`', '~', 41}, {'\\', '|', 43},
			{',', '<', 51}, {'.', '>', 52}, {'/', '?', 53},
		} {
			plain(x.n, x.c)
			shift(x.s, x.c)
		}
	case "de":
		// []rune statt string: range über einen String liefert Byte-Positionen,
		// und "§" ist in UTF-8 zwei Bytes lang.
		for i, r := range []rune("!\"§$%&/()=") {
			shift(r, uint16(2+i))
		}
		altgr('²', 3)
		altgr('³', 4)
		altgr('{', 8)
		altgr('[', 9)
		altgr(']', 10)
		altgr('}', 11)
		plain('ß', 12)
		shift('?', 12)
		altgr('\\', 12)
		m['´'] = stroke{code: 13, dead: true}
		m['`'] = stroke{code: 13, shift: true, dead: true}
		m['^'] = stroke{code: 41, dead: true}
		shift('°', 41)
		plain('ü', 26)
		shift('Ü', 26)
		plain('+', 27)
		shift('*', 27)
		altgr('~', 27)
		plain('ö', 39)
		shift('Ö', 39)
		plain('ä', 40)
		shift('Ä', 40)
		plain('#', 43)
		shift('\'', 43)
		plain('<', key102nd)
		shift('>', key102nd)
		altgr('|', key102nd)
		plain(',', 51)
		shift(';', 51)
		plain('.', 52)
		shift(':', 52)
		plain('-', 53)
		shift('_', 53)
		altgr('@', 16)
		altgr('€', 18)
		altgr('µ', 50)
	default:
		return nil, fmt.Errorf("unbekanntes Layout %q (de|us)", name)
	}
	return m, nil
}

// toStrokes übersetzt den Text; bad enthält die 1-basierten Positionen
// nicht tippbarer Zeichen.
func toStrokes(text string, layout map[rune]stroke) (strokes []stroke, bad []int) {
	pos := 0
	for _, r := range text {
		pos++
		if r == '\r' {
			continue
		}
		s, ok := layout[r]
		if !ok {
			bad = append(bad, pos)
			continue
		}
		strokes = append(strokes, s)
	}
	return
}
