//go:build acceptance

package setupjava_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/skip"

	"github.com/circleci-functions/toolkit/sdk"
	"github.com/circleci-functions/toolkit/sdk/sdktest"
	"github.com/circleci-functions/toolkit/testing/runner"
)

// TestAcceptance_InstallsOntoTheRealPath is the one test that lets setup-java
// choose where java is linked, rather than telling it with --bin-dir. That
// choice depends on the executor, and a sandboxed suite never reaches it.
//
// It changes the machine it runs on, up to taking over a JDK already there,
// so it runs only where that is disposable: a CircleCI job, or a container
// the caller vouches for with $SETUP_JAVA_DISPOSABLE (see `task smoke-local`).
func TestAcceptance_InstallsOntoTheRealPath(t *testing.T) {
	if os.Getenv("SETUP_JAVA_DISPOSABLE") == "" {
		sdktest.SkipUnlessInJob(t)
	}

	s := sdktest.NewSandbox(t, sdktest.WithLiveCache())
	bashEnv := filepath.Join(t.TempDir(), "bash_env")
	installWith := func(t *testing.T, distribution, version string, extra ...string) (string, error) {
		t.Helper()
		r := runner.New(t, binaryPath,
			runner.WithUnsafeOSEnvVars(),
			runner.WithUnsafeAdditionalEnvVars(map[string]string{"BASH_ENV": bashEnv}),
		)
		_, err := r.Run(append([]string{
			"--distribution", distribution,
			"--java-version", version,
			"--install-dir", s.InstallDir,
			"--cache-nonce", s.CacheKeyNonce,
		}, extra...)...)
		return r.StdoutString() + r.StderrString(), err
	}
	install := func(t *testing.T, distribution, version string) string {
		t.Helper()
		out, err := installWith(t, distribution, version)
		assert.NilError(t, err, "got: %s", out)
		return out
	}
	run := func(t *testing.T) string {
		t.Helper()
		return install(t, "temurin", acceptanceVersion())
	}

	out := run(t)
	t.Logf("setup-java: %s", out)
	assert.Assert(t, !strings.Contains(out, "from cache"),
		"a per-run nonce must miss the cache, so this install downloads for real; got: %s", out)

	version := reported(t, out, `Java (\S+) is the default`)
	short, _, _ := strings.Cut(version, "+")
	linked := find(out, `linked into (.+)$`)
	shadowed := find(out, `the JDK in (.+) comes first on PATH`)
	if linked != "" {
		t.Logf("setup-java installed Java %s and linked it into %s", version, linked)
		removeLinks(t, linked)
	} else {
		assert.Assert(t, runtime.GOOS == "windows" && shadowed != "", "setup-java neither linked java nor reported why: %s", out)
		t.Logf("setup-java installed Java %s and put it first on PATH in bash, ahead of the JDK in %s", version, shadowed)
	}

	laterStep := func(t *testing.T, name string, args ...string) (string, error) {
		t.Helper()
		if linked != "" {
			return sdktest.LaterStep(t, name, args...)
		}
		return sdktest.LaterStep(t, "sh", append([]string{"-c", `. "$1" && shift && exec "$@"`, "sh", bashEnv, name}, args...)...)
	}

	t.Run("ResolvesByNameInALaterStep", func(t *testing.T) {
		got, err := laterStep(t, "java", "-version")
		assert.NilError(t, err, "a later step could not resolve java: %s", got)
		assert.Assert(t, strings.Contains(got, `"`+short+`"`), "a later step runs another java: %s", got)
		got, err = laterStep(t, "javac", "-version")
		assert.NilError(t, err, "a later step could not resolve javac: %s", got)
		assert.Assert(t, strings.Contains(got, "javac "+short), "a later step runs another javac: %s", got)
	})

	if runtime.GOOS == "windows" {
		t.Run("ResolvesInPowerShellToo", func(t *testing.T) {
			skip.If(t, linked == "", "PowerShell does not read $BASH_ENV, so it keeps the JDK in %s", shadowed)
			got, err := sdktest.LaterStep(t, "powershell.exe", "-Command", `java -version 2>&1 | ForEach-Object { "$_" }; exit $LASTEXITCODE`)
			assert.NilError(t, err, "PowerShell could not resolve java: %s", got)
			assert.Assert(t, strings.Contains(got, `"`+short+`"`), "PowerShell resolved a different java: %s", got)
		})
	}

	t.Run("JavaHomeReachesALaterShellStep", func(t *testing.T) {
		got, err := sdktest.LaterStep(t, "sh", "-c", `. "$1" && "$JAVA_HOME/bin/java" -version`, "sh", bashEnv)
		assert.NilError(t, err, "JAVA_HOME does not lead to a JDK that runs: %s", got)
		assert.Assert(t, strings.Contains(got, `"`+short+`"`), "JAVA_HOME points at another JDK: %s", got)
	})

	t.Run("LeavesOtherJDKsAlone", func(t *testing.T) {
		if linked != "" {
			_, err := os.Stat(filepath.Join(filepath.Dir(linked), "release"))
			assert.Assert(t, os.IsNotExist(err), "linked into the bin directory of another JDK: %s", linked)
			return
		}
		got, err := sdktest.LaterStep(t, filepath.Join(shadowed, "java"), "-version")
		assert.NilError(t, err, "the JDK in %s no longer runs: %s", shadowed, got)
		assert.Assert(t, !strings.Contains(got, `"`+short+`"`), "the java in %s now runs the JDK setup-java installed: %s", shadowed, got)
	})

	t.Run("RestoresFromTheCacheOnAFreshExecutor", func(t *testing.T) {
		skip.If(t, !sdk.InCircleCIJob(), "the cache round trip needs a CircleCI job's cache")
		assert.NilError(t, os.RemoveAll(s.InstallDir))
		out := run(t)
		assert.Assert(t, strings.Contains(out, "restored Java "+version+" from cache"),
			"expected the install saved above to be restored; got: %s", out)
		got, err := laterStep(t, "java", "-version")
		assert.NilError(t, err, got)
		assert.Assert(t, strings.Contains(got, `"`+short+`"`), got)
	})

	t.Run("OtherDistributions", func(t *testing.T) {
		for _, distribution := range []string{"zulu", "corretto", "microsoft", "oracle-openjdk", "graalvm"} {
			t.Run(distribution, func(t *testing.T) {
				reason := noBuild(t, distribution)
				skip.If(t, reason != "", reason)
				out := install(t, distribution, otherVersion(t, distribution))
				home := reported(t, out, `installed at (.+)$`)
				got, err := laterStep(t, "java", "-XshowSettings:properties", "-version")
				assert.NilError(t, err, "a later step could not run java: %s", got)
				ran := find(got, `java\.home = (.+)$`)
				assert.Assert(t, samePath(ran, home), "a later step runs the JDK at %s, not the %s one at %s", ran, distribution, home)
			})
		}
	})

	t.Run("Leiningen", func(t *testing.T) {
		const leinVersion = "2.13.1"
		out, err := installWith(t, "temurin", acceptanceVersion(), "--lein-version", leinVersion)
		if reason := noBash(); reason != "" {
			assert.Assert(t, err != nil && strings.Contains(out, "--lein-version needs bash"),
				"without bash, setup-java should refuse --lein-version up front; got: %s", out)
			return
		}
		assert.NilError(t, err, "got: %s", out)
		dir := reported(t, out, `with lein in (.+)$`)
		t.Logf("setup-java put lein in %s", dir)
		t.Cleanup(func() {
			for _, name := range []string{"lein", "lein.bat"} {
				_ = os.Remove(filepath.Join(dir, name))
			}
		})

		want := "Leiningen " + leinVersion + " on Java"
		shells := map[string][]string{"bash": {"bash", "-c", "lein version"}}
		if runtime.GOOS == "windows" {
			shells["PowerShell"] = []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `lein version 2>&1 | ForEach-Object { "$_" }; exit $LASTEXITCODE`}
			shells["cmd"] = []string{"cmd.exe", "/c", "lein", "version"}
		}
		for name, command := range shells {
			t.Run(name, func(t *testing.T) {
				if bin, err := exec.LookPath(command[0]); err == nil {
					t.Logf("%s is %s", command[0], bin)
				}
				got, err := laterStepWithin(t, 3*time.Minute, command[0], command[1:]...)
				assert.NilError(t, err, "%s could not run lein: %s", name, got)
				assert.Assert(t, strings.Contains(got, want), "%s ran another lein: %s", name, got)
			})
		}
	})

	t.Run("NotIntoADirectoryOwnedByAnotherTool", func(t *testing.T) {
		for _, part := range strings.Split(filepath.ToSlash(linked), "/") {
			assert.Assert(t, part != "shims",
				"a version manager rewrites its shims directory, taking the link with it: %s", linked)
		}
	})
}

