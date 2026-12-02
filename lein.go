package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/circleci-functions/toolkit/pathlink"
	"github.com/circleci-functions/toolkit/sdk"

	"github.com/circleci-functions/setup-java/javadist"
	"github.com/circleci-functions/setup-java/leiningen"
)

// checkLein rejects a --lein-version setup-java cannot honour, before any
// download.
func (c *installCmd) checkLein() error {
	if c.LeinVersion == "" {
		return nil
	}
	if err := leiningen.CheckVersion(c.LeinVersion); err != nil {
		return err
	}
	if !c.MakeDefaultJdk {
		return errors.New("--lein-version needs --make-default-jdk: lein runs the java on PATH, so setup-java has to put one there")
	}
	// Windows runs lein.bat. Everywhere else lein is a bash script.
	if runtime.GOOS != "windows" {
		if _, err := exec.LookPath("bash"); err != nil {
			return errors.New("--lein-version needs bash, which Leiningen's lein script runs in, and PATH has none; install bash first (on Alpine, apk add bash)")
		}
	}
	return nil
}

// installLein installs --lein-version, if set, restoring it from the job
// cache or downloading it unless an earlier run already did. It returns nil
// when there is nothing to install.
func (c *installCmd) installLein(ctx context.Context, client *sdk.Client, installDir string) (*leiningen.Layout, error) {
	if c.LeinVersion == "" {
		return nil, nil
	}
	l := &leiningen.Layout{Root: filepath.Join(installDir, "lein-"+c.LeinVersion), Version: c.LeinVersion}
	label := leinLabel(*l)
	key := c.leinCacheKey(l.Root)
	switch {
	case l.Installed():
	case c.restoreLein(ctx, client, key, label, *l):
		fmt.Fprintf(os.Stderr, "setup-java: restored %s from cache\n", label)
	default:
		if err := leiningen.Install(ctx, c.leinSources(), *l); err != nil {
			return nil, fmt.Errorf("install %s: %w", label, err)
		}
		if c.Cache {
			sdk.LogCacheErr("save", client.SaveCache(ctx, key, []string{l.Root}, sdk.WithStepName("Saving "+label)))
		}
	}
	return l, nil
}

// linkLein puts the lein installed at l, if any, on PATH, and checks it runs
// on def.
func (c *installCmd) linkLein(lp *leiningen.Layout, def jdk) error {
	if lp == nil {
		return nil
	}
	l := *lp
	check := leinRuns(l.Version, def)
	dir, err := leiningen.Link(l, leiningen.LinkOptions{BinDir: c.BinDir, Verify: check})
	if err != nil {
		return fmt.Errorf("put lein on PATH: %w", err)
	}
	// With --bin-dir, Link checks nothing, so run lein here.
	if c.BinDir != "" {
		if err := check(filepath.Join(l.BinDir(), leiningen.Wrappers()[0])); err != nil {
			return err
		}
	}
	fmt.Fprintf(os.Stderr, "setup-java: %s installed at %s, with lein in %s\n", leinLabel(l), l.Root, dir)
	return nil
}

func leinLabel(l leiningen.Layout) string { return "Leiningen " + l.Version }

func (c *installCmd) restoreLein(ctx context.Context, client *sdk.Client, key, label string, l leiningen.Layout) bool {
	if !c.Cache {
		return false
	}
	_, err := client.RestoreCache(ctx, []string{key}, sdk.WithStepName("Restoring "+label))
	sdk.LogCacheErr("restore", err)
	if err == nil && l.Installed() {
		return true
	}
	_ = os.RemoveAll(l.Root)
	return false
}

// leinCacheKey is cacheKey's counterpart for Leiningen. The install holds
// the scripts Windows needs only there, so the key carries the OS.
func (c *installCmd) leinCacheKey(root string) string {
	sum := sha256.Sum256([]byte(root))
	key := fmt.Sprintf("setup-java-lein-v1-%s-%s-%x", c.LeinVersion, runtime.GOOS, sum[:4])
	if c.CacheNonce != "" {
		key += "-" + c.CacheNonce
	}
	return key
}

func (c *installCmd) leinSources() leiningen.Sources {
	s := leiningen.DefaultSources()
	if c.LeinURL != "" {
		s.Codeberg = c.LeinURL
	}
	if c.LeinMirrorURL != "" {
		s.GitHub = c.LeinMirrorURL
	}
	return s
}

// leinRuns returns a check that the lein at bin runs Leiningen version on
// def. The JDK goes first on PATH for it: this process's PATH is not the one
// later steps get, and may still resolve another java.
func leinRuns(version string, def jdk) func(bin string) error {
	return func(bin string) error {
		cmd := pathlink.Command(bin, "version")
		cmd.Env = append(os.Environ(),
			"JAVA_HOME="+def.home,
			"PATH="+filepath.Join(def.home, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"),
			"LEIN_JAVA_CMD=",
			"JAVA_CMD="+javadist.Java(def.home),
		)
		out, err := cmd.CombinedOutput()
		text := strings.TrimSpace(string(out))
		if err != nil {
			return fmt.Errorf("lein version failed: %w: %s", err, text)
		}
		if !strings.Contains(text, "Leiningen "+version+" ") {
			return fmt.Errorf("lein version reports %q, not Leiningen %s", text, version)
		}
		return nil
	}
}
