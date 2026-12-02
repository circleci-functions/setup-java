//go:build acceptance

package setupjava_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/skip"

	"github.com/circleci-functions/toolkit/pathlink"
)

// leinVersions are the releases installed for real: the newest, and one from
// before upstream moved to Codeberg.
var leinVersions = []string{"2.13.1", "2.12.0"}

// noBash says why lein can't run here, if so: it is a bash script, and
// Windows runs lein.bat instead.
func noBash() string {
	if runtime.GOOS == "windows" {
		return ""
	}
	if _, err := exec.LookPath("bash"); err != nil {
		return "no bash on PATH for Leiningen's lein script"
	}
	return ""
}

// linkedLein returns a command running lein version through the wrapper in
// binDir, as cmd and PowerShell would on Windows.
func linkedLein(binDir string) *exec.Cmd {
	name := "lein"
	if runtime.GOOS == "windows" {
		name = "lein.bat"
	}
	cmd := pathlink.Command(filepath.Join(binDir, name), "version")
	cmd.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"), "LEIN_JAR=", "JAVA_CMD=", "LEIN_JAVA_CMD=")
	return cmd
}

func TestAcceptance_InstallLein(t *testing.T) {
	reason := noBash()
	skip.If(t, reason != "", reason)
	for _, version := range leinVersions {
		t.Run(version, func(t *testing.T) {
			s, run := sandbox(t)
			args := []string{
				"--distribution", "temurin",
				"--java-version", acceptanceVersion(),
				"--lein-version", version,
				"--install-dir", s.InstallDir,
				"--bin-dir", s.BinDir,
				"--cache-nonce", s.CacheKeyNonce,
			}
			out, err := run(t, nil, args...)
			assert.NilError(t, err, "output: %s", out)
			assert.Assert(t, strings.Contains(out, "Leiningen "+version+" installed at"), "output: %s", out)

			got, err := linkedLein(s.BinDir).CombinedOutput()
			assert.NilError(t, err, "lein version: %s", got)
			assert.Assert(t, strings.Contains(string(got), "Leiningen "+version+" on Java"), "lein version: %s", got)
			_, err = os.Stat(filepath.Join(s.Home, ".lein", "self-installs"))
			assert.Assert(t, os.IsNotExist(err), "lein ran the jar setup-java checked, rather than downloading its own")

			t.Run("RestoresFromTheCache", func(t *testing.T) {
				assert.NilError(t, os.RemoveAll(s.InstallDir))
				out, err := run(t, nil, args...)
				assert.NilError(t, err, "output: %s", out)
				assert.Assert(t, strings.Contains(out, "restored Leiningen "+version+" from cache"), "output: %s", out)
				got, err := linkedLein(s.BinDir).CombinedOutput()
				assert.NilError(t, err, "the restored lein does not run: %s", got)
			})
		})
	}
}
