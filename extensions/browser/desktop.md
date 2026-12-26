# Temporary developer desktops

Use this optional Starbay Outpost extension when an agent and a developer need to interact with the same application on a headless server. For a single web screenshot, see [the headless helper](../../docs/extensions.md#headless-browser-checks).

Add `usermanager.Component` to the custom build, followed by a component of your own that returns these resources. Give this component its own `apt-packages` row. The [user manager](../usermanager/) keeps the desktop available across SSH logins.

```go
func desktopComponent(outpost.Config) outpost.Component {
    return outpost.Component{
        Name:      "desktop",
        Requires:  []string{"user-manager"},
        Resources: browser.WithDesktop(),
    }
}
```

Import `github.com/starbayhq/outpost/extensions/browser`. Use `WithDesktop()` once in place of `Resources()`. This adds `/usr/local/bin/outpost-desktop` to the headless helper and requests Ubuntu’s `xvfb`, `tigervnc-standalone-server`, `xauth`, `openbox`, `scrot`, `xdotool`, `python3-gi`, `gir1.2-webkit-6.0`, `fonts-dejavu-core` and `fonts-liberation`. Review the package footprint and keep WebKit updated. The helper needs a running systemd user manager and user bus. Installation starts no desktop and changes no SSH or firewall settings.

## Drive a session

Work as the developer. In this example a trusted app is already serving on the VPS at `http://127.0.0.1:3000/`. The helper starts no web server.

```sh
outpost-desktop start demo --timeout 1800
outpost-desktop list
outpost-desktop browse demo http://127.0.0.1:3000/
outpost-desktop screenshot demo
outpost-desktop exec demo -- xdotool key Tab
outpost-desktop screenshot demo
outpost-desktop status demo
```

- `start` waits for a 1280×800 X display and Openbox. Names take up to 63 lowercase letters, digits and hyphens, starting with a letter or digit. The lifetime is 1 to 86400 seconds, default 1800. Activity does not extend it.
- `list` and `status` give the name, state and viewer socket path while running. `status` exits 0 for running, 1 for another known state, 3 for missing and 2 for errors.
- `browse` opens a new WebKitGTK window with ephemeral website data and waits for the first successful page load. Give an HTTP URL with an explicit port on `127.0.0.1`. Navigation stays on that origin and popups are blocked. Pages can still make other network requests. Use trusted applications. If the sandbox cannot start, resolve the host issue without disabling the sandbox.
- `exec` runs a foreground command with literal arguments, forwards its streams and waits for it to end. Use [xdotool](https://manpages.ubuntu.com/manpages/resolute/man1/xdotool.1.html) for input. The working directory, home, temporary directory and XDG runtime directory are private to the desktop. Use absolute paths for projects and commands outside `/usr/local/bin:/usr/bin:/bin`.
- `screenshot` prints a fresh private PNG path (mode `0600`). Keep captures small in number. The runtime directory uses memory. Save any needed results privately before stopping.

Each desktop has a separate X cookie. [Xtigervnc](https://manpages.ubuntu.com/manpages/resolute/man1/Xtigervnc.1.html) disables TCP for X11 and VNC. VNC uses a Unix socket with mode `0600` inside the session directory with mode `0700`. Socket access grants control without another password. VNC clipboard transfer is disabled.

**Everyone using this developer account shares its privileges.** Any process running as the developer can reach the socket, read screenshots, observe keystrokes or control the session. Programs you launch can access the developer’s files and network or open listeners of their own. Keep credentials out of the desktop, commands, URLs and names. Systemd can record command lines. Use separate accounts or machines for separate trust boundaries.

## Hand off over SSH

Pause agent input and screenshot collection before taking over. Agree who has control. The helper does not enforce exclusive access. Get the last field from `outpost-desktop status demo` on the VPS. It changes on each start.

On a local Unix workstation with [OpenSSH socket forwarding](https://manpages.ubuntu.com/manpages/resolute/man1/ssh.1.html) permitted by the server, paste the remote path when prompted. Replace `dev@example.com` with the verified login. Keep this terminal open.

```sh
(
    local_dir=$(mktemp -d /tmp/outpost-view.XXXXXXXX) || exit 1
    trap 'rm -f -- "$local_dir/viewer.sock"; rmdir -- "$local_dir"' EXIT
    printf 'Remote viewer socket: '
    IFS= read -r remote || exit 1
    printf 'Local viewer socket: %s/viewer.sock\n' "$local_dir"
    ssh -a -x -N -T -o ExitOnForwardFailure=yes -o StreamLocalBindMask=0177 \
        -L "$local_dir/viewer.sock:$remote" dev@example.com
)
```

In another **local** terminal, use the [TigerVNC viewer](https://github.com/TigerVNC/tigervnc/blob/v1.15.0/vncviewer/vncviewer.man) with Unix socket support. Ubuntu’s `tigervnc-viewer` provides `xtigervncviewer`. Paste the local path printed above. SSH protects the connection between machines. Never forward the socket to a TCP port.

```sh
printf 'Local viewer socket: '
IFS= read -r viewer
xtigervncviewer -SecurityTypes=None -SendClipboard=0 -AcceptClipboard=0 "$viewer"
```

Close the viewer and press Ctrl+C in the tunnel terminal. Tell the agent when it can resume. Disconnecting leaves the desktop running. When finished, run this on the VPS.

```sh
outpost-desktop stop demo
```

Stop, timeout or loss of X or Openbox ends the transient desktop. [Systemd](https://manpages.ubuntu.com/manpages/resolute/man5/systemd.unit.5.html) ties application services to the desktop and removes its runtime directory, including screenshots. Files written elsewhere can persist. A reboot clears sessions. If startup fails, check `list` for a name collision and confirm the developer’s user manager and Ubuntu packages are available.

## Checks

Run `go test ./extensions/browser ./cmd/agent-outpost` and `python3 -IB extensions/browser/desktop_test.py` from the repository root for fake-host and launcher tests. The [disposable guest checks](../../tests/integration/guest/desktop.sh) exercise the viewer handshake, listener checks, X authentication, browser input, screenshots and cleanup. Test the tunnel and viewer separately on a disposable guest before relying on a workstation’s forwarding settings.
