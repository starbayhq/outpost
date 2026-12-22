package distro

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestEmbeddedAptSources(t *testing.T) {
	for _, tc := range []struct{ text, digest, uri string }{
		{DockerSource(), "e37391f399abbe57cbd65a76baee37bed8621a7fadd25fb631e113ab5acde1ef", "URIs: https://download.docker.com/linux/" + ID + "\n"},
		{TailscaleSource(), "cea0771cebd163c0e121b1183f9d711f04b7463c54b81ef3f3828726fa0bae8a", "URIs: https://pkgs.tailscale.com/stable/" + ID + "\n"},
	} {
		sum := sha256.Sum256([]byte(tc.text))
		if hex.EncodeToString(sum[:]) != tc.digest {
			t.Error("embedded source changed", tc.uri)
		}
		for _, want := range []string{tc.uri, "\nSuites: " + Codename + "\n", "\nSigned-By:\n -----BEGIN PGP PUBLIC KEY BLOCK-----\n", "\n -----END PGP PUBLIC KEY BLOCK-----\n"} {
			if !strings.Contains(tc.text, want) {
				t.Errorf("%s lacks %q", tc.uri, want)
			}
		}
	}
}
