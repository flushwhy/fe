package update

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestChocolateyMetadata(t *testing.T) {
	id, version, err := chocolateyMetadata([]byte(`<package><metadata><id>fe</id><version>0.8.0</version></metadata></package>`))
	if err != nil || id != "fe" || version != "0.8.0" {
		t.Fatalf("got %q %q %v", id, version, err)
	}
}

func TestChocolateyMetadataRejectsMalformedXML(t *testing.T) {
	_, _, err := chocolateyMetadata([]byte("<package>"))
	if err == nil {
		t.Fatal("expected malformed nuspec to fail")
	}
}

func TestPackageOwnsPath(t *testing.T) {
	path := filepath.Clean("/usr/bin/fe")
	if !packageOwnsPath("fe: "+path+"\n", path) {
		t.Fatal("expected Fe package ownership")
	}
	if packageOwnsPath("other: "+path+"\n", path) {
		t.Fatal("accepted another package as Fe")
	}
	if packageOwnsPath("fe: /usr/local/bin/fe\n", path) {
		t.Fatal("accepted a different executable path")
	}
}

func TestDetectRequiresPackageOwnership(t *testing.T) {
	d := Detector{
		GOOS: "linux", Executable: "/usr/local/bin/fe",
		LookPath: func(name string) (string, error) {
			if name == "apt-get" || name == "dpkg-query" {
				return "/usr/bin/" + name, nil
			}
			return "", errors.New("not found")
		},
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			if len(args) > 0 && args[0] == "-S" {
				return []byte("other: /usr/local/bin/fe\n"), nil
			}
			return []byte("0.8.0"), nil
		},
	}
	if _, err := d.Detect(context.Background(), APT); err == nil {
		t.Fatal("expected unowned executable to be rejected")
	}
}

func TestDetectChocolateyUsesInstalledPackageMetadata(t *testing.T) {
	root := t.TempDir()
	payload := filepath.Join(root, "lib", "fe", "tools", "fe.exe")
	shim := filepath.Join(root, "bin", "fe.exe")
	if err := os.MkdirAll(filepath.Dir(payload), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(shim), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(payload, []byte("binary"), 0600); err != nil {
		t.Fatal(err)
	}
	nuspec := filepath.Join(root, "lib", "fe", "fe.nuspec")
	if err := os.WriteFile(nuspec, []byte("<package><metadata><id>fe</id><version>0.8.0</version></metadata></package>"), 0600); err != nil {
		t.Fatal(err)
	}

	d := Detector{
		GOOS: "windows", Executable: shim,
		Env: func(name string) string {
			if name == "ChocolateyInstall" {
				return root
			}
			return ""
		},
	}
	got, err := d.Detect(context.Background(), Chocolatey)
	if err != nil {
		t.Fatal(err)
	}
	if got.Method != Chocolatey || got.PackageVersion != "0.8.0" {
		t.Fatalf("unexpected detection: %#v", got)
	}

	d.Executable = filepath.Join(root, "other", "fe.exe")
	if _, err := d.Detect(context.Background(), Chocolatey); err == nil {
		t.Fatal("accepted an executable not owned by the Chocolatey package")
	}
}

func TestDetectAutoDoesNotGuessDirectBinary(t *testing.T) {
	d := Detector{
		GOOS: "linux", Executable: "/usr/local/bin/fe",
		LookPath: func(name string) (string, error) {
			if name == "apt-get" || name == "dpkg-query" {
				return "/usr/bin/" + name, nil
			}
			return "", errors.New("not found")
		},
		Run: func(context.Context, string, ...string) ([]byte, error) {
			return nil, errors.New("not package-owned")
		},
	}
	if got, err := d.Detect(context.Background(), Auto); err != nil || got.Method != "" {
		t.Fatalf("unknown installation should remain unclassified: %#v, %v", got, err)
	}
}

func TestPackageCandidateParsers(t *testing.T) {
	choco, err := parseChocolateyCandidate([]byte("fe|0.4.0\nfe|0.8.0\nother|9.9.9\n"))
	if err != nil || choco != "0.8.0" {
		t.Fatalf("Chocolatey candidate = %q, %v", choco, err)
	}

	brew, err := parseHomebrewCandidate([]byte(`{"formulae":[{"full_name":"flushwhy/tap/fe","versions":{"stable":"0.8.0"}}]}`))
	if err != nil || brew != "0.8.0" {
		t.Fatalf("Homebrew candidate = %q, %v", brew, err)
	}
	if _, err := parseHomebrewCandidate([]byte(`{"formulae":[{"full_name":"homebrew/core/fe","versions":{"stable":"9.9.9"}}]}`)); err == nil {
		t.Fatal("accepted an unrelated Homebrew formula")
	}

	apt, err := parseAPTCandidate([]byte("fe:\n  Installed: 0.6.0\n  Candidate: 0.8.0\n"))
	if err != nil || apt != "0.8.0" {
		t.Fatalf("APT candidate = %q, %v", apt, err)
	}
	if _, err := parseAPTCandidate([]byte("fe:\n  Installed: 0.6.0\n  Candidate: (none)\n")); err == nil {
		t.Fatal("expected missing APT candidate to fail")
	}
}

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"0.8.0", "0.7.9", 1},
		{"v0.8.0", "0.8.0", 0},
		{"0.8.0", "0.8.1", -1},
		{"0.8.0-rc.1", "0.8.0", -1},
		{"0.8.0", "0.8.0-rc.1", 1},
		{"1.0.0-rc.10", "1.0.0-rc.2", 1},
		{"1.0.0-rc.2", "1.0.0-rc.10", -1},
		{"1.0.0-alpha", "1.0.0-1", 1},
		{"1.0.0-rc.1", "1.0.0-rc.1.1", -1},
		{"1.0.0+build.2", "1.0.0+build.1", 0},
		{"1.0.0-rc.1+build.2", "1.0.0-rc.1+build.1", 0},
	}
	for _, test := range tests {
		if got := CompareVersions(test.a, test.b); got != test.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", test.a, test.b, got, test.want)
		}
	}
}

