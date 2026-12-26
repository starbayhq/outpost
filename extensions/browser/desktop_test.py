"""Exercise the desktop launcher without running a service, display or GUI."""
import contextlib
import io
import os
from pathlib import Path
import runpy
import stat
import subprocess
import sys
import tempfile
from unittest.mock import MagicMock, patch

helper = Path(__file__).with_name('scripts') / 'outpost-desktop'
common = runpy.run_path(str(helper.with_name('webkit.py')))
main = runpy.run_path(str(helper), init_globals=common)['main']
desktop = main.__globals__
unit = 'outpost-desktop-demo.service'
token = 'a' * 32
directory = 'outpost-desktop-' + token
viewer = desktop['runtime'] / directory / 'viewer.sock'
running = f'demo running {viewer}'
properties = f"""Id={unit}
LoadState=loaded
Transient=yes
RuntimeDirectory={directory}
ActiveState=active
"""
url = 'http://127.0.0.1:3000/preview'


def invoke(*args, uid=1000, code=0, data=properties):
    stdout = io.StringIO()
    stderr = io.StringIO()
    with patch.object(os, 'getuid', return_value=uid), patch.object(os, 'geteuid', return_value=uid), \
            patch.object(os, 'umask'), patch.object(Path, 'read_text', return_value='0::/user@1000.service/app.slice'), \
            patch.object(subprocess, 'run') as run, patch.object(os, 'execve', side_effect=SystemExit(0)) as execute, \
            patch.object(desktop['secrets'], 'token_hex', return_value=token), \
            contextlib.redirect_stdout(stdout), contextlib.redirect_stderr(stderr):
        run.return_value.stdout = data
        try:
            actual = main(list(args))
        except SystemExit as error:
            actual = error.code
        assert (actual or 0) == code, (args, actual, stderr.getvalue())
        if code == 2:
            assert not stdout.getvalue() and not execute.called and 'private' not in stderr.getvalue()
        for call in run.call_args_list:
            assert call.kwargs['env'] == desktop['manager_env']
            assert call.kwargs['check'] and call.kwargs['timeout']
        return stdout.getvalue().strip(), [c.args[0] for c in run.call_args_list], execute


with patch.dict(os.environ, {'SECRET': 'private', 'DISPLAY': ':7', 'DBUS_SESSION_BUS_ADDRESS': 'private'}, clear=True), \
        patch.dict(desktop, private=MagicMock()):
    for args in (('start', 'demo', '--timeout', '0'), ('start', 'demo', '--timeout', '86401'),
                 ('start', 'demo', '--timeout', '3s'), ('start', '../bad'), ('status', '*'),
                 ('stop', '--user'), ('status', 'demo', 'extra'), ('exec', 'demo', 'cmd'),
                 ('exec', 'demo', '--'), ('exec', 'demo', '--', ''), ('browse', 'demo')):
        assert not invoke(*args, code=2)[1]
    assert not invoke('start', 'demo', uid=0, code=2)[1]
    for bad in ('file:///tmp/page', 'http://127.0.0.1:80@example.com/', 'http://127.0.0.1:65536',
                'http://127.0.0.1:0', 'http://127.0.0.1:9/\\private', 'http://localhost:8080/'):
        assert not invoke('browse', 'demo', bad, code=2)[1]
    with patch.dict(os.environ, {'WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS': '1'}):
        assert not invoke('browse', 'demo', url, code=2)[1]
    assert invoke('list', data='')[0] == ''
    assert invoke('status', 'demo')[0] == running
    assert invoke('status', 'demo', code=3, data=properties.replace('loaded', 'not-found'))[0] == 'demo missing'
    for bad in (properties.replace('yes', 'no'), properties.replace(directory, '../private'),
                properties.replace(unit, 'unrelated.service'), properties * 2):
        assert len(invoke('stop', 'demo', data=bad, code=2)[1]) == 1
    assert invoke('list', data=properties + '\n' + properties.replace('yes', 'no'))[0] == running
    assert invoke('stop', 'demo')[1][-1][-2:] == ['stop', unit]
    assert len(invoke('exec', 'demo', '--', 'cmd', data=properties.replace('active', 'deactivating'), code=2)[1]) == 1
    for args, seconds in (((), '1800'), (('--timeout', '86400'), '86400')):
        line, (start,), _ = invoke('start', 'demo', *args)
        assert line == running and start[-2:] == [str(helper), '_session']
        assert {'--unit=' + unit, '--collect', '--slice-inherit', '--service-type=notify',
                '--property=RuntimeDirectory=' + directory, '--property=RuntimeDirectoryMode=0700',
                '--property=RuntimeMaxSec=' + seconds + 's', '--property=StandardError=null'} <= set(start)
    command = ['printf', '%s', '$HOME %i; literal']
    execute = invoke('exec', 'demo', '--', *command)[2]
    path, args, env = execute.call_args.args
    assert path == '/usr/bin/systemd-run' and env == desktop['manager_env']
    assert args[-5:] == [str(helper), '_exec', *command] and '--expand-environment=no' in args
    line, (_, browser), _ = invoke('browse', 'demo', url)
    assert browser[-3:] == [str(helper), '_browse', url] and line == 'demo opened'
    for client in (args, browser):
        assert {'--property=BindsTo=' + unit, '--property=After=' + unit,
                '--working-directory=' + str(viewer.parent), '--collect'} <= set(client)
    desktop['private'].assert_any_call(viewer, stat.S_IFSOCK | 0o600)


