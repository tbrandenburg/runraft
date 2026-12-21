package session

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

const (
	irohVersion = "0.2.12"
	irohBase    = "https://github.com/rustonbsd/iroh-ssh/releases/download"
	irohMaxSize = 32 * 1024 * 1024
)

type irohBuild struct{ asset, digest string }

var irohAssets = map[[2]string]irohBuild{
	{"Linux", "x86_64"}:  {"iroh-ssh.linux", "6e39a6b22f14d683598600350ca642d3b67fd0b0a2f2a7b29928ad6cdf032826"},
	{"Linux", "aarch64"}: {"iroh-ssh.linux-aarch64", "4eb2855c0e4cdb07662f9a215dc623b8fc0b7837f6014b16ae6d2445187ae4e6"},
	{"Darwin", "arm64"}:  {"iroh-ssh.macos", "064094cd96d51d1dfedecec37d01138dc521c69739ddc19b66367a7e318bca4a"},
}

// IrohAsset returns the pinned asset name and SHA-256 for a uname-style
// system/machine pair (e.g. Linux, x86_64).
func IrohAsset(system, machine string) (string, string, error) {
	build, ok := irohAssets[[2]string{system, machine}]
	if !ok {
		return "", "", errors.New("No pinned Iroh binary for " + system + "/" + machine +
			". Supported controllers: Linux x86_64/aarch64 and Apple Silicon macOS.")
	}
	return build.asset, build.digest, nil
}

// HostAsset returns the pinned asset for the running platform.
func HostAsset() (string, string, error) {
	system := map[string]string{"linux": "Linux", "darwin": "Darwin"}[runtime.GOOS]
	machine := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	if system == "Darwin" && machine == "aarch64" {
		machine = "arm64"
	}
	return IrohAsset(system, machine)
}

type httpError struct{ code int }

func (e *httpError) Error() string { return fmt.Sprintf("HTTP Error %d", e.code) }

func transient(err error) bool {
	var he *httpError
	if errors.As(err, &he) {
		switch he.code {
		case 408, 429, 500, 502, 503, 504:
			return true
		}
		return false
	}
	var ue *url.Error
	return errors.As(err, &ue)
}

func (c *Client) asset() (string, string, error) {
	if c.Asset != nil {
		return c.Asset()
	}
	return HostAsset()
}

func (c *Client) downloadIroh(destination string) error {
	asset, digest, err := c.asset()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
		return err
	}
	temporary := destination + ".download"
	defer os.Remove(temporary)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.IrohBase+"/"+irohVersion+"/"+asset, nil)
	if err != nil {
		return err
	}
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   30 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second}}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &httpError{resp.StatusCode}
	}
	target, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	sum := sha256.New()
	total, err := io.Copy(io.MultiWriter(target, sum), io.LimitReader(resp.Body, irohMaxSize+1))
	if closeErr := target.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if total > irohMaxSize {
		return errors.New("Iroh download exceeds expected size limit.")
	}
	if hex.EncodeToString(sum.Sum(nil)) != digest {
		return errors.New("Iroh release checksum mismatch; refusing to execute.")
	}
	if err := os.Chmod(temporary, 0o700); err != nil {
		return err
	}
	if err := os.Rename(temporary, destination); err != nil {
		return err
	}
	c.println("Verified Iroh " + irohVersion + " (" + asset + ")")
	return nil
}

// InstallIroh downloads and verifies the pinned binary. Only transient
// network failures are retried, never integrity errors.
func (c *Client) InstallIroh(destination string) error {
	for attempt := 0; ; attempt++ {
		err := c.downloadIroh(destination)
		if err == nil || !transient(err) || attempt == 2 {
			return err
		}
		fmt.Fprintln(c.Err, "Iroh download failed; retrying:", err)
		c.Sleep(time.Duration(1<<attempt) * time.Second)
	}
}
