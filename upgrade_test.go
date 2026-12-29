package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestUpgrade(t *testing.T) {
	for _, tc := range []struct {
		name, entry    string
		valid, success bool
	}{
		{"valid", "skm", true, true},
		{"checksum mismatch", "skm", false, false},
		{"missing executable", "../skm", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			exe := filepath.Join(dir, "skm")
			put(t, exe, "old")
			var archive bytes.Buffer
			gz := gzip.NewWriter(&archive)
			tw := tar.NewWriter(gz)
			must(t, tw.WriteHeader(&tar.Header{Name: tc.entry, Size: 3, Mode: 0755}))
			_, err := tw.Write([]byte("new"))
			must(t, err)
			must(t, tw.Close())
			must(t, gz.Close())
			hash := sha256.Sum256(archive.Bytes())
			if !tc.valid {
				hash[0] ^= 1
			}
			name := "skm-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/checksums.txt":
					fmt.Fprintf(w, "%x  %s\n", hash, name)
				case "/" + name:
					w.Write(archive.Bytes())
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			if err := upgrade(server.URL, exe); (err == nil) != tc.success {
				t.Fatalf("unexpected result: %v", err)
			}
			b, err := os.ReadFile(exe)
			must(t, err)
			if tc.success {
				st, err := os.Stat(exe)
				must(t, err)
				if string(b) != "new" || st.Mode().Perm() != 0755 {
					t.Fatal("invalid replacement")
				}
			} else if string(b) != "old" {
				t.Fatal("changed original on failure")
			}
			files, err := os.ReadDir(dir)
			must(t, err)
			if len(files) != 1 {
				t.Fatal(files)
			}
		})
	}
}
