package main

import (
	"runtime"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

// Die Strukturen müssen byte-genau zu Windows passen, sonst lehnt Windows sie ab
// oder liest Unsinn.
func TestWin32StructSizes(t *testing.T) {
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("Größen gelten für 64 Bit")
	}
	for name, got := range map[string]uintptr{
		"NOTIFYICONDATAW": unsafe.Sizeof(notifyIconData{}),
		"INPUT":           unsafe.Sizeof(input{}),
		"MSG":             unsafe.Sizeof(msg{}),
		"WNDCLASSEXW":     unsafe.Sizeof(wndClassEx{}),
		"MONITORINFO":     unsafe.Sizeof(monitorInfo{}),
		"PAINTSTRUCT":     unsafe.Sizeof(paintStruct{}),
	} {
		want := map[string]uintptr{"NOTIFYICONDATAW": 976, "INPUT": 40, "MSG": 48, "WNDCLASSEXW": 80, "MONITORINFO": 40, "PAINTSTRUCT": 72}[name]
		if got != want {
			t.Errorf("%s: %d Byte, erwartet %d", name, got, want)
		}
	}
	if off := unsafe.Offsetof(notifyIconData{}.HBalloonIcon); off != 968 {
		t.Errorf("NOTIFYICONDATAW.hBalloonIcon bei %d, erwartet 968", off)
	}
	if off := unsafe.Offsetof(input{}.Ki); off != 8 {
		t.Errorf("INPUT.ki bei %d, erwartet 8", off)
	}
}

// Jede Taste aus beiden Layouts (und die Modifier) muss einen Scancode haben.
func TestScanCodesForLayouts(t *testing.T) {
	for _, name := range []string{"de", "us"} {
		layout, err := buildLayout(name)
		if err != nil {
			t.Fatal(err)
		}
		for r, s := range layout {
			if _, _, ok := scanCode(s.code); !ok {
				t.Errorf("%s: %q (Taste %d) hat keinen Scancode", name, r, s.code)
			}
		}
	}
	for _, c := range []uint16{keyLeftShift, keyRightAlt, keySpace, keyEnter, keyTab} {
		if _, _, ok := scanCode(c); !ok {
			t.Errorf("Taste %d hat keinen Scancode", c)
		}
	}
	if scan, ext, _ := scanCode(keyRightAlt); scan != 0x38 || !ext {
		t.Errorf("AltGr = %#x ext=%v, erwartet 0x38 mit E0", scan, ext)
	}
	if scan, ext, _ := scanCode(30); scan != 0x1E || ext { // A
		t.Errorf("A = %#x ext=%v", scan, ext)
	}
}

func TestHotkeyKeys(t *testing.T) {
	for _, k := range keyChoices() {
		if _, ok := vkFor(k.gnome); !ok {
			t.Errorf("Taste %q hat keinen Virtual-Key", k.gnome)
		}
	}
	for key, want := range map[string]uint32{"v": 'V', "0": '0', "F1": 0x70, "F12": 0x7B, "Insert": 0x2D, "Pause": 0x13} {
		if got, _ := vkFor(key); got != want {
			t.Errorf("vkFor(%q) = %#x, erwartet %#x", key, got, want)
		}
	}
	c := Config{Ctrl: true, Shift: true, Key: "v"}
	if m := hotkeyMods(c); m != modControl|modShift|modNoRepeat {
		t.Errorf("Modifier %#x", m)
	}
}

func TestWindowsReservedHotkeys(t *testing.T) {
	base := defaultConfig()
	for _, c := range []struct {
		mod  func(*Config)
		want string // "" = gültig
	}{
		{func(c *Config) {}, ""},
		{func(c *Config) { *c = Config{Super: true, Key: "v", Layout: "de"} }, "Zwischenablageverlauf"},
		{func(c *Config) { *c = Config{Key: "F12", Layout: "de"} }, "Debugger"},
		{func(c *Config) { *c = Config{Alt: true, Key: "F4", Layout: "de"} }, "Alt+F4"},
		{func(c *Config) { *c = Config{Ctrl: true, Super: true, Key: "v", Layout: "de"} }, ""},
		{func(c *Config) { *c = Config{Key: "F9", Layout: "de"} }, ""},
		{func(c *Config) { *c = Config{Key: "v", Layout: "de"} }, "Win)"}, // Text nennt die Windows-Taste
	} {
		cfg := base
		c.mod(&cfg)
		err := cfg.validate()
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: unerwarteter Fehler %v", cfg.HotkeyLabel(), err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: Fehler %v, erwartet %q", cfg.HotkeyLabel(), err, c.want)
		}
	}
	if l := (Config{Ctrl: true, Super: true, Key: "F9"}).HotkeyLabel(); l != "Strg+Win+F9" {
		t.Errorf("HotkeyLabel = %q", l)
	}
}

// Autostart gegen einen eigenen Testschlüssel in HKCU.
func TestAutostartRegistry(t *testing.T) {
	oldRun, oldApproved := runKeyPath, approvedKeyPath
	runKeyPath, approvedKeyPath = `Software\PastaKeysTest\Run`, `Software\PastaKeysTest\StartupApproved`
	t.Cleanup(func() {
		_ = regDelete(runKeyPath, runValueName)
		_ = regDelete(approvedKeyPath, runValueName)
		deleteKey := modAdvapi32.NewProc("RegDeleteKeyW")
		for _, k := range []string{runKeyPath, approvedKeyPath, `Software\PastaKeysTest`} {
			deleteKey.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(w16(k))))
		}
		runKeyPath, approvedKeyPath = oldRun, oldApproved
	})

	if autostartEnabled() {
		t.Fatal("anfangs eingeschaltet")
	}
	for _, on := range []bool{true, false, true} {
		if err := setAutostart(on); err != nil {
			t.Fatal(err)
		}
		if got := autostartEnabled(); got != on {
			t.Errorf("nach setAutostart(%v): %v", on, got)
		}
	}
	if v, _ := regGetString(runKeyPath, runValueName); !strings.HasSuffix(v, `" daemon`) || !strings.HasPrefix(v, `"`) {
		t.Errorf("Run-Eintrag %q", v)
	}
	// Im Task-Manager abgeschaltet (03 …) -> aus; erneutes Einschalten hebt das auf.
	if err := regSetBinaryForTest(approvedKeyPath, runValueName, []byte{3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if autostartEnabled() {
		t.Error("trotz Sperre im Task-Manager eingeschaltet")
	}
	if err := setAutostart(true); err != nil {
		t.Fatal(err)
	}
	if !autostartEnabled() {
		t.Error("Sperre nicht aufgehoben")
	}
}

func regSetBinaryForTest(path, name string, data []byte) error {
	var k syscall.Handle
	if r, _, _ := procRegCreateKeyExW.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(w16(path))),
		0, 0, 0, keySetValue, 0, uintptr(unsafe.Pointer(&k)), 0); r != 0 {
		return syscall.Errno(r)
	}
	defer syscall.RegCloseKey(k)
	if r, _, _ := procRegSetValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(w16(name))), 0, regBinary,
		uintptr(unsafe.Pointer(&data[0])), uintptr(len(data))); r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

func TestW16Helpers(t *testing.T) {
	var buf [8]uint16
	copyW16(buf[:], "PastaKeys – zu lang")
	if got := fromW16(&buf[0], len(buf)); got != "PastaKe" {
		t.Errorf("copyW16 gekürzt: %q", got)
	}
	copyW16(buf[:], "a\x00b")
	if got := fromW16(&buf[0], len(buf)); got != "ab" {
		t.Errorf("NUL entfernt: %q", got)
	}
}
