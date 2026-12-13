// Tastatur über das RemoteDesktop-Portal, siehe portal.h.
//
// Ablauf laut Portal-Spezifikation: CreateSession -> SelectDevices -> Start,
// danach NotifyKeyboardKeycode je Tastendruck. Die ersten drei Aufrufe liefern
// ihr Ergebnis nicht direkt, sondern als Signal "Response" auf einem
// Request-Objekt, dessen Pfad sich aus Absender und handle_token ergibt.
#include <gio/gio.h>
#include <string.h>
#include "portal.h"

#define P_BUS "org.freedesktop.portal.Desktop"
#define P_PATH "/org/freedesktop/portal/desktop"
#define P_RD "org.freedesktop.portal.RemoteDesktop"
#define P_REQ "org.freedesktop.portal.Request"
#define P_SESS "org.freedesktop.portal.Session"

#define DEV_KEYBOARD 1u

struct portal_kbd {
	GDBusConnection *bus;
	char *session; // Objektpfad der Portal-Sitzung
};

static void set_err(char **err, const char *what, GError *e) {
	if (err)
		*err = g_strdup_printf("%s%s%s", what, e ? ": " : "", e ? e->message : "");
	g_clear_error(&e);
}

// Absender so, wie er in Request-/Sitzungspfaden steht: ":1.42" -> "1_42"
static char *sender_token(GDBusConnection *bus) {
	char *s = g_strdup(g_dbus_connection_get_unique_name(bus) + 1);
	for (char *p = s; *p; p++)
		if (*p == '.')
			*p = '_';
	return s;
}

static char *new_token(void) {
	return g_strdup_printf("pastakeys_%08x", g_random_int());
}

typedef struct {
	gboolean done;
	guint32 response;
	GVariant *results;
} waiter;

static void on_response(GDBusConnection *c, const gchar *sender, const gchar *path,
	const gchar *iface, const gchar *signal, GVariant *params, gpointer data) {
	waiter *w = data;
	if (w->done)
		return;
	g_variant_get(params, "(u@a{sv})", &w->response, &w->results);
	w->done = TRUE;
}

static gboolean wake(gpointer data) { return G_SOURCE_CONTINUE; }

// request ruft eine Portal-Methode auf und wartet auf das Response-Signal.
// params (floating) muss in den Optionen handle_token=token enthalten.
// Rückgabe: Ergebnis-Dictionary (a{sv}) bei Erfolg, sonst NULL und *err.
static GVariant *request(GDBusConnection *bus, const char *method, GVariant *params,
	const char *token, int timeout_ms, char **err) {
	// Eigener Hauptkontext: das Signal kommt in diesem Thread an, nicht im GTK-Thread.
	GMainContext *ctx = g_main_context_new();
	g_main_context_push_thread_default(ctx);

	char *sender = sender_token(bus);
	char *path = g_strdup_printf(P_PATH "/request/%s/%s", sender, token);
	waiter w = {0};
	guint sub = g_dbus_connection_signal_subscribe(bus, P_BUS, P_REQ, "Response", path,
		NULL, G_DBUS_SIGNAL_FLAGS_NONE, on_response, &w, NULL);

	GVariant *result = NULL;
	GError *e = NULL;
	g_printerr("Portal: %s …\n", method); // landet im Log (keine Inhalte, nur der Schritt)
	GVariant *r = g_dbus_connection_call_sync(bus, P_BUS, P_PATH, P_RD, method, params,
		G_VARIANT_TYPE("(o)"), G_DBUS_CALL_FLAGS_NONE, 10000, NULL, &e);
	if (!r) {
		set_err(err, method, e);
	} else {
		g_variant_unref(r);
		GSource *t = g_timeout_source_new(200); // weckt die Schleife fürs Zeitlimit
		g_source_set_callback(t, wake, NULL, NULL);
		g_source_attach(t, ctx);
		gint64 end = g_get_monotonic_time() + (gint64)timeout_ms * 1000;
		while (!w.done && g_get_monotonic_time() < end)
			g_main_context_iteration(ctx, TRUE);
		g_source_destroy(t);
		g_source_unref(t);

		if (!w.done) {
			// Offene Rückfrage schließen, sonst bleibt der Dialog stehen.
			g_dbus_connection_call_sync(bus, P_BUS, path, P_REQ, "Close", NULL, NULL,
				G_DBUS_CALL_FLAGS_NONE, 2000, NULL, NULL);
			if (err)
				*err = g_strdup_printf("%s: keine Antwort vom Portal (Zeit abgelaufen)", method);
		} else if (w.response == 1) {
			if (err)
				*err = g_strdup("Freigabe wurde abgelehnt");
		} else if (w.response != 0) {
			if (err)
				*err = g_strdup_printf("%s: vom Portal abgebrochen", method);
		} else {
			result = g_variant_ref(w.results);
		}
	}

	if (result)
		g_printerr("Portal: %s ok\n", method);
	else
		g_printerr("Portal: %s fehlgeschlagen (%s)\n", method,
			!r ? "Aufruf abgelehnt" : !w.done ? "keine Antwort" : "abgelehnt/abgebrochen");
	g_dbus_connection_signal_unsubscribe(bus, sub);
	if (w.results)
		g_variant_unref(w.results);
	g_free(path);
	g_free(sender);
	g_main_context_pop_thread_default(ctx);
	g_main_context_unref(ctx);
	return result;
}

