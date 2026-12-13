// GTK3-Teil von PastaKeys. Go-Seite: ui_linux.go (goIdle, goMenu, goSettingsChanged, goSave).
#include <gtk/gtk.h>
#ifdef GDK_WINDOWING_X11
#include <gdk/gdkx.h>
#endif
#include <libayatana-appindicator/app-indicator.h>
#include "ui.h"
#include "_cgo_export.h"

static AppIndicator *indicator;
static GDBusConnection *session_bus;
static gchar *tray_icon_dir; // Ordner mit den Tray-Symbolen (<name>.svg)
static gchar *app_icon;      // Pfad zum App-Symbol (für Benachrichtigungen)
static GtkWidget *item_status, *item_type, *item_abort;

// ---------------------------------------------------------------------------
// Grundgerüst
// ---------------------------------------------------------------------------

void ui_init(const char *icon_dir, const char *app_icon_path) {
	g_set_prgname("pastakeys"); // Wayland-App-ID, passt zu pastakeys.desktop
	g_set_application_name("PastaKeys");
	// Unter nativem Wayland darf ein Programm sein Fenster nicht selbst
	// platzieren (GNOME setzt es oben links). Über XWayland geht das – Tray,
	// Zwischenablage und Tippen hängen nicht davon ab.
	gdk_set_allowed_backends("x11,*");
	gtk_init(NULL, NULL);
	gtk_window_set_default_icon_from_file(app_icon_path, NULL);
	tray_icon_dir = g_strdup(icon_dir);
	app_icon = g_strdup(app_icon_path);
	session_bus = g_bus_get_sync(G_BUS_TYPE_SESSION, NULL, NULL);
}

void ui_run(void) { gtk_main(); }
void ui_quit(void) { gtk_main_quit(); }

static gboolean idle_cb(gpointer data) {
	goIdle((long)(intptr_t)data);
	return G_SOURCE_REMOVE;
}

void ui_idle(long id) { g_idle_add(idle_cb, (gpointer)(intptr_t)id); }

// ---------------------------------------------------------------------------
// Tray
// ---------------------------------------------------------------------------

static void menu_cb(GtkMenuItem *item, gpointer which) {
	(void)item;
	if (GPOINTER_TO_INT(which) == UI_MENU_ABOUT) {
		ui_show_about();
		return;
	}
	goMenu(GPOINTER_TO_INT(which));
}

static GtkWidget *menu_item(GtkWidget *menu, const char *label, int which) {
	GtkWidget *it = gtk_menu_item_new_with_label(label);
	if (which)
		g_signal_connect(it, "activate", G_CALLBACK(menu_cb), GINT_TO_POINTER(which));
	gtk_menu_shell_append(GTK_MENU_SHELL(menu), it);
	return it;
}

static void menu_sep(GtkWidget *menu) {
	gtk_menu_shell_append(GTK_MENU_SHELL(menu), gtk_separator_menu_item_new());
}

void ui_tray_init(const char *icon, const char *type_label) {
	GtkWidget *menu = gtk_menu_new();
	item_status = menu_item(menu, "Bereit", 0);
	gtk_widget_set_sensitive(item_status, FALSE);
	menu_sep(menu);
	item_type = menu_item(menu, type_label, UI_MENU_TYPE);
	item_abort = menu_item(menu, "Tippen abbrechen", UI_MENU_ABORT);
	gtk_widget_set_sensitive(item_abort, FALSE);
	menu_sep(menu);
	menu_item(menu, "Einstellungen …", UI_MENU_SETTINGS);
	menu_item(menu, "Log öffnen", UI_MENU_LOG);
	menu_item(menu, "Über PastaKeys", UI_MENU_ABOUT);
	menu_item(menu, "Beenden", UI_MENU_QUIT);
	gtk_widget_show_all(menu);

	indicator = app_indicator_new_with_path("pastakeys", icon,
		APP_INDICATOR_CATEGORY_APPLICATION_STATUS, tray_icon_dir);
	app_indicator_set_title(indicator, "PastaKeys");
	app_indicator_set_status(indicator, APP_INDICATOR_STATUS_ACTIVE);
	app_indicator_set_menu(indicator, GTK_MENU(menu));
}

