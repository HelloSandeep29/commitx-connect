package connect

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// MaxArchive is the largest packed project CommitX takes (the API limit is about 1.9 MB).
const MaxArchive = 1900000

var skipDirs = map[string]bool{".git": true, "node_modules": true, "dist": true, "build": true, ".svelte-kit": true, ".next": true,
	".wrangler": true, ".turbo": true, ".cache": true, "vendor": true, "coverage": true, "__pycache__": true, ".venv": true}

func skipFile(name string) bool {
	return name == ".DS_Store" || name == ".env" || strings.HasPrefix(name, ".env.") || strings.HasSuffix(name, ".pem") || strings.HasSuffix(name, ".key")
}

// Pack makes a tar.gz of the project folder: plain files only, no dependencies, build output, .git or secret files.
func Pack(dir string) ([]byte, int, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	files := 0
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || skipFile(d.Name()) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		mode := int64(0o644)
		if info.Mode()&0o111 != 0 {
			mode = 0o755
		}
		if err := tw.WriteHeader(&tar.Header{Name: filepath.ToSlash(rel), Typeflag: tar.TypeReg, Mode: mode, Size: info.Size()}); err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(tw, f)
		files++
		return err
	})
	if err != nil {
		return nil, 0, err
	}
	if err := tw.Close(); err != nil {
		return nil, 0, err
	}
	if err := zw.Close(); err != nil {
		return nil, 0, err
	}
	if files == 0 {
		return nil, 0, errors.New("the folder has no files to send")
	}
	if buf.Len() > MaxArchive {
		return nil, 0, fmt.Errorf("the project packs to %d KB; the limit is %d KB. Leave out large files (images, videos, data)", buf.Len()/1024, MaxArchive/1024)
	}
	return buf.Bytes(), files, nil
}

// Unpack writes a tar.gz into dir. Entries that would land outside dir, and anything that is not a plain file or folder, are refused.
func Unpack(raw []byte, dir string) (int, error) {
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return 0, err
	}
	tr := tar.NewReader(zr)
	n := 0
	for {
		hd, err := tr.Next()
		if err == io.EOF {
			return n, nil
		}
		if err != nil {
			return n, err
		}
		name := path.Clean(hd.Name)
		if name == "." {
			continue
		}
		if path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
			return n, fmt.Errorf("unsafe path %q in the download", hd.Name)
		}
		dest := filepath.Join(dir, filepath.FromSlash(name))
		switch hd.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(dest, 0o755)
		case tar.TypeReg:
			if err = os.MkdirAll(filepath.Dir(dest), 0o755); err == nil {
				err = writeFrom(dest, tr, os.FileMode(hd.Mode&0o755|0o600))
			}
			n++
		default:
			return n, fmt.Errorf("unexpected entry %q in the download", hd.Name)
		}
		if err != nil {
			return n, err
		}
	}
}

func writeFrom(dest string, r io.Reader, mode os.FileMode) error {
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
