package clitest_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/circleci-functions/setup-java/internal/testing/fakelein"
)

// leinFixture is a fixture plus a fake of Leiningen's release hosts.
type leinFixture struct {
	fixture
	lein *fakelein.Server
}

func newLeinFixture(t *testing.T, releases ...fakelein.Release) leinFixture {
	t.Helper()
	if len(releases) == 0 {
		releases = []fakelein.Release{{Version: "2.13.1"}}
	}
	return leinFixture{fixture: newFixture(t), lein: fakelein.New(t, releases...)}
}

func (f leinFixture) install(t *testing.T, args ...string) (string, error) {
	t.Helper()
	return f.fixture.install(t, append(args, "--lein-url", f.lein.Codeberg, "--lein-mirror-url", f.lein.GitHub)...)
}

// leinVersion runs the lein in the fixture's bin dir as a later step would:
// by name, with that bin dir on PATH and no LEIN_JAR of its own.
func (f leinFixture) leinVersion(t *testing.T) string {
	t.Helper()
	cmd := exec.Command(filepath.Join(f.binDir, "lein"), "version")
	cmd.Env = f.s.CmdEnv(append(os.Environ(), "PATH="+f.binDir+string(os.PathListSeparator)+os.Getenv("PATH"), "LEIN_JAR="))
	out, err := cmd.CombinedOutput()
	assert.NilError(t, err, "lein version: %s", out)
	return strings.TrimSpace(string(out))
}

var installLein = []string{"--distribution", "temurin", "--java-version", "21", "--lein-version", "2.13.1"}

func TestCLI_Install_Lein(t *testing.T) {
	f := newLeinFixture(t)
	out, err := f.install(t, installLein...)
	assert.NilError(t, err, "output: %s", out)
	assert.Assert(t, strings.Contains(out, "Leiningen 2.13.1 installed at "+filepath.Join(f.s.InstallDir, "lein-2.13.1")), "output: %s", out)

	got := f.leinVersion(t)
	assert.Assert(t, strings.HasPrefix(got, "Leiningen 2.13.1 on Java"), got)
	assert.Assert(t, strings.Contains(got, "21.0.6"), "lein runs the JDK setup-java installed: %s", got)
	_, err = os.Stat(filepath.Join(f.s.Home, ".lein", "self-installs"))
	assert.Assert(t, os.IsNotExist(err), "lein ran the jar setup-java checked, rather than downloading its own")
}

func TestCLI_Install_Lein_Cache(t *testing.T) {
	f := newLeinFixture(t)

	out, err := f.install(t, installLein...)
	assert.NilError(t, err, "output: %s", out)
	out, err = f.install(t, installLein...)
	assert.NilError(t, err, "output: %s", out)
	assert.Equal(t, f.lein.JarDownloads(), 1, "an install already there is used as it is")

	assert.NilError(t, os.RemoveAll(f.s.InstallDir))
	out, err = f.install(t, installLein...)
	assert.NilError(t, err, "output: %s", out)
	assert.Assert(t, strings.Contains(out, "restored Leiningen 2.13.1 from cache"), "output: %s", out)
	assert.Equal(t, f.lein.JarDownloads(), 1)
	assert.Assert(t, strings.HasPrefix(f.leinVersion(t), "Leiningen 2.13.1 "))

	assert.NilError(t, os.RemoveAll(f.s.InstallDir))
	out, err = f.install(t, append(installLein, "--cache=false")...)
	assert.NilError(t, err, "output: %s", out)
	assert.Assert(t, !strings.Contains(out, "Leiningen 2.13.1 from cache"), "output: %s", out)
	assert.Equal(t, f.lein.JarDownloads(), 2)
}

func TestCLI_Install_Lein_Rejects(t *testing.T) {
	tests := []struct {
		name    string
		release fakelein.Release
		args    []string
		want    string
	}{
		{name: "not an exact version", args: []string{"--lein-version", "2.13"}, want: `--lein-version "2.13" is not a Leiningen release`},
		{name: "a branch", args: []string{"--lein-version", "stable"}, want: `--lein-version "stable" is not a Leiningen release`},
		{name: "no default JDK", args: []string{"--lein-version", "2.13.1", "--make-default-jdk=false"}, want: "--lein-version needs --make-default-jdk"},
		{
			name:    "a script for another release",
			release: fakelein.Release{Version: "2.13.1", ScriptVersion: "2.12.0"},
			args:    []string{"--lein-version", "2.13.1"},
			want:    "the lein script tagged 2.13.1 is for Leiningen 2.12.0",
		},
		{
			name:    "a jar that doesn't match",
			release: fakelein.Release{Version: "2.13.1", CorruptJar: true},
			args:    []string{"--lein-version", "2.13.1"},
			want:    "checksum mismatch",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			release := tc.release
			if release.Version == "" {
				release.Version = "2.13.1"
			}
			f := newLeinFixture(t, release)
			out, err := f.install(t, append([]string{"--distribution", "temurin", "--java-version", "21"}, tc.args...)...)
			assert.Assert(t, err != nil, "expected a non-zero exit; output: %s", out)
			assert.Assert(t, strings.Contains(out, tc.want), "want %q in output: %s", tc.want, out)
			entries, _ := os.ReadDir(f.binDir)
			assert.Equal(t, len(entries), 0, "nothing is linked after a failure")
		})
	}
}
