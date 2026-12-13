#!/usr/bin/env python3
# Nachbau des RemoteDesktop-Portals für TestPortalKbd (siehe portal_linux_test.go).
# Aufruf: mock_portal.py <Protokolldatei>   – auf einem eigenen Sitzungsbus
# (dbus-run-session). Schreibt jede Aktion als Zeile ins Protokoll.
import sys
from gi.repository import Gio, GLib

LOG = sys.argv[1]
BASE = "/org/freedesktop/portal/desktop"
XML = """
<node>
  <interface name="org.freedesktop.portal.RemoteDesktop">
    <method name="CreateSession"><arg type="a{sv}" direction="in"/><arg type="o" direction="out"/></method>
    <method name="SelectDevices"><arg type="o" direction="in"/><arg type="a{sv}" direction="in"/><arg type="o" direction="out"/></method>
    <method name="Start"><arg type="o" direction="in"/><arg type="s" direction="in"/><arg type="a{sv}" direction="in"/><arg type="o" direction="out"/></method>
    <method name="NotifyKeyboardKeycode"><arg type="o" direction="in"/><arg type="a{sv}" direction="in"/><arg type="i" direction="in"/><arg type="u" direction="in"/></method>
    <property name="version" type="u" access="read"/>
  </interface>
  <interface name="org.freedesktop.portal.Session">
    <method name="Close"/>
  </interface>
</node>
"""
node = Gio.DBusNodeInfo.new_for_xml(XML)
sessions = {}


def log(line):
    with open(LOG, "a") as f:
        f.write(line + "\n")


def mangle(sender):
    return sender[1:].replace(".", "_")


def respond(conn, sender, path, results):
    def emit():
        conn.emit_signal(sender, path, "org.freedesktop.portal.Request", "Response",
                         GLib.Variant("(ua{sv})", (0, results)))
        return False
    GLib.timeout_add(20, emit)


def on_session_call(conn, sender, path, iface, method, params, inv):
    log("close " + ("ok" if path in sessions else "unknown"))
    sessions.pop(path, None)
    inv.return_value(None)


def on_call(conn, sender, path, iface, method, params, inv):
    args = params.unpack()
    opts = args[-1] if method != "NotifyKeyboardKeycode" else args[1]
    if method == "NotifyKeyboardKeycode":
        if args[0] not in sessions or not sessions[args[0]]:
            inv.return_dbus_error("org.freedesktop.DBus.Error.Failed", "Session not started")
            return
        log("key %d %d" % (args[2], args[3]))
        inv.return_value(None)
        return
    req = "%s/request/%s/%s" % (BASE, mangle(sender), opts["handle_token"])
    inv.return_value(GLib.Variant("(o)", (req,)))
    if method == "CreateSession":
        spath = "%s/session/%s/%s" % (BASE, mangle(sender), opts["session_handle_token"])
        sessions[spath] = False
        conn.register_object(spath, node.interfaces[1], on_session_call, None, None)
        respond(conn, sender, req, {"session_handle": GLib.Variant("s", spath)})
    elif method == "SelectDevices":
        log("select types=%d persist=%d token=%s" % (opts.get("types", -1), opts.get("persist_mode", -1), opts.get("restore_token", "-")))
        respond(conn, sender, req, {})
    elif method == "Start":
        sessions[args[0]] = True
        respond(conn, sender, req, {"devices": GLib.Variant("u", 1), "restore_token": GLib.Variant("s", "neues-token")})


def on_get(conn, sender, path, iface, prop):
    return GLib.Variant("u", 2)


def on_bus(conn, name):
    conn.register_object(BASE, node.interfaces[0], on_call, on_get, None)


Gio.bus_own_name(Gio.BusType.SESSION, "org.freedesktop.portal.Desktop", Gio.BusNameOwnerFlags.NONE,
                 on_bus, lambda c, n: log("ready"), None)
GLib.MainLoop().run()
