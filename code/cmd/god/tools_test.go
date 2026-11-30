package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"runtime"
	"strings"
	"testing"
)

func tarball(t *testing.T, name, content string) ([]byte, string) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Mode: 0o755, Name: name, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(sum[:])
}

func TestExtract(t *testing.T) {
	t.Run("archives", func(t *testing.T) {
		tests := []struct {
			badSum  bool
			entry   string
			name    string
			wantErr string
		}{
			{entry: "./gox", name: "release layout"},
			{entry: "gox", name: "bare name"},
			{badSum: true, entry: "./gox", name: "checksum mismatch", wantErr: "does not match"},
			{entry: "./LICENSE", name: "no binary", wantErr: "no gox binary"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				archive, sum := tarball(t, tc.entry, "binary")
				if tc.badSum {
					sum = strings.Repeat("0", len(sum))
				}
				got, err := extract(archive, sum, "gox")
				switch {
				case tc.wantErr != "":
					if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
						t.Fatalf("err = %v; want %q", err, tc.wantErr)
					}
				case err != nil:
					t.Fatal(err)
				case string(got) != "binary":
					t.Fatalf("binary = %q; want %q", got, "binary")
				}
			})
		}
	})
}

func TestRelease(t *testing.T) {
	t.Run("cache", func(t *testing.T) {
		tests := []struct {
			cached        bool
			name          string
			want          string
			wantDownloads int
		}{
			{name: "downloads once", want: "binary", wantDownloads: 1},
			{cached: true, name: "uses the cached binary", want: "cached"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				platform := runtime.GOOS + "_" + runtime.GOARCH
				if _, ok := goxRelease.sha256[platform]; !ok {
					t.Skip("no gox release for " + platform)
				}
				t.Chdir(t.TempDir())
				archive, sum := tarball(t, "./gox", "binary")
				savedSum, savedDownload := goxRelease.sha256[platform], download
				t.Cleanup(func() { goxRelease.sha256[platform], download = savedSum, savedDownload })
				goxRelease.sha256[platform] = sum
				downloads := 0
				download = func(string) ([]byte, error) {
					downloads++
					return archive, nil
				}
				if tc.cached {
					if err := os.MkdirAll("bin", 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(toolPath("gox-"+goxRelease.version), []byte("cached"), 0o755); err != nil {
						t.Fatal(err)
					}
				}
				tool, err := goxRelease.path()
				if err != nil {
					t.Fatal(err)
				}
				info, err := os.Stat(tool)
				if err != nil {
					t.Fatal(err)
				}
				got, err := os.ReadFile(tool)
				switch {
				case err != nil:
					t.Fatal(err)
				case string(got) != tc.want:
					t.Fatalf("binary = %q; want %q", got, tc.want)
				case info.Mode().Perm()&0o100 == 0:
					t.Fatalf("mode = %v; want executable", info.Mode())
				case downloads != tc.wantDownloads:
					t.Fatalf("downloads = %d; want %d", downloads, tc.wantDownloads)
				}
			})
		}
	})
}