void ui_tray_set(const char *icon, const char *status, int idle) {
	app_indicator_set_icon_full(indicator, icon, status);
	gtk_menu_item_set_label(GTK_MENU_ITEM(item_status), status);
	gtk_widget_set_sensitive(item_type, idle);
	gtk_widget_set_sensitive(item_abort, !idle);
}

void ui_tray_set_type_label(const char *label) {
	gtk_menu_item_set_label(GTK_MENU_ITEM(item_type), label);
}

// ---------------------------------------------------------------------------
// Einstellungsfenster
// ---------------------------------------------------------------------------

static GtkWidget *win;
static gchar *ab_version, *ab_author, *ab_assistant, *ab_copyright, *ab_website, *ab_comments, *ab_license;

static void about_cb(GtkButton *b, gpointer data) {
	(void)b;
	(void)data;
	ui_show_about();
}
static GtkWidget *chk_ctrl, *chk_shift, *chk_alt, *chk_super, *cmb_key, *lbl_hint;
static GtkWidget *cmb_layout, *scl_wait, *scl_delay, *scl_hold;
static GtkWidget *chk_abort, *chk_clear, *chk_enter, *chk_dead, *chk_notify, *chk_auto;
static GtkWidget *lbl_status;
static gboolean loading; // beim Befüllen keine Änderungs-Callbacks

static void collect(ui_settings *s) {
	s->ctrl = gtk_toggle_button_get_active(GTK_TOGGLE_BUTTON(chk_ctrl));
	s->shift = gtk_toggle_button_get_active(GTK_TOGGLE_BUTTON(chk_shift));
	s->alt = gtk_toggle_button_get_active(GTK_TOGGLE_BUTTON(chk_alt));
	s->super_ = gtk_toggle_button_get_active(GTK_TOGGLE_BUTTON(chk_super));
	s->key = gtk_combo_box_get_active(GTK_COMBO_BOX(cmb_key));
	s->layout = gtk_combo_box_get_active(GTK_COMBO_BOX(cmb_layout));
	s->wait_s = gtk_range_get_value(GTK_RANGE(scl_wait));
	s->delay_ms = gtk_range_get_value(GTK_RANGE(scl_delay));
	s->hold_ms = gtk_range_get_value(GTK_RANGE(scl_hold));
	s->abort_ctrl_c = gtk_toggle_button_get_active(GTK_TOGGLE_BUTTON(chk_abort));
	s->clear_clipboard = gtk_toggle_button_get_active(GTK_TOGGLE_BUTTON(chk_clear));
	s->press_enter = gtk_toggle_button_get_active(GTK_TOGGLE_BUTTON(chk_enter));
	s->dead_key_space = gtk_toggle_button_get_active(GTK_TOGGLE_BUTTON(chk_dead));
	s->notifications = gtk_toggle_button_get_active(GTK_TOGGLE_BUTTON(chk_notify));
	s->autostart = gtk_toggle_button_get_active(GTK_TOGGLE_BUTTON(chk_auto));
}

static void update_hint(void) {
	if (loading)
		return;
	ui_settings s;
	collect(&s);
	char *hint = goSettingsChanged(&s);
	gtk_label_set_text(GTK_LABEL(lbl_hint), hint);
	free(hint);
}

static void changed_cb(GtkWidget *w, gpointer data) {
	(void)w;
	(void)data;
	update_hint();
}

static gchar *format_cb(GtkScale *scale, gdouble v, gpointer fmt) {
	(void)scale;
	return g_strdup_printf((const char *)fmt, v);
}

// Schieberegler rasten auf ihre Schrittweite ein.
static void snap_cb(GtkRange *r, gpointer data) {
	(void)data;
	double step = gtk_adjustment_get_step_increment(gtk_range_get_adjustment(r));
	double v = gtk_range_get_value(r), snapped = step * (long)(v / step + 0.5);
	if (snapped != v)
		gtk_range_set_value(r, snapped);
}

static GtkWidget *scale(double min, double max, double step, int digits, const char *fmt) {
	GtkWidget *s = gtk_scale_new_with_range(GTK_ORIENTATION_HORIZONTAL, min, max, step);
	gtk_scale_set_digits(GTK_SCALE(s), digits);
	gtk_scale_set_value_pos(GTK_SCALE(s), GTK_POS_RIGHT);
	gtk_widget_set_hexpand(s, TRUE);
	g_signal_connect(s, "format-value", G_CALLBACK(format_cb), (gpointer)fmt);
	g_signal_connect(s, "value-changed", G_CALLBACK(snap_cb), NULL);
	return s;
}

