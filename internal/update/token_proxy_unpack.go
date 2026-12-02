package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Read just the executable from an already verified release archive. Archive
// paths and links are never extracted onto the filesystem.
func unpackTokenProxyBinary(path, platform string) error {
	out, err := os.CreateTemp(filepath.Dir(path), "payload-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	var unpackErr error
	if platform == "windows" {
		unpackErr = tokenProxyZip(path, out)
	} else {
		unpackErr = tokenProxyTar(path, out)
	}
	closeErr := out.Close()
	if err := errors.Join(unpackErr, closeErr); err != nil {
		return err
	}
	// Windows cannot rename over an existing file or an open archive.
	if err := os.Remove(path); err != nil {
		return err
	}
	return os.Rename(out.Name(), path)
}

const maxTokenProxyBinary = 512 << 20

func copyTokenProxyBinary(out io.Writer, in io.Reader) error {
	n, err := io.Copy(out, io.LimitReader(in, maxTokenProxyBinary+1))
	if err != nil {
		return err
	}
	if n == 0 || n > maxTokenProxyBinary {
		return fmt.Errorf("Token Proxy: invalid executable size %d", n)
	}
	return nil
}

func tokenProxyZip(path string, out io.Writer) error {
	z, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer z.Close()
	var exe *zip.File
	for _, f := range z.File {
		if f.Name != "magpie.exe" {
			continue
		}
		if exe != nil || !f.Mode().IsRegular() {
			return errors.New("Token Proxy: release must contain one regular magpie.exe")
		}
		exe = f
	}
	if exe == nil {
		return errors.New("Token Proxy: release has no magpie.exe")
	}
	r, err := exe.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	return copyTokenProxyBinary(out, r)
}

func tokenProxyTar(path string, out io.Writer) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer z.Close()
	tr := tar.NewReader(z)
	found := false
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if h.Name != "token-proxy" {
			continue
		}
		if found || h.Typeflag != tar.TypeReg {
			return errors.New("Token Proxy: release must contain one regular token-proxy")
		}
		found = true
		if err := copyTokenProxyBinary(out, tr); err != nil {
			return err
		}
	}
	if !found {
		return errors.New("Token Proxy: release has no token-proxy")
	}
	// Read to the gzip trailer too: truncation and its checksum must hold.
	_, err = io.Copy(io.Discard, z)
	return err
}
