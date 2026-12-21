package release

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const assetName = "runraft_linux_amd64"

func execBuild(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// buildAssets builds the linux/amd64 binary and its sha256sum-format checksum
// file into dir, returning both paths.
func (r *Release) buildAssets(dir string) ([]string, error) {
	build := r.Build
	if build == nil {
		build = r.Run
	}
	bin := filepath.Join(dir, assetName)
	if _, err := build("env", "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0",
		"go", "build", "-trimpath", "-o", bin, "."); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(bin)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	line := hex.EncodeToString(sum[:]) + "  " + assetName + "\n"
	sumPath := bin + ".sha256"
	if err := os.WriteFile(sumPath, []byte(line), 0o644); err != nil {
		return nil, err
	}
	return []string{bin, sumPath}, nil
}