static GtkWidget *check(const char *label) {
	GtkWidget *c = gtk_check_button_new_with_label(label);
	g_signal_connect(c, "toggled", G_CALLBACK(changed_cb), NULL);
	return c;
}

static GtkWidget *heading(const char *text) {
	GtkWidget *l = gtk_label_new(NULL);
	gchar *m = g_markup_printf_escaped("<b>%s</b>", text);
	gtk_label_set_markup(GTK_LABEL(l), m);
	g_free(m);
	gtk_widget_set_halign(l, GTK_ALIGN_START);
	return l;
}

static GtkWidget *small_label(const char *text) {
	GtkWidget *l = gtk_label_new(text);
	gtk_label_set_line_wrap(GTK_LABEL(l), TRUE);
	gtk_label_set_max_width_chars(GTK_LABEL(l), 60); // umbrechen statt Fenster verbreitern
	gtk_label_set_xalign(GTK_LABEL(l), 0);
	gtk_style_context_add_class(gtk_widget_get_style_context(l), "dim-label");
	PangoAttrList *a = pango_attr_list_new();
	pango_attr_list_insert(a, pango_attr_scale_new(PANGO_SCALE_SMALL));
	gtk_label_set_attributes(GTK_LABEL(l), a);
	pango_attr_list_unref(a);
	return l;
}

// Formularzeile: Beschriftung links, Bedienelement rechts, optional Hinweis darunter.
static int row;
static void form_row(GtkWidget *grid, const char *label, GtkWidget *w, const char *hint) {
	GtkWidget *l = gtk_label_new(label);
	gtk_widget_set_halign(l, GTK_ALIGN_END);
	gtk_widget_set_valign(l, GTK_ALIGN_CENTER);
	gtk_grid_attach(GTK_GRID(grid), l, 0, row, 1, 1);
	gtk_grid_attach(GTK_GRID(grid), w, 1, row++, 1, 1);
	if (hint)
		gtk_grid_attach(GTK_GRID(grid), small_label(hint), 1, row++, 1, 1);
}

static void save_cb(GtkButton *b, gpointer data) {
	(void)b;
	(void)data;
	ui_settings s;
	collect(&s);
	char *err = goSave(&s); // prüft sofort, speichert dann im Hintergrund
	if (err) {
		ui_message(1, "Nicht gespeichert", err);
		free(err);
	}
}

static void close_cb(GtkButton *b, gpointer data) {
	(void)b;
	(void)data;
	gtk_widget_hide(win);
}

