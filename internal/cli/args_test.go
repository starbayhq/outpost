package cli

import "testing"

func TestInterruptContextSelection(t *testing.T) {
	if (options{command: "upgrade"}).needsInterruptContext(true) || !(options{command: "upgrade", yes: true}).needsInterruptContext(false) ||
		!(options{command: "upgrade", latest: true}).needsInterruptContext(false) {
		t.Fatal("only release lookup and confirmed upgrade need signal handlers")
	}
	for _, tc := range []struct {
		command       string
		stock, custom bool
	}{
		{"apply", true, true}, {"run", true, true},
		{"plan", false, true}, {"status", false, true}, {"info", false, true},
		{"doctor", false, false}, {"operations", false, false}, {"version", false, false},
		{"init", false, false}, {"secret", false, false},
	} {
		o := options{command: tc.command}
		if o.needsInterruptContext(false) != tc.stock || o.needsInterruptContext(true) != tc.custom {
			t.Errorf("unexpected interrupt handling for %s", tc.command)
		}
		o.help = true
		if o.needsInterruptContext(false) || o.needsInterruptContext(true) {
			t.Errorf("%s --help should not install signal handlers", tc.command)
		}
	}
}
