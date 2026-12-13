package main

// Was Tray-Menü und Einstellungsfenster auf allen Plattformen gemeinsam haben.
// Die Fenster selbst: ui_linux.* (GTK) bzw. ui_windows.go, settings_windows.go.

var layoutNames = []struct{ id, label string }{
	{"de", "Deutsch (QWERTZ)"},
	{"us", "US (QWERTY)"},
}

func typeLabel(cfg Config) string { return "Zwischenablage tippen (" + cfg.HotkeyLabel() + ")" }

// hotkeyHint ist der Hinweis unter der Tastenauswahl.
func hotkeyHint(c Config) string {
	if c.Key == "" {
		return "Bitte eine Taste wählen."
	}
	msg := "Gewählt: " + c.HotkeyLabel()
	if err := c.validate(); err != nil {
		return msg + "\n⚠ " + err.Error()
	}
	if c.GnomeBinding() == "<Control><Shift>v" {
		msg += "\n" + terminalPasteHint
	}
	return msg
}

// saveSettings prüft die Eingaben sofort (Fehler zurück) und übernimmt sie dann
// im Hintergrund – gsettings-Aufrufe dauern einen Moment. Das Ergebnis meldet
// ein Dialog.
func (d *daemon) saveSettings(nc Config, autostart bool) error {
	if err := nc.validate(); err != nil {
		return err
	}
	go func() {
		err := d.applyConfig(nc, autostart)
		uiDo(func() {
			if err != nil {
				uiMessage(true, "Nicht gespeichert", err.Error())
				return
			}
			uiMessage(false, "Gespeichert", "Einstellungen übernommen.\nTastenkombination: "+nc.HotkeyLabel())
		})
	}()
	return nil
}
