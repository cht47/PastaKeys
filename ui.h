// Oberfläche von PastaKeys: Tray-Menü (libayatana-appindicator) und
// Einstellungsfenster (GTK3). Alle ui_*-Funktionen außer ui_idle laufen im
// GTK-Hauptthread; Go ruft sie über uiDo() dort auf.
#ifndef PASTAKEYS_UI_H
#define PASTAKEYS_UI_H

typedef struct {
	int ctrl, shift, alt, super_;
	int key;    // Index in der Tastenliste aus ui_settings_init
	int layout; // Index in der Layoutliste
	double wait_s, delay_ms, hold_ms;
	int abort_ctrl_c, clear_clipboard, press_enter, dead_key_space;
	int notifications, autostart;
} ui_settings;

enum { UI_MENU_TYPE = 1, UI_MENU_ABORT, UI_MENU_SETTINGS, UI_MENU_ABOUT, UI_MENU_QUIT, UI_MENU_LOG };

void ui_init(const char *icon_dir, const char *app_icon_path);
void ui_run(void);
void ui_quit(void);
void ui_idle(long id); // threadsicher: goIdle(id) im Hauptthread ausführen

void ui_tray_init(const char *icon, const char *type_label);
void ui_tray_set(const char *icon, const char *status, int idle);
void ui_tray_set_type_label(const char *label);

// Angaben für „Über PastaKeys“ – vor ui_settings_init aufrufen. website darf leer sein,
// license ist der Lizenztext für den Knopf „Lizenz“.
void ui_set_about(const char *version, const char *author, const char *assistant,
	const char *copyright, const char *website, const char *comments, const char *license);
void ui_show_about(void);

void ui_settings_init(const char **keys, int nkeys, const char **layouts, int nlayouts);
void ui_settings_show(const ui_settings *s, const char *status, int status_ok);
void ui_message(int is_error, const char *title, const char *text);

void ui_notify(const char *summary, const char *body, int transient);
void ui_notify_close_transient(void);

int ui_tray_host_present(void); // zeigt jemand Tray-Symbole an? (threadsicher)

#endif
