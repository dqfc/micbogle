package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// unpackDriver extracts VB-Audio's untouched package into dir and returns the
// path of the setup program for this kind of PC.
func unpackDriver(pack []byte, dir string, arm64 bool) (setup string, err error) {
	r, err := zip.NewReader(bytes.NewReader(pack), int64(len(pack)))
	if err != nil {
		return "", err
	}
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := filepath.FromSlash(strings.ReplaceAll(f.Name, `\`, "/"))
		if !filepath.IsLocal(name) {
			return "", errors.New("bad path in driver package: " + f.Name)
		}
		path := filepath.Join(dir, name)
		if err := unpackFile(f, path); err != nil {
			return "", err
		}
		if isSetup(filepath.Base(name), arm64) {
			setup = path
		}
	}
	if setup == "" {
		return "", errors.New("no setup program for this PC in the driver package")
	}
	return setup, nil
}

func isSetup(name string, arm64 bool) bool {
	name = strings.ToLower(name)
	arch := "x64"
	if arm64 {
		arch = "arm64"
	}
	return strings.Contains(name, "setup") && strings.HasSuffix(name, arch+".exe")
}

func unpackFile(f *zip.File, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
