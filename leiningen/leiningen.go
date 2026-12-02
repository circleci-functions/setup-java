// Package leiningen installs a pinned release of Leiningen: its launch script
// from the release's tag, and the standalone jar the script runs, checked
// against the SHA-256 that script carries.
//
// The script is fetched from a tag, never from a branch: upstream's stable
// branch has carried a version and a checksum that do not belong together,
// which fails every install that trusts it.
package leiningen

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/circleci-functions/setup-java/internal/fetch"
)

// Sources are the base URLs Leiningen is fetched from.
type Sources struct {
	// Codeberg serves the launch scripts and the jar. It is where upstream
	// publishes now.
	Codeberg string
	// GitHub serves the jar only, for a release Codeberg does not have: its
	// tags are not all the release they name, so no script comes from there.
	GitHub string
}

// DefaultSources are upstream's own.
func DefaultSources() Sources {
	return Sources{Codeberg: "https://codeberg.org", GitHub: "https://github.com"}
}

func (s Sources) scriptURL(version, name string) string {
	return fmt.Sprintf("%s/leiningen/leiningen/raw/tag/%s/bin/%s", strings.TrimSuffix(s.Codeberg, "/"), version, name)
}

func (s Sources) jarURLs(version string) []string {
	jar := JarName(version)
	return []string{
		fmt.Sprintf("%s/leiningen/leiningen/releases/download/%s/%s", strings.TrimSuffix(s.Codeberg, "/"), version, jar),
		fmt.Sprintf("%s/technomancy/leiningen/releases/download/%s/%s", strings.TrimSuffix(s.GitHub, "/"), version, jar),
	}
}

var versionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// CheckVersion accepts an exact release, such as 2.13.1.
func CheckVersion(version string) error {
	if !versionPattern.MatchString(version) {
		return fmt.Errorf("--lein-version %q is not a Leiningen release: give an exact version, such as 2.13.1", version)
	}
	return nil
}

// JarName is the file name of a release's standalone jar.
func JarName(version string) string {
	return "leiningen-" + version + "-standalone.jar"
}

var (
	scriptVersion  = regexp.MustCompile(`(?m)^export LEIN_VERSION="([^"]+)"`)
	scriptChecksum = regexp.MustCompile(`(?m)^export LEIN_CHECKSUM='([^']*)'`)
	batVersion     = regexp.MustCompile(`(?mi)^set LEIN_VERSION=(\S+)`)
	sha256Hex      = regexp.MustCompile(`^[0-9a-f]{64}$`)
	wrapperMarker  = regexp.MustCompile(`Written by setup-java: runs Leiningen`)
)

// Checksum returns the SHA-256 of the jar that the launch script names, and
// fails unless the script is the one for version: a script whose version and
// checksum disagree is exactly how upstream's stable branch broke installs.
func Checksum(script []byte, version string) (string, error) {
	m := scriptVersion.FindSubmatch(script)
	if m == nil {
		return "", errors.New("the lein script sets no LEIN_VERSION")
	}
	if got := string(m[1]); got != version {
		return "", fmt.Errorf("the lein script tagged %s is for Leiningen %s", version, got)
	}
	m = scriptChecksum.FindSubmatch(script)
	if m == nil || !sha256Hex.Match(m[1]) {
		return "", fmt.Errorf("the lein script for %s carries no SHA-256 for its jar", version)
	}
	return string(m[1]), nil
}

// checkBat fails unless the Windows launch script is the one for version.
func checkBat(script []byte, version string) error {
	m := batVersion.FindSubmatch(script)
	if m == nil {
		return errors.New("lein.bat sets no LEIN_VERSION")
	}
	if got := strings.TrimSpace(string(m[1])); got != version {
		return fmt.Errorf("the lein.bat tagged %s is for Leiningen %s", version, got)
	}
	return nil
}

// Layout is where an install lives under its root:
//
//	root/libexec/lein, lein.bat  upstream's launch scripts
//	root/leiningen-<v>-standalone.jar
//	root/bin/lein, lein.bat      wrappers that run them with that jar
//
// The wrappers are what goes on PATH. They set LEIN_JAR, so the scripts run
// the jar this package checked and never download one of their own, from any
// shell, without depending on where the scripts would look by default.
type Layout struct {
	Root    string
	Version string
}

func (l Layout) BinDir() string { return filepath.Join(l.Root, "bin") }

func (l Layout) Jar() string { return filepath.Join(l.Root, JarName(l.Version)) }

func (l Layout) script(name string) string { return filepath.Join(l.Root, "libexec", name) }

// Wrappers are the names in BinDir to put on PATH, the one to run first.
func Wrappers() []string {
	if runtime.GOOS == "windows" {
		return []string{"lein.bat", "lein"}
	}
	return []string{"lein"}
}

// Installed reports whether root holds this release, whole: the wrappers, the
// scripts, and a jar that matches the checksum in the script.
func (l Layout) Installed() bool {
	script, err := os.ReadFile(l.script("lein"))
	if err != nil {
		return false
	}
	want, err := Checksum(script, l.Version)
	if err != nil {
		return false
	}
	for _, p := range append(l.scripts(), l.wrappers()...) {
		if _, err := os.Stat(p); err != nil {
			return false
		}
	}
	f, err := os.Open(l.Jar())
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	got, err := fetch.Sum(f)
	return err == nil && got == want
}