static guint32 portal_version(GDBusConnection *bus, char **err) {
	GError *e = NULL;
	GVariant *r = g_dbus_connection_call_sync(bus, P_BUS, P_PATH,
		"org.freedesktop.DBus.Properties", "Get", g_variant_new("(ss)", P_RD, "version"),
		G_VARIANT_TYPE("(v)"), G_DBUS_CALL_FLAGS_NONE, 10000, NULL, &e);
	if (!r) {
		set_err(err, "RemoteDesktop-Portal nicht erreichbar (xdg-desktop-portal-gnome installiert?)", e);
		return 0;
	}
	GVariant *v = NULL;
	g_variant_get(r, "(v)", &v);
	guint32 ver = g_variant_is_of_type(v, G_VARIANT_TYPE_UINT32) ? g_variant_get_uint32(v) : 1;
	g_variant_unref(v);
	g_variant_unref(r);
	return ver ? ver : 1;
}

portal_kbd *portal_open(const char *restore_token, char **new_tok, int *start_ms, char **err) {
	if (new_tok)
		*new_tok = NULL;
	if (start_ms)
		*start_ms = 0;
	if (err)
		*err = NULL;

	GError *e = NULL;
	GDBusConnection *bus = g_bus_get_sync(G_BUS_TYPE_SESSION, NULL, &e);
	if (!bus) {
		set_err(err, "Kein Sitzungsbus", e);
		return NULL;
	}
	guint32 ver = portal_version(bus, err);
	if (!ver) {
		g_object_unref(bus);
		return NULL;
	}

	g_printerr("Portal: RemoteDesktop Version %u, gemerkte Freigabe: %s\n", ver,
		restore_token && *restore_token ? "ja" : "nein");
	portal_kbd *k = g_new0(portal_kbd, 1);
	k->bus = bus;
	GVariantBuilder b;
	GVariant *res;
	char *tok;

	// 1. Sitzung anlegen
	tok = new_token();
	char *stok = new_token();
	g_variant_builder_init(&b, G_VARIANT_TYPE("a{sv}"));
	g_variant_builder_add(&b, "{sv}", "handle_token", g_variant_new_string(tok));
	g_variant_builder_add(&b, "{sv}", "session_handle_token", g_variant_new_string(stok));
	res = request(bus, "CreateSession", g_variant_new("(a{sv})", &b), tok, 15000, err);
	g_free(tok);
	if (!res) {
		g_free(stok);
		goto fail;
	}
	// session_handle kommt als String (ältere Portale: als Objektpfad)
	GVariant *sh = g_variant_lookup_value(res, "session_handle", NULL);
	if (sh && (g_variant_is_of_type(sh, G_VARIANT_TYPE_STRING) ||
		g_variant_is_of_type(sh, G_VARIANT_TYPE_OBJECT_PATH)))
		k->session = g_variant_dup_string(sh, NULL);
	if (sh)
		g_variant_unref(sh);
	g_variant_unref(res);
	if (!k->session || !g_variant_is_object_path(k->session)) {
		g_free(k->session);
		char *sender = sender_token(bus);
		k->session = g_strdup_printf(P_PATH "/session/%s/%s", sender, stok);
		g_free(sender);
	}
	g_free(stok);

	// 2. Nur die Tastatur anfordern; ab Version 2 die Erlaubnis dauerhaft merken
	tok = new_token();
	g_variant_builder_init(&b, G_VARIANT_TYPE("a{sv}"));
	g_variant_builder_add(&b, "{sv}", "handle_token", g_variant_new_string(tok));
	g_variant_builder_add(&b, "{sv}", "types", g_variant_new_uint32(DEV_KEYBOARD));
	if (ver >= 2) {
		g_variant_builder_add(&b, "{sv}", "persist_mode", g_variant_new_uint32(2));
		if (restore_token && *restore_token)
			g_variant_builder_add(&b, "{sv}", "restore_token", g_variant_new_string(restore_token));
	}
	res = request(bus, "SelectDevices", g_variant_new("(oa{sv})", k->session, &b), tok, 15000, err);
	g_free(tok);
	if (!res)
		goto fail;
	g_variant_unref(res);

	// 3. Starten – hier fragt GNOME beim ersten Mal den Benutzer
	tok = new_token();
	g_variant_builder_init(&b, G_VARIANT_TYPE("a{sv}"));
	g_variant_builder_add(&b, "{sv}", "handle_token", g_variant_new_string(tok));
	gint64 t0 = g_get_monotonic_time();
	res = request(bus, "Start", g_variant_new("(osa{sv})", k->session, "", &b), tok, 60000, err);
	g_free(tok);
	if (start_ms)
		*start_ms = (int)((g_get_monotonic_time() - t0) / 1000);
	if (!res)
		goto fail;
	guint32 devices = 0;
	const char *rt = NULL;
	g_variant_lookup(res, "devices", "u", &devices);
	if (g_variant_lookup(res, "restore_token", "&s", &rt) && new_tok && rt && *rt)
		*new_tok = g_strdup(rt);
	g_variant_unref(res);
	if (!(devices & DEV_KEYBOARD)) {
		if (err)
			*err = g_strdup("Tastaturzugriff wurde nicht freigegeben");
		if (new_tok) {
			g_free(*new_tok);
			*new_tok = NULL;
		}
		goto fail;
	}
	return k;

fail:
	portal_close(k);
	return NULL;
}

int portal_key(portal_kbd *k, int keycode, int pressed, char **err) {
	if (err)
		*err = NULL;
	GVariantBuilder b;
	g_variant_builder_init(&b, G_VARIANT_TYPE("a{sv}"));
	GError *e = NULL;
	GVariant *r = g_dbus_connection_call_sync(k->bus, P_BUS, P_PATH, P_RD, "NotifyKeyboardKeycode",
		g_variant_new("(oa{sv}iu)", k->session, &b, (gint32)keycode, (guint32)(pressed ? 1 : 0)),
		NULL, G_DBUS_CALL_FLAGS_NONE, 5000, NULL, &e);
	if (!r) {
		set_err(err, "Portal-Tastatur", e);
		return -1;
	}
	g_variant_unref(r);
	return 0;
}

void portal_close(portal_kbd *k) {
	if (!k)
		return;
	if (k->session) {
		GVariant *r = g_dbus_connection_call_sync(k->bus, P_BUS, k->session, P_SESS, "Close",
			NULL, NULL, G_DBUS_CALL_FLAGS_NONE, 3000, NULL, NULL);
		if (r)
			g_variant_unref(r);
		g_free(k->session);
	}
	g_object_unref(k->bus);
	g_free(k);
}