func TestUpdateCommand(t *testing.T) {
	tests := []struct {
		method Method
		name   string
		args   []string
	}{
		{Chocolatey, "choco", []string{"upgrade", "fe", "-y", "--no-progress"}},
		{Homebrew, "brew", []string{"upgrade", "flushwhy/tap/fe"}},
		{APT, "sudo", []string{"apt-get", "install", "--only-upgrade", "fe"}},
	}
	for _, test := range tests {
		got, err := UpdateCommand(test.method, "stable")
		if err != nil {
			t.Fatal(err)
		}
		if got.Name != test.name || !reflect.DeepEqual(got.Args, test.args) {
			t.Errorf("%s command = %#v", test.method, got)
		}
	}
	if _, err := UpdateCommand(Homebrew, "rolling"); err == nil {
		t.Fatal("Homebrew must not claim to publish the rolling channel")
	}
}

func TestCompareAPTVersions(t *testing.T) {
	tests := []struct {
		installed string
		release   string
		want      int
	}{
		{"0.8.0-1", "0.8.0", 0},
		{"1:0.8.0-2", "0.8.0", 0},
		{"0.7.9-1", "0.8.0", -1},
		{"0.8.0~rc1-1", "0.8.0", -1},
	}
	for _, test := range tests {
		if got := ComparePackageVersions(APT, test.installed, test.release); got != test.want {
			t.Errorf("ComparePackageVersions(APT, %q, %q) = %d, want %d", test.installed, test.release, got, test.want)
		}
	}
}

func TestDetectAutoRejectsAmbiguousPackageOwnership(t *testing.T) {
	executable := "/usr/bin/fe"
	d := Detector{
		GOOS:       "linux",
		Executable: executable,
		LookPath: func(name string) (string, error) {
			switch name {
			case "apt-get", "dpkg-query":
				return "/usr/bin/" + name, nil
			case "brew":
				return "/home/linuxbrew/.linuxbrew/bin/brew", nil
			default:
				return "", errors.New("not found")
			}
		},
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			switch {
			case strings.HasSuffix(name, "dpkg-query") && args[0] == "-S":
				return []byte("fe: " + executable + "\n"), nil
			case strings.HasSuffix(name, "dpkg-query"):
				return []byte("ii|0.8.0"), nil
			case strings.HasSuffix(name, "brew") && args[1] == "--versions":
				return []byte("fe 0.8.0"), nil
			case strings.HasSuffix(name, "brew"):
				return []byte(executable + "\n"), nil
			default:
				return nil, errors.New("unexpected command")
			}
		},
	}

	if _, err := d.Detect(context.Background(), Auto); err == nil || !strings.Contains(err.Error(), "multiple package managers") {
		t.Fatalf("expected ambiguous ownership to be rejected, got %v", err)
	}
}

