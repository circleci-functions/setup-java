package leiningen_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/skip"

	"github.com/circleci-functions/setup-java/internal/testing/fakelein"
	"github.com/circleci-functions/setup-java/leiningen"
)

func TestCheckVersion(t *testing.T) {
	for _, v := range []string{"2.13.1", "2.9.10", "10.0.0"} {
		assert.NilError(t, leiningen.CheckVersion(v), v)
	}
	for _, v := range []string{"", "2.13", "latest", "stable", "v2.13.1", "2.13.1-SNAPSHOT", ">=2.12", "2.13.x"} {
		err := leiningen.CheckVersion(v)
		assert.ErrorContains(t, err, "is not a Leiningen release", v)
	}
}

func TestChecksum(t *testing.T) {
	const sum = "2e4c36cbaef717d0fa589a1f95e4c526a1cb6c35b48dc92e6dbb30d6f8595b5c"
	script := func(version, checksum string) []byte {
		return []byte("#!/usr/bin/env bash\n\nexport LEIN_VERSION=\"" + version + "\"\n# Must be sha256sum\nexport LEIN_CHECKSUM='" + checksum + "'\n")
	}

	got, err := leiningen.Checksum(script("2.13.1", sum), "2.13.1")
	assert.NilError(t, err)
	assert.Equal(t, got, sum)

	tests := []struct {
		name   string
		script []byte
		want   string
	}{
		{name: "another release", script: script("2.12.1-SNAPSHOT", sum), want: "the lein script tagged 2.13.1 is for Leiningen 2.12.1-SNAPSHOT"},
		{name: "no version", script: []byte("export LEIN_CHECKSUM='" + sum + "'\n"), want: "sets no LEIN_VERSION"},
		{name: "no checksum", script: []byte("export LEIN_VERSION=\"2.13.1\"\n"), want: "carries no SHA-256"},
		{name: "a checksum that is not one", script: script("2.13.1", "abc"), want: "carries no SHA-256"},
		{name: "an HTML error page", script: []byte("<html>Not found</html>"), want: "sets no LEIN_VERSION"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := leiningen.Checksum(tc.script, "2.13.1")
			assert.ErrorContains(t, err, tc.want)
		})
	}
}

func layout(t *testing.T, version string) leiningen.Layout {
	t.Helper()
	return leiningen.Layout{Root: filepath.Join(t.TempDir(), "lein-"+version), Version: version}
}

func sources(srv *fakelein.Server) leiningen.Sources {
	return leiningen.Sources{Codeberg: srv.Codeberg, GitHub: srv.GitHub}
}

func TestInstall(t *testing.T) {
	srv := fakelein.New(t, fakelein.Release{Version: "2.13.1"})
	l := layout(t, "2.13.1")
	assert.NilError(t, os.MkdirAll(filepath.Join(l.Root, "stale"), 0750))

	assert.Assert(t, !l.Installed())
	assert.NilError(t, leiningen.Install(context.Background(), sources(srv), l))
	assert.Assert(t, l.Installed())

	jar, err := os.ReadFile(l.Jar())
	assert.NilError(t, err)
	assert.DeepEqual(t, jar, fakelein.Jar("2.13.1"))
	_, err = os.Stat(filepath.Join(l.Root, "stale"))
	assert.Assert(t, os.IsNotExist(err), "an earlier install at root is replaced")
	entries, err := os.ReadDir(filepath.Dir(l.Root))
	assert.NilError(t, err)
	assert.Equal(t, len(entries), 1, "the staging directory is cleaned up: %v", entries)
	for _, name := range leiningen.Wrappers() {
		wrapper, err := os.ReadFile(filepath.Join(l.BinDir(), name))
		assert.NilError(t, err)
		assert.Assert(t, strings.Contains(string(wrapper), filepath.Base(l.Jar())), "the %s wrapper names the jar: %s", name, wrapper)
		assert.Assert(t, !strings.Contains(string(wrapper), ".download"), "the %s wrapper names the final paths, not the staging ones: %s", name, wrapper)
	}
}