void ui_settings_init(const char **keys, int nkeys, const char **layouts, int nlayouts) {
	win = gtk_window_new(GTK_WINDOW_TOPLEVEL);
	gtk_window_set_title(GTK_WINDOW(win), "PastaKeys – Einstellungen");
	gtk_window_set_default_size(GTK_WINDOW(win), 560, -1);
	gtk_window_set_resizable(GTK_WINDOW(win), FALSE);
	// Schließen = ausblenden, das Programm läuft im Tray weiter.
	g_signal_connect(win, "delete-event", G_CALLBACK(gtk_widget_hide_on_delete), NULL);

	GtkWidget *box = gtk_box_new(GTK_ORIENTATION_VERTICAL, 12);
	gtk_container_set_border_width(GTK_CONTAINER(box), 18);
	gtk_container_add(GTK_CONTAINER(win), box);

	gtk_box_pack_start(GTK_BOX(box), heading("Tastenkombination & Eingabe"), FALSE, FALSE, 0);
	GtkWidget *grid = gtk_grid_new();
	gtk_grid_set_row_spacing(GTK_GRID(grid), 6);
	gtk_grid_set_column_spacing(GTK_GRID(grid), 12);
	gtk_box_pack_start(GTK_BOX(box), grid, FALSE, FALSE, 0);

	GtkWidget *mods = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 12);
	chk_ctrl = check("Strg");
	chk_shift = check("Shift");
	chk_alt = check("Alt");
	chk_super = check("Super (Windows-Taste)");
	gtk_box_pack_start(GTK_BOX(mods), chk_ctrl, FALSE, FALSE, 0);
	gtk_box_pack_start(GTK_BOX(mods), chk_shift, FALSE, FALSE, 0);
	gtk_box_pack_start(GTK_BOX(mods), chk_alt, FALSE, FALSE, 0);
	gtk_box_pack_start(GTK_BOX(mods), chk_super, FALSE, FALSE, 0);
	form_row(grid, "Modifier", mods, NULL);

	cmb_key = gtk_combo_box_text_new();
	for (int i = 0; i < nkeys; i++)
		gtk_combo_box_text_append_text(GTK_COMBO_BOX_TEXT(cmb_key), keys[i]);
	g_signal_connect(cmb_key, "changed", G_CALLBACK(changed_cb), NULL);
	gtk_widget_set_halign(cmb_key, GTK_ALIGN_START);
	form_row(grid, "Taste", cmb_key, NULL);
	lbl_hint = small_label("");
	gtk_grid_attach(GTK_GRID(grid), lbl_hint, 1, row++, 1, 1);

	cmb_layout = gtk_combo_box_text_new();
	for (int i = 0; i < nlayouts; i++)
		gtk_combo_box_text_append_text(GTK_COMBO_BOX_TEXT(cmb_layout), layouts[i]);
	gtk_widget_set_halign(cmb_layout, GTK_ALIGN_START);
	form_row(grid, "Tastaturlayout", cmb_layout, NULL);

	scl_wait = scale(0.5, 10, 0.5, 1, "%.1f s");
	form_row(grid, "Vorlaufzeit", scl_wait, "Zeit, um in die Konsole zu klicken und den Hotkey loszulassen");
	scl_delay = scale(10, 300, 10, 0, "%.0f ms");
	form_row(grid, "Pause je Zeichen", scl_delay, "Erhöhen, wenn in der Konsole Zeichen verloren gehen");
	scl_hold = scale(5, 100, 5, 0, "%.0f ms");
	form_row(grid, "Haltezeit je Taste", scl_hold, NULL);

	gtk_box_pack_start(GTK_BOX(box), gtk_separator_new(GTK_ORIENTATION_HORIZONTAL), FALSE, FALSE, 0);
	gtk_box_pack_start(GTK_BOX(box), heading("Optionen"), FALSE, FALSE, 0);
	GtkWidget *opts = gtk_box_new(GTK_ORIENTATION_VERTICAL, 4);
	chk_abort = check("Tippen mit Strg+C sofort abbrechen");
	chk_clear = check("Zwischenablage nach dem Tippen leeren");
	chk_enter = check("Am Ende Enter drücken");
	chk_dead = check("Nach ^ ´ ` eine Leertaste senden (Tottasten)");
	chk_notify = check("Hinweis „Eingabe beginnt in … s“ anzeigen");
	chk_auto = check("Beim Anmelden automatisch starten");
	GtkWidget *all[] = {chk_abort, chk_clear, chk_enter, chk_dead, chk_notify, chk_auto};
	for (size_t i = 0; i < G_N_ELEMENTS(all); i++)
		gtk_box_pack_start(GTK_BOX(opts), all[i], FALSE, FALSE, 0);
	gtk_box_pack_start(GTK_BOX(box), opts, FALSE, FALSE, 0);

	gtk_box_pack_start(GTK_BOX(box), gtk_separator_new(GTK_ORIENTATION_HORIZONTAL), FALSE, FALSE, 0);
	lbl_status = gtk_label_new("");
	gtk_label_set_line_wrap(GTK_LABEL(lbl_status), TRUE);
	gtk_label_set_max_width_chars(GTK_LABEL(lbl_status), 60); // umbrechen statt Fenster verbreitern
	gtk_label_set_xalign(GTK_LABEL(lbl_status), 0);
	gtk_box_pack_start(GTK_BOX(box), lbl_status, FALSE, FALSE, 0);

	GtkWidget *buttons = gtk_button_box_new(GTK_ORIENTATION_HORIZONTAL);
	gtk_button_box_set_layout(GTK_BUTTON_BOX(buttons), GTK_BUTTONBOX_END);
	gtk_box_set_spacing(GTK_BOX(buttons), 6);
	GtkWidget *btn_close = gtk_button_new_with_label("Schließen");
	GtkWidget *btn_save = gtk_button_new_with_label("Speichern");
	gtk_style_context_add_class(gtk_widget_get_style_context(btn_save), "suggested-action");
	g_signal_connect(btn_close, "clicked", G_CALLBACK(close_cb), NULL);
	g_signal_connect(btn_save, "clicked", G_CALLBACK(save_cb), NULL);
	gtk_container_add(GTK_CONTAINER(buttons), btn_close);
	gtk_container_add(GTK_CONTAINER(buttons), btn_save);

	// Fußzeile: links dezent die Version (Klick = „Über PastaKeys“), rechts die Knöpfe
	GtkWidget *footer = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 6);
	GtkWidget *btn_about = gtk_button_new();
	gtk_button_set_relief(GTK_BUTTON(btn_about), GTK_RELIEF_NONE);
	gtk_widget_set_tooltip_text(btn_about, "Über PastaKeys");
	GtkWidget *about_box = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 6);
	gtk_box_pack_start(GTK_BOX(about_box),
		gtk_image_new_from_icon_name("help-about-symbolic", GTK_ICON_SIZE_BUTTON), FALSE, FALSE, 0);
	gchar *ver = g_strdup_printf("PastaKeys %s", ab_version ? ab_version : "");
	GtkWidget *lbl_ver = gtk_label_new(ver);
	g_free(ver);
	gtk_style_context_add_class(gtk_widget_get_style_context(lbl_ver), "dim-label");
	gtk_box_pack_start(GTK_BOX(about_box), lbl_ver, FALSE, FALSE, 0);
	gtk_container_add(GTK_CONTAINER(btn_about), about_box);
	g_signal_connect(btn_about, "clicked", G_CALLBACK(about_cb), NULL);
	gtk_box_pack_start(GTK_BOX(footer), btn_about, FALSE, FALSE, 0);
	gtk_box_pack_end(GTK_BOX(footer), buttons, FALSE, FALSE, 0);
	gtk_box_pack_start(GTK_BOX(box), footer, FALSE, FALSE, 0);
}

