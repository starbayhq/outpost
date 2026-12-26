// Command starbay-outpost adds a web application component to the stock Starbay Outpost CLI.
// It demonstrates developer setup, a named operation, health checks and systemd units.
package main

import (
	"time"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/extensions/systemd"
)

func main() {
	outpost.Main(webapp)
}

// Build the second version with -ldflags '-X main.exampleRevision=v2'.
var exampleRevision = "v1"

const (
	helperPath = "/usr/local/lib/webapp/check"
	unitPath   = "/etc/systemd/system/webapp.service"
	timerPath  = "/etc/systemd/system/webapp.timer"
	secretName = "webapp-token"
)

func webapp(cfg outpost.Config) outpost.Component {
	helper := "#!/bin/sh\n/usr/bin/@GNU@test -f /etc/webapp.conf || exit 1\n"
	echoProgram := "/usr/bin/cat"
	if exampleRevision == "v2" {
		helper += "exec /usr/bin/@GNU@test -x /usr/local/bin/" + outpost.CommandName() + "\n"
		echoProgram = outpost.WithGNUCoreutils("/usr/bin/@GNU@cat")
	}
	return outpost.Component{
		Name: "webapp",
		Resources: []outpost.Resource{
			outpost.AptPackages("postgresql", "redis-server"),
			outpost.RootFile("/etc/webapp.conf", "mode=dev\n"),
			outpost.DeveloperDir(cfg.Developer, "projects/webapp"),
			outpost.Script{
				Kind:    "setup",
				Name:    "git-init",
				As:      "developer",
				Timeout: time.Minute,
				Summary: "Initialize the local webapp Git repository",
				Body:    "#!/bin/sh\nexec /usr/bin/git init --quiet -- projects/webapp\n",
				Check:   "#!/bin/sh\ntest -f projects/webapp/.git/HEAD\n",
			},
			outpost.OwnedFile(helperPath, outpost.WithGNUCoreutils(helper), 0755, []string{"/usr/bin/dash", "-n", helperPath}),
			outpost.Script{
				Kind:          "operation",
				Name:          "echo",
				As:            "developer",
				Timeout:       time.Minute,
				Summary:       "Copy input bytes to output",
				Body:          "#!/bin/sh\nexec " + echoProgram + "\n",
				Effect:        "read-only",
				Stdin:         "Public sample bytes until EOF.",
				Output:        "The same bytes on stdout.",
				Prerequisites: "Developer account.",
				Verify:        "Compare stdout byte for byte with the input.",
			},
			outpost.Script{
				Kind:    "check",
				Name:    "health",
				As:      "root",
				Timeout: time.Minute,
				Summary: "Check that the webapp helper is executable",
				Body: "#!/bin/sh\ntest -f " + helperPath +
					" && test -x " + helperPath + "\n",
			},
			outpost.Script{
				Kind:    "check",
				Name:    "secret-ready",
				As:      "root",
				Timeout: time.Minute,
				Summary: "Check " + secretName + " metadata " +
					"(store it with " + outpost.CommandName() + " secret " + secretName + ")",
				Body: outpost.WithGNUCoreutils(secretReadyProbe()),
			},
			outpost.OwnedFile(unitPath, serviceUnit, 0644),
			outpost.OwnedFile(timerPath, timerUnit, 0644),
			systemd.VerifyTimer("webapp", serviceUnit, timerUnit),
		},
	}
}

func secretReadyProbe() string {
	return `#!/bin/sh
for parent in / /etc /etc/outpost /etc/outpost/secrets; do
    [ -d "$parent" ] && [ ! -L "$parent" ] || exit 1
    metadata=$(/usr/bin/@GNU@stat --format='%a:%u' -- "$parent" 2>/dev/null) || exit 2
    mode=${metadata%:*}
    [ "${metadata#*:}" = 0 ] && [ "$((0$mode & 0022))" -eq 0 ] || exit 1
done
path=` + outpost.SecretPath(secretName) + `
[ -f "$path" ] && [ ! -L "$path" ] || exit 1
metadata=$(/usr/bin/@GNU@stat --format='%a:%u:%g:%h' -- "$path" 2>/dev/null) || exit 2
test "$metadata" = '600:0:0:1'
`
}

var serviceUnit = `[Unit]
Description=Run the Build on Outpost echo operation

[Service]
Type=oneshot
StandardInput=null
ExecStart=/usr/local/bin/` + outpost.CommandName() + ` run webapp/echo --allow-experimental-platform
`

const timerUnit = `[Unit]
Description=Run the Build on Outpost echo operation hourly

[Timer]
OnCalendar=hourly
Unit=webapp.service

[Install]
WantedBy=timers.target
`
