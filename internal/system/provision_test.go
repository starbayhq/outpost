package system

import (
	"slices"
	"testing"
)

func TestPathChainIncludesRootThroughLeaf(t *testing.T) {
	paths := []string{"/", "/etc", "/etc/outpost", "/etc/outpost/config.toml"}
	for i, path := range paths {
		if got := PathChain(path); !slices.Equal(got, paths[:i+1]) {
			t.Errorf("PathChain(%q) = %q", path, got)
		}
	}
}

func TestToolAssetRequiresSupportedArchitecture(t *testing.T) {
	tool := Tool{AMD64: Asset{URL: "https://example.com/amd64"}, ARM64: Asset{URL: "https://example.com/arm64"}}
	for _, arch := range []string{"amd64", "arm64"} {
		if asset, ok := ToolAsset(tool, arch); !ok || asset.URL != "https://example.com/"+arch {
			t.Errorf("unexpected asset for %s", arch)
		}
	}
	if _, ok := ToolAsset(tool, "other"); ok {
		t.Error("accepted unsupported architecture")
	}
}

func TestMutationCommandPolicy(t *testing.T) {
	for _, a := range [][]string{
		{"apt-get", "--error-on=any", "update"},
		{"apt-get", "install", "-o", "DPkg::Lock::Timeout=300", "--assume-yes", "--no-install-recommends", "--no-remove", "--", "git", "g++"},
		{"apt-get", "install", "-o", "DPkg::Lock::Timeout=300", "--assume-yes", "--no-install-recommends", "--no-remove", "--", "git", "curl", "make"},
		{"useradd", "--create-home", "--home-dir", "/home/dev", "--shell", "/bin/bash", "--user-group", "--groups", "", "--", "dev"},
	} {
		if !allowedExecute(a) {
			t.Fatal(a)
		}
	}
	for _, a := range [][]string{
		{"sh", "-c", "true"}, {"/tmp/apt-get", "--error-on=any", "update"},
		{"apt-get", "-o", "DPkg::Lock::Timeout=300", "--error-on=any", "update"},
		{"apt-get", "install", "--assume-yes", "--no-install-recommends", "--no-remove", "--", "git"},
		{"apt-get", "install", "-o", "DPkg::Lock::Timeout=301", "--assume-yes", "--no-install-recommends", "--no-remove", "--", "git"},
		{"apt-get", "install", "-o", "DPkg::Lock::Timeout=300", "--assume-yes", "--no-install-recommends", "--", "git"},
		{"apt-get", "install", "-o", "DPkg::Lock::Timeout=300", "--assume-yes", "--no-install-recommends", "--no-remove", "--", "--version"},
		{"useradd", "--create-home", "--home-dir", "/root", "--shell", "/bin/bash", "--user-group", "--groups", "", "--", "dev"},
	} {
		if allowedExecute(a) {
			t.Fatal(a)
		}
	}
}

func TestPackageCommandAdmission(t *testing.T) {
	for _, argv := range [][]string{
		{"dpkg", "--audit"}, {"apt-config", "dump"}, {"dpkg", "--print-architecture"},
		{"dpkg-query", "-W", "-f", PackageFormat, "curl", "git:amd64"},
	} {
		if !allowedQuery(argv) || allowedExecute(argv) {
			t.Fatalf("expected query only: %q", argv)
		}
	}
	for _, argv := range [][]string{
		{"dpkg", "--audit", "git"}, {"dpkg", "--print-architecture", "extra"},
		{"apt-config", "dump", "extra"}, {"dpkg-query", "-W", "-f", PackageFormat},
		{"dpkg-query", "-W", "-f", "${Package}", "git"}, AptInstall(), AptInstall("git", "curl*"),
	} {
		if allowedQuery(argv) || allowedExecute(argv) {
			t.Fatalf("admitted %q", argv)
		}
	}
	// Commands returned to callers must not alias the vectors used for admission.
	for _, argv := range [][]string{PackageLookup("git"), PackageAudit(), AptConfig(), AptUpdate(), AptInstall("git")} {
		argv[1] = "other"
		if allowedQuery(argv) || allowedExecute(argv) {
			t.Fatalf("caller changed policy: %q", argv)
		}
	}
	if packageQuery(PackageAudit()) || packageQuery(AptConfig()) {
		t.Fatal("health probes must stay live")
	}
}

func TestDoctorQueryAdmission(t *testing.T) {
	for _, tc := range []struct {
		query func() []string
		want  []string
	}{
		{FailedUnits, []string{"systemctl", "show", "--property=NFailedUnits", "--value", "--no-pager"}},
		{FilterChains, []string{"/usr/sbin/nft", "--json", "list", "chains"}},
		{func() []string { return []string{"/usr/sbin/iptables-nft-save"} }, []string{"/usr/sbin/iptables-nft-save"}},
		{func() []string { return []string{"/usr/sbin/ip6tables-nft-save"} }, []string{"/usr/sbin/ip6tables-nft-save"}},
		{AptPending, []string{"apt", "list", "-qq", "-o", "Debug::NoLocking=true",
			"-o", "Dir::Cache::pkgcache=", "-o", "Dir::Cache::srcpkgcache=",
			"-o", "APT::Cmd::Disable-Script-Warning=true", "?or(?upgradable,?exact-name(apt))"}},
	} {
		if !slices.Equal(tc.query(), tc.want) || !allowedQuery(tc.want) || allowedExecute(tc.want) || packageQuery(tc.want) {
			t.Fatalf("expected a live query only: %q", tc.want)
		}
		for i := range tc.want {
			changed := tc.query()
			changed[i] = "other"
			if allowedQuery(changed) || allowedQuery(slices.Delete(tc.query(), i, i+1)) {
				t.Fatalf("accepted altered or missing argument %d in %q", i, tc.want)
			}
		}
		if allowedQuery(append(tc.query(), "--extra")) || !allowedQuery(tc.want) {
			t.Fatalf("query admission changed: %q", tc.want)
		}
	}
}

func TestDeveloperCommandPolicy(t *testing.T) {
	u := User{Name: "dev", UID: 1000, Home: "/home/dev"}
	for _, a := range [][]string{
		{"mkdir", "-p", "--", "/home/dev/.config/nvim"},
		{"dd", "of=/home/dev/.config/nvim/init.lua", "conv=excl", "status=none"},
		{"mkdir", "-m", "0700", "--", "/home/dev/.outpost-stage"},
		{"mkdir", "-m", "0700", "--", "/home/dev/.ssh"},
		{"mv", "-T", "--", "/home/dev/.outpost-stage/new", "/home/dev/.bashrc"},
		{"rmdir", "--", "/home/dev/.outpost-stage"},
	} {
		if !AllowsDeveloperWrite(u, a, nil) {
			t.Fatal(a)
		}
	}
	for _, a := range [][]string{
		{"mkdir", "-p", "--", "/home/dev"},
		{"mkdir", "-m", "0700", "--", "/home/dev/.config/nvim"},
		{"mkdir", "-m", "0700", "--", "/home/dev/projects/.ssh"},
		{"dd", "of=/home/dev/../new", "conv=excl", "status=none"},
		{"dd", "of=/home/dev/new", "conv=notrunc", "status=none"},
		{"mv", "-T", "--", "/home/dev/new", "/home/dev/.bashrc"},
		{"rmdir", "--", "/home/dev/.config/.outpost-stage"},
		{"rmdir", "--", "/home/dev/.config"},
	} {
		if AllowsDeveloperWrite(u, a, nil) {
			t.Fatal(a)
		}
	}
}
