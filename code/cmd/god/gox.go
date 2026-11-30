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

const goxVersion = "v0.4.0"

var goxSHA256 = map[string]string{
	"darwin_amd64": "4e88dd2c97c550019284662f8926d993977ac60eb1857d7488096530ee511ecc",
	"darwin_arm64": "09f899dcb1fba319e94a681d877126f8fb7b62b0671781bbe010cbc0013f38c3",
	"linux_amd64":  "fa20a66e24525c0c6b2a3239d354e6f12f1a73e0c0a0756fc41f915fcb14ee3f",
	"linux_arm64":  "7eea454506cf00859c34ae21833e92e1f1c02ba513cfb51b4ef5bd4adfb7e64f",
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

func goxTool() (string, error) {
	platform := runtime.GOOS + "_" + runtime.GOARCH
	sum, ok := goxSHA256[platform]
	if !ok {
		return "", errors.Newf("no gox %s release for %s", goxVersion, platform)
	}
	tool := toolPath("gox-" + goxVersion)
	if _, err := os.Stat(tool); err == nil {
		return filepath.Abs(tool)
	}
	url := "https://github.com/doors-dev/gox/releases/download/" + goxVersion + "/gox_" + platform + ".tar.gz"
	archive, err := download(url)
	if err != nil {
		return "", errors.Wrap(err, "download gox")
	}
	binary, err := goxBinary(archive, sum)
	if err != nil {
		return "", errors.Wrapf(err, "gox %s", url)
	}
	if err := os.MkdirAll(filepath.Dir(tool), 0o755); err != nil {
		return "", err
	}
	if err := write(tool, binary, 0o755); err != nil {
		return "", err
	}
	return filepath.Abs(tool)
}

func goxBinary(archive []byte, sum string) ([]byte, error) {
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
			return nil, errors.New("archive has no gox binary")
		}
		if err != nil {
			return nil, err
		}
		if header.Typeflag == tar.TypeReg && path.Clean(header.Name) == "gox" {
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
