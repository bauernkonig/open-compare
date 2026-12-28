package render

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// Check file identity, including hard links and paths through symlinked
// directories. Replacing a symlink itself would also be surprising.
func checkOutput(path string, inputs ...string) error {
	dest, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !dest.Mode().IsRegular() {
		return fmt.Errorf("redline output %q must be a regular file, not a directory, link or device", path)
	}
	for _, input := range inputs {
		src, err := os.Stat(input)
		if err != nil {
			return err
		}
		if os.SameFile(src, dest) {
			return fmt.Errorf("redline output %q would overwrite an input document; choose a different file", path)
		}
	}
	return nil
}

// Publish only a complete archive. Keep the temporary file private and on
// the destination filesystem so the final rename can replace an old result.
func createZip(outPath string, sources []*zip.File, docXML []byte, inputs ...string) error {
	if err := checkOutput(outPath, inputs...); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(outPath), ".opencompare-*.tmp")
	if err != nil {
		return fmt.Errorf("create redline for %s: %w", outPath, err)
	}
	defer os.Remove(f.Name())

	err = writeZip(f, sources, docXML)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("write redline %s: %w", outPath, err)
	}
	if err := checkOutput(outPath, inputs...); err != nil {
		return err
	}
	return os.Rename(f.Name(), outPath)
}

func writeZip(wr io.Writer, sources []*zip.File, docXML []byte) error {
	out := zip.NewWriter(wr)
	for _, f := range sources {
		if err := copyZipEntry(out, f); err != nil {
			return err
		}
	}

	hdr := &zip.FileHeader{
		Name:   "word/document.xml",
		Method: zip.Deflate,
	}
	hdr.Modified = time.Now()
	w, err := out.CreateHeader(hdr)
	if err != nil {
		return err
	}
	if _, err := w.Write(docXML); err != nil {
		return err
	}
	return out.Close()
}

func copyZipEntry(out *zip.Writer, src *zip.File) error {
	hdr := &zip.FileHeader{
		Name:   src.Name,
		Method: src.Method,
	}
	// Writer streams entries with a data descriptor. Some office readers
	// cannot locate the end of an uncompressed entry with that layout.
	if hdr.Method == zip.Store && !src.FileInfo().IsDir() {
		hdr.Method = zip.Deflate
	}
	hdr.Modified = src.Modified
	w, err := out.CreateHeader(hdr)
	if err != nil {
		return err
	}
	r, err := src.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	_, err = io.Copy(w, r)
	return err
}
