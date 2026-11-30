package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"time"

	"github.com/cockroachdb/errors"
)

type release struct {
	binary  string
	sha256  map[string]string
	url     func(platform string) string
	version string
}

var goxRelease = release{
	binary: "gox",
	sha256: map[string]string{
		"darwin_amd64": "4e88dd2c97c550019284662f8926d993977ac60eb1857d7488096530ee511ecc",
		"darwin_arm64": "09f899dcb1fba319e94a681d877126f8fb7b62b0671781bbe010cbc0013f38c3",
		"linux_amd64":  "fa20a66e24525c0c6b2a3239d354e6f12f1a73e0c0a0756fc41f915fcb14ee3f",
		"linux_arm64":  "7eea454506cf00859c34ae21833e92e1f1c02ba513cfb51b4ef5bd4adfb7e64f",
	},
	url: func(platform string) string {
		return "https://github.com/doors-dev/gox/releases/download/v0.4.0/gox_" + platform + ".tar.gz"
	},
	version: "v0.4.0",
}

var sqlcRelease = release{
	binary: "sqlc",
	sha256: map[string]string{
		"darwin_amd64": "c5af76772e3785d21663a62697056b383f07629979b1bd25b93872e73dbd519b",
		"darwin_arm64": "21602158c99eb1f2bae197a66abfb1941d1e9e50b23125bb193349c6b1acc71e",
		"linux_amd64":  "497ae4fcdfa64c5b0c311ffe4c2bd991e43991e82e5367792ed78bc2dca27354",
		"linux_arm64":  "b7cae247740d0c51a1e657479e5b2d21e6fef428f596682a01bc55bf4ab8a23d",
	},
	url: func(platform string) string {
		return "https://github.com/sqlc-dev/sqlc/releases/download/v1.31.1/sqlc_1.31.1_" + platform + ".tar.gz"
	},
	version: "v1.31.1",
}

var download = func(url string) ([]byte, error) {
	resp, err := (&http.Client{Timeout: 2 * time.Minute}).Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.Newf("GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

func (r release) path() (string, error) {
	platform := runtime.GOOS + "_" + runtime.GOARCH
	sum, ok := r.sha256[platform]
	if !ok {
		return "", errors.Newf("no %s %s release for %s", r.binary, r.version, platform)
	}
	tool := toolPath(r.binary + "-" + r.version)
	if _, err := os.Stat(tool); err == nil {
		return filepath.Abs(tool)
	}
	url := r.url(platform)
	archive, err := download(url)
	if err != nil {
		return "", errors.Wrapf(err, "download %s", r.binary)
	}
	binary, err := extract(archive, sum, r.binary)
	if err != nil {
		return "", errors.Wrapf(err, "%s %s", r.binary, url)
	}
	if err := os.MkdirAll(filepath.Dir(tool), 0o755); err != nil {
		return "", err
	}
	if err := write(tool, binary, 0o755); err != nil {
		return "", err
	}
	return filepath.Abs(tool)
}

func extract(archive []byte, sum, name string) ([]byte, error) {
	got := sha256.Sum256(archive)
	if hex.EncodeToString(got[:]) != sum {
		return nil, errors.Newf("checksum %x does not match %s", got, sum)
	}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	files := tar.NewReader(gz)
	for {
		header, err := files.Next()
		if err == io.EOF {
			return nil, errors.Newf("archive has no %s binary", name)
		}
		if err != nil {
			return nil, err
		}
		if header.Typeflag == tar.TypeReg && path.Clean(header.Name) == name {
			return io.ReadAll(files)
		}
	}
}

func write(name string, data []byte, mode os.FileMode) error {
	file, err := os.CreateTemp(filepath.Dir(name), "."+filepath.Base(name)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Chmod(mode); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), name)
}
