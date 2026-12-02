package leiningen

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/circleci-functions/toolkit/pathlink"
)

// LinkOptions configures Link.
type LinkOptions struct {
	// BinDir puts lein in exactly this directory, skipping PATH discovery and
	// verification. Tests set it, so they cannot write to the real PATH.
	BinDir string
	// Verify asks the lein PATH resolves to identify itself.
	Verify func(bin string) error
}

// Link makes lein resolvable by name in later steps, in any shell, and returns
// the directory it is in.
func Link(l Layout, opts LinkOptions) (string, error) {
	if runtime.GOOS == "windows" {
		return linkWindows(l, opts)
	}
	res, err := pathlink.Ensure(pathlink.Options{
		Names:     []string{"lein"},
		FromDir:   l.BinDir(),
		Preferred: pathlink.UserBinDirs(),
		Dir:       opts.BinDir,
		Verify:    opts.Verify,
	})
	if err != nil {
		return "", err
	}
	return res.Dir, nil
}

// linkWindows writes the wrappers themselves into the directory pathlink
// would choose. pathlink links an .exe, and Leiningen has none: on Windows it
// is a .bat for cmd and PowerShell, and a shell script for Git Bash. The
// wrappers name the install by absolute path, so a copy works anywhere.
func linkWindows(l Layout, opts LinkOptions) (string, error) {
	plan, err := pathlink.Check(pathlink.Options{
		Names:     []string{"lein"},
		Preferred: pathlink.UserBinDirs(),
		Dir:       opts.BinDir,
	})
	if err != nil {
		return "", err
	}
	if plan.Elevate || plan.AddsToPath {
		return "", fmt.Errorf("no directory on PATH can hold lein without elevation; put %s on PATH", filepath.Join(os.Getenv("USERPROFILE"), "bin"))
	}
	moved, err := moveAside(plan.Dir, Wrappers())
	if err != nil {
		return "", err
	}
	undo := func() error {
		var errs []error
		for _, name := range Wrappers() {
			if err := os.Remove(filepath.Join(plan.Dir, name)); err != nil && !os.IsNotExist(err) {
				errs = append(errs, err)
			}
		}
		for _, name := range moved {
			errs = append(errs, os.Rename(filepath.Join(plan.Dir, name+".pathlink-old"), filepath.Join(plan.Dir, name)))
		}
		return errors.Join(errs...)
	}
	if err := writeWrappers(plan.Dir, l); err != nil {
		return "", errors.Join(err, undo())
	}
	if opts.BinDir != "" {
		return plan.Dir, nil
	}
	if err := verifyOnPath(plan.Dir, opts.Verify); err != nil {
		return "", errors.Join(fmt.Errorf("wrote lein into %s, but %w, so removed it again", plan.Dir, err), undo())
	}
	return plan.Dir, nil
}

// moveAside keeps a lein in dir that setup-java did not write as
// <name>.pathlink-old, as pathlink does, and returns the names it moved.
func moveAside(dir string, names []string) ([]string, error) {
	var moved []string
	for _, name := range names {
		p := filepath.Join(dir, name)
		if _, err := os.Lstat(p); err != nil {
			continue
		}
		if written(p) {
			continue
		}
		if _, err := os.Lstat(p + ".pathlink-old"); err == nil {
			continue
		}
		if err := os.Rename(p, p+".pathlink-old"); err != nil {
			return moved, fmt.Errorf("move %s aside: %w", p, err)
		}
		fmt.Fprintf(os.Stderr, "setup-java: replaced %s, keeping the original as %s\n", p, name+".pathlink-old")
		moved = append(moved, name)
	}
	return moved, nil
}

// written reports whether the file at p is a wrapper setup-java wrote.
func written(p string) bool {
	data, err := os.ReadFile(p) //nolint:gosec // a file on PATH named lein
	if err != nil {
		return false
	}
	return wrapperMarker.Match(data)
}

func verifyOnPath(dir string, verify func(string) error) error {
	dirs := pathlink.SearchDirs("")
	i := pathlink.IndexOf(dirs, "lein")
	if i < 0 {
		return errors.New("PATH holds no lein at all")
	}
	bin := filepath.Join(dir, "lein.bat")
	if !sameFile(dirs[i], dir) {
		return fmt.Errorf("PATH resolves lein to %s instead", dirs[i])
	}
	if verify == nil {
		return nil
	}
	if err := verify(bin); err != nil {
		return fmt.Errorf("PATH resolves lein to %s, which %w", bin, err)
	}
	return nil
}

func sameFile(a, b string) bool {
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(ai, bi)
}