func TestInstall_WrapperRunsTheCheckedJar(t *testing.T) {
	skip.If(t, runtime.GOOS == "windows", "the fake lein script is a shell script")
	srv := fakelein.New(t, fakelein.Release{Version: "2.13.1"})
	l := layout(t, "2.13.1")
	assert.NilError(t, leiningen.Install(context.Background(), sources(srv), l))

	cmd := exec.Command(filepath.Join(l.BinDir(), "lein"), "version")
	cmd.Env = append(os.Environ(), "LEIN_JAR=")
	out, err := cmd.CombinedOutput()
	assert.NilError(t, err, "output: %s", out)
	assert.Assert(t, strings.HasPrefix(string(out), "Leiningen 2.13.1 on Java"), "output: %s", out)
}

func TestInstall_FallsBackToGitHubForTheJar(t *testing.T) {
	srv := fakelein.New(t, fakelein.Release{Version: "2.13.0", NoCodebergJar: true})
	l := layout(t, "2.13.0")
	assert.NilError(t, leiningen.Install(context.Background(), sources(srv), l))
	assert.Assert(t, l.Installed())
	assert.Equal(t, srv.JarDownloads(), 1)
}

func TestInstall_Rejects(t *testing.T) {
	tests := []struct {
		name    string
		release fakelein.Release
		version string
		want    string
	}{
		{name: "a script for another release", release: fakelein.Release{Version: "2.13.1", ScriptVersion: "2.12.0"}, version: "2.13.1", want: "the lein script tagged 2.13.1 is for Leiningen 2.12.0"},
		{name: "a jar that doesn't match", release: fakelein.Release{Version: "2.13.1", CorruptJar: true}, version: "2.13.1", want: "checksum mismatch"},
		{name: "an unpublished release", release: fakelein.Release{Version: "2.13.1"}, version: "2.99.0", want: "404"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := fakelein.New(t, tc.release)
			l := layout(t, tc.version)
			err := leiningen.Install(context.Background(), sources(srv), l)
			assert.ErrorContains(t, err, tc.want)
			_, statErr := os.Stat(l.Root)
			assert.Assert(t, os.IsNotExist(statErr), "nothing is installed after a failure")
		})
	}
}

func TestInstalled_RejectsAPartialInstall(t *testing.T) {
	srv := fakelein.New(t, fakelein.Release{Version: "2.13.1"})
	l := layout(t, "2.13.1")
	assert.NilError(t, leiningen.Install(context.Background(), sources(srv), l))

	assert.NilError(t, os.WriteFile(l.Jar(), []byte("truncated"), 0600))
	assert.Assert(t, !l.Installed(), "a jar that doesn't match the script's checksum is not an install")

	assert.NilError(t, os.Remove(l.Jar()))
	assert.Assert(t, !l.Installed())
}

func TestLink_IntoBinDir(t *testing.T) {
	skip.If(t, runtime.GOOS == "windows", "the fake lein script is a shell script")
	srv := fakelein.New(t, fakelein.Release{Version: "2.13.1"})
	l := layout(t, "2.13.1")
	assert.NilError(t, leiningen.Install(context.Background(), sources(srv), l))

	bin := t.TempDir()
	dir, err := leiningen.Link(l, leiningen.LinkOptions{BinDir: bin})
	assert.NilError(t, err)
	assert.Equal(t, dir, bin)

	cmd := exec.Command(filepath.Join(bin, "lein"), "version")
	cmd.Env = append(os.Environ(), "LEIN_JAR=")
	out, err := cmd.CombinedOutput()
	assert.NilError(t, err, "output: %s", out)
	assert.Assert(t, strings.HasPrefix(string(out), "Leiningen 2.13.1 "), "output: %s", out)
}
