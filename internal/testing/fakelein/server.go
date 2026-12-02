// Package fakelein serves stand-ins for Leiningen's releases, under the paths
// Codeberg and GitHub serve them from, so tests can install Leiningen without
// the network. Its lein script is a shell script that answers `lein version`
// only when LEIN_JAR names the jar it was released with.
package fakelein

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Release is one Leiningen release the server publishes.
type Release struct {
	Version string
	// ScriptVersion is the LEIN_VERSION its script sets, defaulting to Version.
	// Set it to something else to serve a script that names another release.
	ScriptVersion string
	// NoCodebergJar leaves the jar off Codeberg, so it comes only from GitHub.
	NoCodebergJar bool
	// CorruptJar serves a jar that doesn't match the script's checksum, from
	// both hosts.
	CorruptJar bool
}

// Server is a running fake of both hosts, one under /codeberg and one under
// /github.
type Server struct {
	// Codeberg and GitHub are the base URLs to install from.
	Codeberg, GitHub string

	releases map[string]Release
	mu       sync.Mutex
	jars     int
}

// New starts a server publishing releases, and stops it when t ends.
func New(t *testing.T, releases ...Release) *Server {
	t.Helper()
	s := &Server{releases: map[string]Release{}}
	for _, r := range releases {
		if r.ScriptVersion == "" {
			r.ScriptVersion = r.Version
		}
		s.releases[r.Version] = r
	}
	srv := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(srv.Close)
	s.Codeberg, s.GitHub = srv.URL+"/codeberg", srv.URL+"/github"
	return s
}

// JarDownloads counts the jars served.
func (s *Server) JarDownloads() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.jars
}

// Jar is the content of a release's jar.
func Jar(version string) []byte {
	return []byte("fake leiningen " + version + " standalone jar\n")
}

// Script is the lein script of a release whose jar is jar.
func Script(r Release) string {
	sum := sha256.Sum256(Jar(r.Version))
	return fmt.Sprintf(`#!/bin/sh
export LEIN_VERSION="%s"
export LEIN_CHECKSUM='%s'
case "$1" in
version)
	if [ "$(cat "$LEIN_JAR" 2>/dev/null)" != "fake leiningen %s standalone jar" ]; then
		echo "LEIN_JAR=$LEIN_JAR is not the %s jar" >&2
		exit 1
	fi
	echo "Leiningen %s on Java $(java -version 2>&1 | head -n 1)"
	;;
esac
`, r.ScriptVersion, hex.EncodeToString(sum[:]), r.Version, r.Version, r.ScriptVersion)
}

// Bat is the lein.bat of a release.
func Bat(r Release) string {
	return "@echo off\r\nset LEIN_VERSION=" + r.ScriptVersion + "\r\necho Leiningen " + r.ScriptVersion + " on Java\r\n"
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	host, path, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	switch {
	case host == "codeberg" && strings.HasPrefix(path, "leiningen/leiningen/raw/tag/"):
		version, name, _ := strings.Cut(strings.TrimPrefix(path, "leiningen/leiningen/raw/tag/"), "/bin/")
		rel, ok := s.releases[version]
		switch {
		case !ok:
			http.NotFound(w, r)
		case name == "lein":
			_, _ = w.Write([]byte(Script(rel)))
		case name == "lein.bat":
			_, _ = w.Write([]byte(Bat(rel)))
		default:
			http.NotFound(w, r)
		}
	case host == "codeberg" && strings.HasPrefix(path, "leiningen/leiningen/releases/download/"):
		s.serveJar(w, r, strings.TrimPrefix(path, "leiningen/leiningen/releases/download/"), true)
	case host == "github" && strings.HasPrefix(path, "technomancy/leiningen/releases/download/"):
		s.serveJar(w, r, strings.TrimPrefix(path, "technomancy/leiningen/releases/download/"), false)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) serveJar(w http.ResponseWriter, r *http.Request, path string, codeberg bool) {
	version, name, _ := strings.Cut(path, "/")
	rel, ok := s.releases[version]
	if !ok || name != "leiningen-"+version+"-standalone.jar" || (codeberg && rel.NoCodebergJar) {
		http.NotFound(w, r)
		return
	}
	s.mu.Lock()
	s.jars++
	s.mu.Unlock()
	jar := Jar(version)
	if rel.CorruptJar {
		jar = append([]byte("corrupt "), jar...)
	}
	_, _ = w.Write(jar) //nolint:gosec // a test server writing its own fixture
}