func TestDetectAdditionalWindowsInstallMethods(t *testing.T) {
	cases := []struct {
		method Method
		path   string
	}{{WinGet, `C:\Users\user\AppData\Local\Microsoft\WinGet\Packages\Flushwhy.Fe_x64\fe.exe`}, {Scoop, `C:\Users\user\scoop\apps\fe\current\fe.exe`}, {MicrosoftStore, `C:\Program Files\WindowsApps\Flushwhy.Fe_1.0.0_x64\fe.exe`}}
	for _, tc := range cases {
		d := Detector{GOOS: "windows", Executable: tc.path}
		got, err := d.Detect(context.Background(), tc.method)
		if err != nil || got.Method != tc.method {
			t.Errorf("%s: %#v %v", tc.method, got, err)
		}
	}
}
func TestDetectInnoSetupInstall(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "fe.exe")
	if err := os.WriteFile(filepath.Join(root, "unins000.exe"), []byte("stub"), 0600); err != nil {
		t.Fatal(err)
	}
	d := Detector{GOOS: "windows", Executable: exe}
	got, err := d.Detect(context.Background(), InnoSetup)
	if err != nil || got.Method != InnoSetup {
		t.Fatalf("%#v %v", got, err)
	}
}
func TestDetectRPMInstall(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "fe")
	if err := os.WriteFile(exe, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	var ownershipArgs []string
	d := Detector{GOOS: "linux", Executable: exe, LookPath: func(string) (string, error) { return "/usr/bin/rpm", nil }, Run: func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if args[0] == "-qf" {
			ownershipArgs = append([]string(nil), args...)
			return []byte("fe\n"), nil
		}
		return []byte("1.0-1"), nil
	}}
	got, err := d.Detect(context.Background(), RPM)
	if err != nil || got.Method != RPM || got.PackageVersion != "1.0-1" {
		t.Fatalf("%#v %v", got, err)
	}
	resolvedExe, resolveErr := filepath.EvalSymlinks(exe)
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	if !reflect.DeepEqual(ownershipArgs, []string{"-qf", "--qf", "%{NAME}\n", resolvedExe}) {
		t.Fatalf("RPM ownership query = %#v", ownershipArgs)
	}
}
func TestUpgradeInstructionsCoverNewMethods(t *testing.T) {
	for _, m := range []Method{RPM, WinGet, Scoop, InnoSetup, MicrosoftStore} {
		if UpgradeInstructions(m) == "" {
			t.Errorf("missing instructions for %s", m)
		}
	}
}

func TestUpdateCommandsForWingetScoopRPM(t *testing.T) {
	cases := []struct {
		m    Method
		name string
		args []string
	}{{RPM, "sudo", []string{"dnf", "upgrade", "fe", "-y"}}, {WinGet, "winget", []string{"upgrade", "--id", "Flushwhy.Fe", "--exact"}}, {Scoop, "scoop", []string{"update", "fe"}}}
	for _, tc := range cases {
		got, err := UpdateCommand(tc.m, "stable")
		if err != nil || got.Name != tc.name || !reflect.DeepEqual(got.Args, tc.args) {
			t.Errorf("%s: %#v %v", tc.m, got, err)
		}
	}
}

func TestDetectRPMInstallRequiresExactPackageName(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "fe")
	if err := os.WriteFile(exe, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := Detector{GOOS: "linux", Executable: exe, LookPath: func(string) (string, error) { return "/usr/bin/rpm", nil }, Run: func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if args[0] == "-qf" {
			return []byte("not-fe\n"), nil
		}
		return []byte("1.0-1"), nil
	}}
	if _, err := d.Detect(context.Background(), RPM); err == nil {
		t.Fatal("expected unrelated package name to be rejected")
	}
}

func TestParseRPMCandidate(t *testing.T) {
	got, err := parseRPMCandidate([]byte("Name : fe\nVersion : 1.2.3\nRelease : 4\n"))
	if err != nil || got != "1.2.3" {
		t.Fatalf("parseRPMCandidate() = %q, %v", got, err)
	}
}

[executed on device: mac.local (effa804b-2506-43be-be11-e66a5653a621)]