// Mitte des primären Monitors (ohne Panel), nicht des Monitors mit dem Mauszeiger.
static void center_on_primary(GtkWidget *w, int min_width) {
	GdkDisplay *dpy = gtk_widget_get_display(w);
	GdkMonitor *mon = gdk_display_get_primary_monitor(dpy);
	if (!mon)
		mon = gdk_display_get_monitor(dpy, 0);
	if (!mon)
		return;
	GdkRectangle area;
	gdk_monitor_get_workarea(mon, &area);
	gtk_widget_show_all(gtk_bin_get_child(GTK_BIN(w)));
	GtkRequisition size;
	gtk_widget_get_preferred_size(w, NULL, &size);
	int width = MAX(size.width, min_width);
	gtk_window_move(GTK_WINDOW(w), area.x + (area.width - width) / 2, area.y + (area.height - size.height) / 2);
}

// Fenster nach vorne holen. Der Klick im Tray-Menü kommt per D-Bus, nicht als
// GTK-Ereignis – ohne Zeitstempel hält GNOME das für Fokus-Klau und zeigt nur
// „… ist bereit“. Die aktuelle X-Server-Zeit ist neuer als jede bisherige
// Eingabe, damit bekommt das Fenster den Fokus.
static void present(GtkWidget *w) {
#ifdef GDK_WINDOWING_X11
	GdkWindow *gw = gtk_widget_get_window(w);
	if (gw && GDK_IS_X11_WINDOW(gw)) {
		gtk_window_present_with_time(GTK_WINDOW(w), gdk_x11_get_server_time(gw));
		return;
	}
#endif
	gtk_window_present(GTK_WINDOW(w));
}

static void set_check(GtkWidget *c, int on) {
	gtk_toggle_button_set_active(GTK_TOGGLE_BUTTON(c), on);
}

