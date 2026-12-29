package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const latestRelease = "https://github.com/eycjur/skm/releases/latest/download"

func selfUpdate() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	if err := upgrade(latestRelease, exe); err != nil {
		return err
	}
	fmt.Println("Installed latest skm at", exe)
	return nil
}

func download(url string) (io.ReadCloser, error) {
	client := http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return resp.Body, nil
}

func upgrade(base, exe string) error {
	name := "skm-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
	manifest, err := download(base + "/checksums.txt")
	if err != nil {
		return err
	}
	defer manifest.Close()
	checksums, err := io.ReadAll(io.LimitReader(manifest, 64<<10))
	if err != nil {
		return err
	}
	var expected string
	for _, line := range strings.Split(string(checksums), "\n") {
		if fields := strings.Fields(line); len(fields) == 2 && fields[1] == name {
			expected = fields[0]
			break
		}
	}
	if expected == "" {
		return fmt.Errorf("missing checksum for %s", name)
	}
	body, err := download(base + "/" + name)
	if err != nil {
		return err
	}
	defer body.Close()
	archive, err := os.CreateTemp("", "skm-*.tar.gz")
	if err != nil {
		return err
	}
	defer os.Remove(archive.Name())
	defer archive.Close()
	hash := sha256.New()
	if _, err = io.Copy(io.MultiWriter(archive, hash), body); err != nil {
		return err
	}
	if fmt.Sprintf("%x", hash.Sum(nil)) != expected {
		return fmt.Errorf("checksum mismatch for %s", name)
	}
	if _, err = archive.Seek(0, io.SeekStart); err != nil {
		return err
	}
	gz, err := gzip.NewReader(archive)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return fmt.Errorf("missing skm in %s", name)
		}
		if err != nil {
			return err
		}
		if h.Name != "skm" || h.Typeflag != tar.TypeReg || h.Size == 0 {
			continue
		}
		// Stage beside the running executable so rename is atomic.
		next, err := os.CreateTemp(filepath.Dir(exe), ".skm-upgrade-*")
		if err != nil {
			return err
		}
		defer os.Remove(next.Name())
		_, err = io.Copy(next, tr)
		if err == nil {
			err = next.Chmod(0755)
		}
		closeErr := next.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		return os.Rename(next.Name(), exe)
	}
}