# Drive the GTK callbacks without loading a browser or contacting a server.
gi = MagicMock()
webkit = gi.repository.WebKit
view = webkit.WebView.return_value
callbacks = {}
view.connect.side_effect = lambda event, handler: callbacks.update({event: handler})
with patch.dict(sys.modules, {'gi': gi, 'gi.repository': gi.repository}), patch.dict(desktop, ready=MagicMock()):
    desktop['browse'](url, 'manager')
    webkit.NetworkSession.new_ephemeral.assert_called_once_with()
    view.load_uri.assert_called_once_with(url)
    view.get_main_resource().get_response().get_status_code.return_value = 200
    callbacks['load-changed'](view, webkit.LoadEvent.FINISHED)
    desktop['ready'].assert_called_once_with('manager')
    types = webkit.PolicyDecisionType
    policy = callbacks['decide-policy']
    decision = MagicMock()
    target = decision.get_navigation_action().get_request().get_uri
    target.return_value = url + '/next'
    assert not policy(view, decision, types.NAVIGATION_ACTION)
    target.return_value = 'http://127.0.0.1:30001/'
    assert policy(view, decision, types.NAVIGATION_ACTION)
    assert policy(view, decision, types.NEW_WINDOW_ACTION)
    decision.is_main_frame_main_resource.return_value = True
    decision.get_response().get_uri.return_value = 'https://example.com/'
    assert policy(view, decision, types.RESPONSE)
    assert decision.ignore.call_count == 3
    loop = gi.repository.GLib.MainLoop.return_value
    callbacks['load-failed']()
    loop.quit.assert_not_called()
    desktop['ready'].reset_mock()

    def fail_then_finish():
        callbacks['load-failed']()
        callbacks['load-changed'](view, webkit.LoadEvent.FINISHED)

    loop.run.side_effect = fail_then_finish
    assert desktop['browse'](url, 'manager') == 1
    loop.quit.assert_called_once()
    desktop['ready'].assert_not_called()


with tempfile.TemporaryDirectory() as root, patch.dict(desktop, runtime=Path(root)):
    work = Path(root, directory)
    work.mkdir(mode=0o700)
    auth = work / 'Xauthority'
    auth.touch(mode=0o600)
    server, wm = MagicMock(), MagicMock()
    server.stdout.readline.return_value = '123\n'
    with patch.object(os, 'chdir'), patch.object(os, 'wait') as wait, \
            patch.object(desktop['secrets'], 'randbelow', return_value=23), \
            patch.object(desktop['secrets'], 'token_hex', return_value=token), \
            patch.dict(desktop, private=MagicMock(), ready=MagicMock()), \
            patch.object(subprocess, 'Popen', side_effect=[server, wm]) as spawn, \
            patch.object(subprocess, 'run') as run:
        run.return_value.returncode = 0
        try:
            desktop['session'](work, 'manager')
        except SystemExit as error:
            assert error.code == 1 and wait.called
        else:
            raise AssertionError('loss of an essential process must end the session')
        desktop['private'].assert_any_call(work / 'viewer.sock', stat.S_IFSOCK | 0o600)
        desktop['ready'].assert_called_once_with('manager')
        xauth = run.call_args_list[0]
        assert xauth.kwargs['input'] == f'add :123 MIT-MAGIC-COOKIE-1 {token}\n'
        assert xauth.args[0] == ['/usr/bin/xauth', '-q']
        x, wm = spawn.call_args_list
        assert wm.args[0] == ['/usr/bin/openbox', '--sm-disable']
        flags = x.args[0]
        assert flags[0:2] == ['/usr/bin/Xtigervnc', ':123'] and '-ac' not in flags
        for flag, value in (('-nolisten', 'tcp'), ('-rfbport', '-1'), ('-rfbunixmode', '0600'),
                            ('-rfbunixpath', str(work / 'viewer.sock')), ('-auth', str(auth))):
            assert flags[flags.index(flag) + 1] == value
        assert {'-AcceptCutText=0', '-SendCutText=0', '-noclipboard'} <= set(flags)
    env = desktop['client_environment'](work)
    assert env == x.kwargs['env'] == wm.kwargs['env']
    assert env['HOME'] == env['XDG_RUNTIME_DIR'] == str(work) and env['DISPLAY'] == ':123'
    assert env['XAUTHORITY'] == str(auth) and 'SECRET' not in env and 'DBUS_SESSION_BUS_ADDRESS' not in env
    with patch.object(subprocess, 'run') as capture, contextlib.redirect_stdout(io.StringIO()) as output:
        desktop['screenshot'](work, env)
        image = Path(output.getvalue().strip())
        assert capture.call_args.args[0] == ['/usr/bin/scrot', '-']
        assert image.parent == work and stat.S_IMODE(image.stat().st_mode) == 0o600
        capture.side_effect = subprocess.TimeoutExpired('scrot', 10)
        try:
            desktop['screenshot'](work, env)
        except subprocess.TimeoutExpired:
            assert list(work.glob('*.png')) == [image]
        else:
            raise AssertionError('capture failure ignored')
    work.chmod(0o755)
    with contextlib.redirect_stderr(io.StringIO()):
        try:
            desktop['client_environment'](work)
        except SystemExit as error:
            assert error.code == 2
        else:
            raise AssertionError('accepted a shared session directory')
