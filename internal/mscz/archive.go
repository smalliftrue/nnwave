package mscz

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Extract unpacks an .mscz (zip) into destDir and returns the path to the main .mscx.
func Extract(msczPath, destDir string) (mscxPath string, err error) {
	r, err := zip.OpenReader(msczPath)
	if err != nil {
		return "", fmt.Errorf("open mscz: %w", err)
	}
	defer r.Close()

	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}

	var found string
	for _, f := range r.File {
		target := filepath.Join(destDir, f.Name)
		if !strings.HasPrefix(filepath.Clean(target), filepath.Clean(destDir)+string(os.PathSeparator)) &&
			filepath.Clean(target) != filepath.Clean(destDir) {
			return "", fmt.Errorf("illegal path in zip: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return "", err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", err
		}
		if err := copyZipFile(f, target); err != nil {
			return "", err
		}
		base := filepath.Base(f.Name)
		if strings.EqualFold(filepath.Ext(base), ".mscx") && !strings.Contains(f.Name, "Excerpts/") {
			found = target
		}
	}
	if found == "" {
		return "", fmt.Errorf("no root .mscx found in %s", msczPath)
	}
	return found, nil
}

func copyZipFile(f *zip.File, target string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode())
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, rc)
	return err
}

// Pack zips the contents of srcDir into msczPath (files stored with paths relative to srcDir).
func Pack(srcDir, msczPath string) error {
	out, err := os.Create(msczPath)
	if err != nil {
		return err
	}
	defer out.Close()
	w := zip.NewWriter(out)
	defer w.Close()

	err = filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if info.IsDir() {
			_, err := w.Create(rel + "/")
			return err
		}
		fw, err := w.Create(rel)
		if err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(fw, in)
		in.Close()
		return copyErr
	})
	return err
}

// WorkDir returns a collision-safe extract folder next to the input file:
// [original_name]_timestamp
func WorkDir(msczPath string) string {
	base := strings.TrimSuffix(filepath.Base(msczPath), filepath.Ext(msczPath))
	stamp := time.Now().Format("20060102_150405.000")
	stamp = strings.ReplaceAll(stamp, ".", "")
	return filepath.Join(filepath.Dir(msczPath), fmt.Sprintf("%s_%s", base, stamp))
}

// WithExtract extracts to a timestamp folder, runs fn, then deletes the folder.
func WithExtract(msczPath string, fn func(workDir, mscxPath string) error) error {
	dir := WorkDir(msczPath)
	mscx, err := Extract(msczPath, dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	defer os.RemoveAll(dir)
	return fn(dir, mscx)
}

// ModifyExtract extracts, lets fn edit the .mscx path in place, packs to outPath, deletes work dir.
func ModifyExtract(inPath, outPath string, fn func(workDir, mscxPath string) error) error {
	dir := WorkDir(inPath)
	mscx, err := Extract(inPath, dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	defer os.RemoveAll(dir)
	if err := fn(dir, mscx); err != nil {
		return err
	}
	return Pack(dir, outPath)
}