void ui_settings_show(const ui_settings *s, const char *status, int status_ok) {
	loading = TRUE;
	set_check(chk_ctrl, s->ctrl);
	set_check(chk_shift, s->shift);
	set_check(chk_alt, s->alt);
	set_check(chk_super, s->super_);
	gtk_combo_box_set_active(GTK_COMBO_BOX(cmb_key), s->key);
	gtk_combo_box_set_active(GTK_COMBO_BOX(cmb_layout), s->layout);
	gtk_range_set_value(GTK_RANGE(scl_wait), s->wait_s);
	gtk_range_set_value(GTK_RANGE(scl_delay), s->delay_ms);
	gtk_range_set_value(GTK_RANGE(scl_hold), s->hold_ms);
	set_check(chk_abort, s->abort_ctrl_c);
	set_check(chk_clear, s->clear_clipboard);
	set_check(chk_enter, s->press_enter);
	set_check(chk_dead, s->dead_key_space);
	set_check(chk_notify, s->notifications);
	set_check(chk_auto, s->autostart);
	loading = FALSE;
	update_hint();

	gchar *m = g_markup_printf_escaped("<span foreground='%s'>%s</span>",
		status_ok ? "#26a269" : "#c01c28", status);
	gtk_label_set_markup(GTK_LABEL(lbl_status), m);
	g_free(m);

	if (!gtk_widget_get_visible(win))
		center_on_primary(win, 560);
	gtk_widget_show_all(win);
	present(win);
}

static void dialog_response(GtkDialog *d, gint r, gpointer data) {
	(void)r;
	(void)data;
	gtk_widget_destroy(GTK_WIDGET(d));
}

void ui_message(int is_error, const char *title, const char *text) {
	GtkWindow *parent = gtk_widget_get_visible(win) ? GTK_WINDOW(win) : NULL;
	GtkWidget *d = gtk_message_dialog_new(parent, GTK_DIALOG_MODAL | GTK_DIALOG_DESTROY_WITH_PARENT,
		is_error ? GTK_MESSAGE_ERROR : GTK_MESSAGE_INFO, GTK_BUTTONS_OK, "%s", title);
	gtk_message_dialog_format_secondary_text(GTK_MESSAGE_DIALOG(d), "%s", text);
	g_signal_connect(d, "response", G_CALLBACK(dialog_response), NULL);
	gtk_widget_show(d);
}

// ---------------------------------------------------------------------------
// Benachrichtigungen
//
// Direkt über D-Bus aus dem (dauerhaft laufenden) Programm statt über
// notify-send: GNOME verwirft Meldungen einer bekannten App, sobald der
// Absender vom Bus verschwindet – notify-send beendet sich sofort, die Meldung
// war nach wenigen Millisekunden wieder weg.
// ---------------------------------------------------------------------------

static guint32 transient_id; // offene Countdown-Meldung

static void notify_done(GObject *src, GAsyncResult *res, gpointer transient) {
	GError *err = NULL;
	GVariant *r = g_dbus_connection_call_finish(G_DBUS_CONNECTION(src), res, &err);
	if (!r) {
		g_printerr("Benachrichtigung: %s\n", err->message);
		g_error_free(err);
		return;
	}
	guint32 id;
	g_variant_get(r, "(u)", &id);
	g_variant_unref(r);
	if (GPOINTER_TO_INT(transient))
		transient_id = id;
}

// Eine neue Meldung ersetzt eine noch offene Countdown-Meldung.
void ui_notify(const char *summary, const char *body, int transient) {
	if (!session_bus)
		return;
	guint32 replaces = transient_id;
	transient_id = 0;
	GVariantBuilder hints;
	g_variant_builder_init(&hints, G_VARIANT_TYPE("a{sv}"));
	g_variant_builder_add(&hints, "{sv}", "desktop-entry", g_variant_new_string("pastakeys"));
	if (transient)
		g_variant_builder_add(&hints, "{sv}", "transient", g_variant_new_boolean(TRUE));
	g_dbus_connection_call(session_bus, "org.freedesktop.Notifications",
		"/org/freedesktop/Notifications", "org.freedesktop.Notifications", "Notify",
		g_variant_new("(susssasa{sv}i)", "PastaKeys", replaces, app_icon, summary,
			body, NULL, &hints, -1),
		G_VARIANT_TYPE("(u)"), G_DBUS_CALL_FLAGS_NONE, -1, NULL, notify_done,
		GINT_TO_POINTER(transient));
}