// laterStepWithin is sdktest.LaterStep with a deadline, so a command that
// hangs fails its own subtest, with what it printed, rather than the job.
func laterStepWithin(t *testing.T, d time.Duration, name string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), d)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // the test names the command
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GOROOT=") {
			env = append(env, kv)
		}
	}
	cmd.Env = env
	cmd.WaitDelay = 10 * time.Second
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		err = fmt.Errorf("still running after %s: %w", d, ctx.Err())
	}
	return string(out), err
}

func samePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	resolve := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	return strings.EqualFold(resolve(a), resolve(b))
}

// removeLinks takes the JDK tools back off PATH at the end of the test.
func removeLinks(t *testing.T, dir string) {
	t.Helper()
	t.Cleanup(func() {
		for _, name := range []string{"java", "javac", "jar", "jshell", "keytool", "javadoc", "jlink"} {
			for _, ext := range []string{"", ".exe", ".bat"} {
				_ = os.Remove(filepath.Join(dir, name+ext))
			}
		}
	})
}

// reported returns the first submatch of pattern in setup-java's output.
func reported(t *testing.T, out, pattern string) string {
	t.Helper()
	if got := find(out, pattern); got != "" {
		return got
	}
	t.Fatalf("setup-java did not report %q:\n%s", pattern, out)
	return ""
}

// find returns the first submatch of pattern in out, or "".
func find(out, pattern string) string {
	re := regexp.MustCompile(pattern)
	for line := range strings.SplitSeq(out, "\n") {
		if m := re.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			return m[1]
		}
	}
	return ""
}
