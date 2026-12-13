package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Ctrl  bool   `json:"ctrl"`
	Shift bool   `json:"shift"`
	Alt   bool   `json:"alt"`
	Super bool   `json:"super"`
	Key   string `json:"key"` // GNOME-Tastenname, z.B. "v", "F9", "Insert" (auch unter Windows)

	AbortCtrlC     bool   `json:"abort_ctrl_c"`
	ClearClipboard bool   `json:"clear_clipboard"`
	PressEnter     bool   `json:"press_enter"`
	DeadKeySpace   bool   `json:"dead_key_space"`
	Notifications  bool   `json:"notifications"`
	Layout         string `json:"layout"`
	WaitMs         int    `json:"wait_ms"`
	DelayMs        int    `json:"delay_ms"`
	HoldMs         int    `json:"hold_ms"`
}

func defaultConfig() Config {
	return Config{
		Ctrl: true, Shift: true, Key: "v",
		AbortCtrlC: true, ClearClipboard: true, DeadKeySpace: true, Notifications: true,
		Layout: "de", WaitMs: 3000, DelayMs: 50, HoldMs: 15,
	}
}

func configPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(dir, "pastakeys", "config.json")
}

func loadConfig() Config {
	c := defaultConfig()
	if b, err := os.ReadFile(configPath()); err == nil {
		_ = json.Unmarshal(b, &c) // fehlende Felder behalten ihre Defaults
	}
	return c
}

func (c Config) save() error {
	p := configPath()
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// ---------------------------------------------------------------------------
// Tasten für den Hotkey
// ---------------------------------------------------------------------------

type keyChoice struct{ gnome, label string }

func keyChoices() []keyChoice {
	var k []keyChoice
	for r := 'a'; r <= 'z'; r++ {
		k = append(k, keyChoice{string(r), strings.ToUpper(string(r))})
	}
	for r := '0'; r <= '9'; r++ {
		k = append(k, keyChoice{string(r), string(r)})
	}
	for i := 1; i <= 12; i++ {
		f := fmt.Sprintf("F%d", i)
		k = append(k, keyChoice{f, f})
	}
	k = append(k, keyChoice{"Insert", "Einfg"}, keyChoice{"Pause", "Pause"})
	return k
}

func keyLabels() []string {
	var l []string
	for _, k := range keyChoices() {
		l = append(l, k.label)
	}
	return l
}

func keyLabel(gnome string) string {
	for _, k := range keyChoices() {
		if k.gnome == gnome {
			return k.label
		}
	}
	return ""
}

func keyFromLabel(label string) string {
	for _, k := range keyChoices() {
		if k.label == label {
			return k.gnome
		}
	}
	return ""
}

func (c Config) GnomeBinding() string {
	var b strings.Builder
	if c.Ctrl {
		b.WriteString("<Control>")
	}
	if c.Shift {
		b.WriteString("<Shift>")
	}
	if c.Alt {
		b.WriteString("<Alt>")
	}
	if c.Super {
		b.WriteString("<Super>")
	}
	b.WriteString(c.Key)
	return b.String()
}

func (c Config) HotkeyLabel() string {
	var p []string
	if c.Ctrl {
		p = append(p, "Strg")
	}
	if c.Shift {
		p = append(p, "Shift")
	}
	if c.Alt {
		p = append(p, "Alt")
	}
	if c.Super {
		p = append(p, superLabel)
	}
	p = append(p, keyLabel(c.Key))
	return strings.Join(p, "+")
}

func (c Config) validate() error {
	if keyLabel(c.Key) == "" {
		return errors.New("Bitte eine Taste für die Tastenkombination wählen")
	}
	single := len(c.Key) == 1
	noMods := !c.Ctrl && !c.Shift && !c.Alt && !c.Super
	if noMods && single {
		return errors.New("Buchstaben und Ziffern brauchen mindestens eine Zusatztaste (Strg, Shift, Alt oder " + superLabel + ")")
	}
	if c.Shift && !c.Ctrl && !c.Alt && !c.Super && single {
		return errors.New("Nur Shift + Buchstabe würde normales Großschreiben blockieren")
	}
	if c.Ctrl && !c.Shift && !c.Alt && !c.Super && strings.Contains("cvxazy", c.Key) {
		return fmt.Errorf("Strg+%s ist schon belegt (Kopieren/Einfügen/…) – bitte eine andere Kombination wählen", strings.ToUpper(c.Key))
	}
	if err := reservedHotkey(c); err != nil { // was das Betriebssystem selbst belegt
		return err
	}
	if c.Layout != "de" && c.Layout != "us" {
		return errors.New("Unbekanntes Tastaturlayout")
	}
	return nil
}
