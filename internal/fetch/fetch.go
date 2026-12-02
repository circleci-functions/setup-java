// Package fetch downloads release files and checks them against a SHA-256.
package fetch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	hc "github.com/circleci-functions/toolkit/httpcl"
)

// Download writes the file at url to f, starting over on each retry. name
// labels the HTTP client in logs and traces.
func Download(ctx context.Context, name, url string, f *os.File) error {
	client := hc.New(ctx, hc.Config{Name: name, Timeout: 20 * time.Minute})
	err := client.Call(ctx, hc.NewRequest(http.MethodGet, "%s",
		hc.RouteParams(url),
		hc.SuccessDecoder(func(r io.Reader) error {
			if _, err := f.Seek(0, io.SeekStart); err != nil {
				return err
			}
			if err := f.Truncate(0); err != nil {
				return err
			}
			_, err := io.Copy(f, r)
			return err
		}),
		hc.Timeout(15*time.Minute),
	))
	if err != nil {
		return fmt.Errorf("download %s: %w", url, err)
	}
	return nil
}

// Verify checks the contents of f against the SHA-256 want, in hex.
func Verify(f *os.File, want string) error {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	got, err := Sum(f)
	if err != nil {
		return err
	}
	if got != strings.ToLower(want) {
		return fmt.Errorf("checksum mismatch: got sha256 %s, want %s", got, want)
	}
	return nil
}

// Sum returns the SHA-256 of what r reads, in hex.
func Sum(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
