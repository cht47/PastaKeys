// Tastatur über das RemoteDesktop-Portal (org.freedesktop.portal.RemoteDesktop).
// Zweiter Tippweg für Remote-Sitzungen (GNOME Remote Desktop/RDP), in denen
// /dev/uinput nichts nützt. Alle Funktionen blockieren und dürfen aus jedem
// Thread außer dem GTK-Hauptthread aufgerufen werden.
#ifndef PASTAKEYS_PORTAL_H
#define PASTAKEYS_PORTAL_H

typedef struct portal_kbd portal_kbd;

// Öffnet eine Portal-Sitzung mit Tastaturzugriff. restore_token (darf leer sein)
// erspart die Rückfrage von GNOME; *new_token ist das Token fürs nächste Mal
// (NULL, wenn es keins gibt). *start_ms: Dauer des Start-Aufrufs – lang heißt,
// GNOME hat den Benutzer gefragt. Bei Fehler NULL und *err gesetzt.
// *new_token und *err gibt der Aufrufer mit free() frei.
portal_kbd *portal_open(const char *restore_token, char **new_token, int *start_ms, char **err);

// Taste drücken (pressed=1) oder loslassen (0); keycode ist ein Linux-Keycode.
// Rückgabe 0 = ok, sonst *err gesetzt (free()).
int portal_key(portal_kbd *k, int keycode, int pressed, char **err);

void portal_close(portal_kbd *k);

#endif