func (l Layout) scripts() []string {
	names := []string{l.script("lein")}
	if runtime.GOOS == "windows" {
		names = append(names, l.script("lein.bat"))
	}
	return names
}

func (l Layout) wrappers() []string {
	var paths []string
	for _, name := range Wrappers() {
		paths = append(paths, filepath.Join(l.BinDir(), name))
	}
	return paths
}

// Install downloads the release into a staging directory beside root, checks
// it, and only then replaces whatever is at root.
func Install(ctx context.Context, src Sources, l Layout) error {
	parent := filepath.Dir(l.Root)
	if err := os.MkdirAll(parent, 0750); err != nil {
		return err
	}
	staging, err := os.MkdirTemp(parent, filepath.Base(l.Root)+".*.download")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(staging) }()
	s := Layout{Root: staging, Version: l.Version}

	if err := os.MkdirAll(filepath.Dir(s.script("lein")), 0750); err != nil {
		return err
	}
	if err := get(ctx, src.scriptURL(l.Version, "lein"), s.script("lein")); err != nil {
		return err
	}
	script, err := os.ReadFile(s.script("lein"))
	if err != nil {
		return err
	}
	sum, err := Checksum(script, l.Version)
	if err != nil {
		return err
	}
	if err := getBat(ctx, src, s); err != nil {
		return err
	}
	if err := getJar(ctx, src.jarURLs(l.Version), s.Jar(), sum); err != nil {
		return err
	}
	for _, p := range s.scripts() {
		if err := os.Chmod(p, 0755); err != nil { //nolint:gosec // a launch script must be executable
			return err
		}
	}
	// The wrappers name the final paths, not the staging ones.
	if err := writeWrappers(s.BinDir(), l); err != nil {
		return err
	}
	if err := os.RemoveAll(l.Root); err != nil {
		return err
	}
	return os.Rename(staging, l.Root)
}

// getBat downloads lein.bat into s, on Windows only, and checks it is the one
// for s.Version.
func getBat(ctx context.Context, src Sources, s Layout) error {
	if runtime.GOOS != "windows" {
		return nil
	}
	if err := get(ctx, src.scriptURL(s.Version, "lein.bat"), s.script("lein.bat")); err != nil {
		return err
	}
	bat, err := os.ReadFile(s.script("lein.bat"))
	if err != nil {
		return err
	}
	return checkBat(bat, s.Version)
}

// get downloads url to path.
func get(ctx context.Context, url, path string) error {
	f, err := os.Create(path) //nolint:gosec // a path in a staging directory this package made
	if err != nil {
		return err
	}
	if err := fetch.Download(ctx, "lein-download", url, f); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// getJar downloads the jar from the first of urls that serves one matching
// sum.
func getJar(ctx context.Context, urls []string, path, sum string) error {
	var errs []error
	for _, url := range urls {
		err := getVerified(ctx, url, path, sum)
		if err == nil {
			return nil
		}
		errs = append(errs, err)
	}
	return fmt.Errorf("download %s: %w", filepath.Base(path), errors.Join(errs...))
}

func getVerified(ctx context.Context, url, path, sum string) error {
	f, err := os.Create(path) //nolint:gosec // a path in a staging directory this package made
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if err := fetch.Download(ctx, "lein-download", url, f); err != nil {
		return err
	}
	if err := fetch.Verify(f, sum); err != nil {
		return fmt.Errorf("%s: %w", url, err)
	}
	return f.Close()
}

// writeWrappers writes into dir the wrappers that run l's scripts with l's
// jar. A LEIN_JAR the job sets itself still wins.
func writeWrappers(dir string, l Layout) error {
	if err := os.MkdirAll(dir, 0750); err != nil {
		return err
	}
	for name, content := range wrappers(l) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0755); err != nil { //nolint:gosec // must be executable
			return err
		}
	}
	return nil
}

func wrappers(l Layout) map[string]string {
	if runtime.GOOS != "windows" {
		return map[string]string{"lein": fmt.Sprintf(`#!/bin/sh
# Written by setup-java: runs Leiningen %s with the jar setup-java checked.
LEIN_JAR="${LEIN_JAR:-%s}"
export LEIN_JAR
exec "%s" "$@"
`, l.Version, l.Jar(), l.script("lein"))}
	}
	// Git Bash runs lein.bat too: upstream's bash script hangs under it.
	bat := filepath.Join(l.BinDir(), "lein.bat")
	return map[string]string{
		"lein.bat": strings.ReplaceAll(fmt.Sprintf(`@echo off
rem Written by setup-java: runs Leiningen %s with the jar setup-java checked.
setlocal
if not defined LEIN_JAR set "LEIN_JAR=%s"
call "%s" %%*
exit /b %%ERRORLEVEL%%
`, l.Version, l.Jar(), l.script("lein.bat")), "\n", "\r\n"),
		"lein": fmt.Sprintf(`#!/bin/sh
# Written by setup-java: runs Leiningen %s with the jar setup-java checked.
exec "%s" "$@"
`, l.Version, filepath.ToSlash(bat)),
	}
}