void ui_notify_close_transient(void) {
	if (!session_bus || !transient_id)
		return;
	g_dbus_connection_call(session_bus, "org.freedesktop.Notifications",
		"/org/freedesktop/Notifications", "org.freedesktop.Notifications", "CloseNotification",
		g_variant_new("(u)", transient_id), NULL, G_DBUS_CALL_FLAGS_NONE, -1, NULL, NULL, NULL);
	transient_id = 0;
}

// Gibt es einen StatusNotifierWatcher, also eine Leiste, die Tray-Symbole
// anzeigt? Unter GNOME stellt ihn die AppIndicator-Erweiterung bereit.
int ui_tray_host_present(void) {
	if (!session_bus)
		return 0;
	GVariant *r = g_dbus_connection_call_sync(session_bus, "org.freedesktop.DBus",
		"/org/freedesktop/DBus", "org.freedesktop.DBus", "NameHasOwner",
		g_variant_new("(s)", "org.kde.StatusNotifierWatcher"), G_VARIANT_TYPE("(b)"),
		G_DBUS_CALL_FLAGS_NONE, 2000, NULL, NULL);
	if (!r)
		return 0;
	gboolean has;
	g_variant_get(r, "(b)", &has);
	g_variant_unref(r);
	return has;
}

// ---------------------------------------------------------------------------
// „Über PastaKeys“
// ---------------------------------------------------------------------------

static GtkWidget *about;

void ui_set_about(const char *version, const char *author, const char *assistant,
	const char *copyright, const char *website, const char *comments, const char *license) {
	ab_version = g_strdup(version);
	ab_author = g_strdup(author);
	ab_assistant = g_strdup(assistant);
	ab_copyright = g_strdup(copyright);
	ab_website = g_strdup(website);
	ab_comments = g_strdup(comments);
	ab_license = g_strdup(license);
}

static void about_response(GtkDialog *d, gint r, gpointer data) {
	(void)r;
	(void)data;
	gtk_widget_hide(GTK_WIDGET(d));
}

void ui_show_about(void) {
	if (!about) {
		about = gtk_about_dialog_new();
		GtkAboutDialog *a = GTK_ABOUT_DIALOG(about);
		gtk_about_dialog_set_program_name(a, "PastaKeys");
		gtk_about_dialog_set_version(a, ab_version);
		gtk_about_dialog_set_comments(a, ab_comments);
		gtk_about_dialog_set_copyright(a, ab_copyright);
		// MIT mit Commons Clause – kein Standardtyp in GTK, daher eigener Text
		gtk_about_dialog_set_license(a, ab_license);
		gtk_about_dialog_set_wrap_license(a, TRUE);
		const gchar *authors[] = {ab_author, NULL};
		gtk_about_dialog_set_authors(a, authors);
		if (ab_assistant && *ab_assistant) {
			const gchar *helpers[] = {ab_assistant, NULL};
			gtk_about_dialog_add_credit_section(a, "Programmiert mit", helpers);
		}
		if (ab_website && *ab_website) {
			gtk_about_dialog_set_website(a, ab_website);
			gtk_about_dialog_set_website_label(a, ab_website);
		}
		GdkPixbuf *logo = gdk_pixbuf_new_from_file_at_size(app_icon, 128, 128, NULL);
		if (logo) {
			gtk_about_dialog_set_logo(a, logo);
			g_object_unref(logo);
		}
		g_signal_connect(about, "response", G_CALLBACK(about_response), NULL);
		g_signal_connect(about, "delete-event", G_CALLBACK(gtk_widget_hide_on_delete), NULL);
	}
	if (gtk_widget_get_visible(about)) {
		present(about);
		return;
	}
	// Über dem Einstellungsfenster, wenn das offen ist – sonst mittig auf dem Hauptmonitor.
	if (gtk_widget_get_visible(win)) {
		gtk_window_set_transient_for(GTK_WINDOW(about), GTK_WINDOW(win));
		gtk_window_set_position(GTK_WINDOW(about), GTK_WIN_POS_CENTER_ON_PARENT);
	} else {
		gtk_window_set_transient_for(GTK_WINDOW(about), NULL);
		gtk_window_set_position(GTK_WINDOW(about), GTK_WIN_POS_NONE);
		center_on_primary(about, 0);
	}
	gtk_widget_show_all(about);
	present(about);
}
