// Package systemd builds optional unit setup and status scripts.
package systemd

import (
	"crypto/sha256"
	_ "embed"
	"fmt"
	"regexp"
	"time"

	"github.com/starbayhq/outpost"
)

//go:embed units.sh
var units string

//go:embed health.sh
var health string

var valid = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// VerifyTimer follows two OwnedFile declarations in /etc/systemd/system.
// It reloads stale definitions without starting or enabling either unit.
func VerifyTimer(name, service, timer string) outpost.Script {
	if !valid.MatchString(name) {
		return outpost.Script{}
	}
	check := fmt.Sprintf("#!/bin/bash\nunit=/etc/systemd/system/%s\nservice=%x\ntimer=%x\n",
		name, sha256.Sum256([]byte(service)), sha256.Sum256([]byte(timer))) + units
	return outpost.Script{Name: "verify-units", Kind: "setup", As: "root", Timeout: time.Minute,
		Summary: "Verify and load " + name + ".service and .timer definitions",
		Body:    check + "exec systemctl daemon-reload\n", Check: check + "loaded\n"}
}

// Service checks an active service and, for a nonzero port, loopback HTTP /healthz.
func Service(name string, port uint16) outpost.Script {
	return probe(name, "service", int64(port))
}

// Backup checks an active timer and a fresh /var/lib/NAME/success marker.
func Backup(name string, maxAge time.Duration) outpost.Script {
	if maxAge < time.Second {
		return outpost.Script{}
	}
	return probe(name, "backup", int64(maxAge/time.Second))
}

func probe(name, kind string, value int64) outpost.Script {
	if !valid.MatchString(name) {
		return outpost.Script{}
	}
	return outpost.Script{Name: name, Kind: "check", As: "root", Timeout: 15 * time.Second,
		Summary: "Check " + name + " " + kind + " health",
		Body:    fmt.Sprintf("#!/bin/bash\nname=%s kind=%s value=%d\n", name, kind, value) + health}
}
