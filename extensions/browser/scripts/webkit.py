#!/usr/bin/python3 -IB
"""Shared WebKit preview code, embedded into each installed command."""
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile


def origin(url, error):
    match = re.fullmatch(r'(http://127\.0\.0\.1:([1-9][0-9]{0,4}))(?:/[^\s\\]*)?', url)
    if not match or int(match[2]) > 65535:
        error('Use http://127.0.0.1:PORT/path')
    return match[1].removesuffix(':80')


def preview(allowed, denied, *, can_navigate=lambda: True, **options):
    import gi
    gi.require_version('Gtk', '4.0')
    gi.require_version('WebKit', '6.0')
    from gi.repository import GLib, Gtk, WebKit

    view = WebKit.WebView(network_session=WebKit.NetworkSession.new_ephemeral())
    view.get_settings().set_hardware_acceleration_policy(WebKit.HardwareAccelerationPolicy.NEVER)
    window = Gtk.Window(child=view, **options)

    def policy(view, decision, kind):
        if kind == WebKit.PolicyDecisionType.NAVIGATION_ACTION:
            target = decision.get_navigation_action().get_request().get_uri()
            if can_navigate() and target.startswith(allowed + '/'):
                return False
        elif kind == WebKit.PolicyDecisionType.RESPONSE and decision.is_main_frame_main_resource():
            # The final response can follow a redirect to another origin.
            if decision.get_response().get_uri().startswith(allowed + '/'):
                return False
        elif kind != WebKit.PolicyDecisionType.NEW_WINDOW_ACTION:
            return False
        decision.ignore()
        denied()
        return True

    view.connect('decide-policy', policy)
    return GLib, WebKit, window, view


def successful(view):
    resource = view.get_main_resource()
    response = resource and resource.get_response()
    return response and 200 <= response.get_status_code() < 300
