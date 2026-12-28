package service

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/bauernkonig/open-compare/internal/extract"
	"github.com/bauernkonig/open-compare/internal/model"
	"github.com/bauernkonig/open-compare/internal/render"
)

var ErrStalePreview = errors.New("preview is out of date. Compare the documents again before exporting")

// PreviewSession owns the single active desktop comparison. The lock
// serializes comparison, replacement and export across Wails goroutines.
// Keep the reviewed spans and fingerprints in memory without file copies.
type PreviewSession struct {
	mu       sync.Mutex
	sequence uint64
	current  *preview
}

type preview struct {
	id          string
	redline     *render.Redline
	left, right string
	files       map[string][sha256.Size]byte
}

// CompareForExport binds CLI output to the bytes used for the comparison.
// The caller can finish writing the report before attempting a Word export.
func CompareForExport(left, right, engine string) (*model.ChangeSet, func(string) error, error) {
	p := &preview{left: left, right: right, files: make(map[string][sha256.Size]byte)}
	cs, _, err := compareWith(left, right, engine, p.read)
	if err != nil {
		return nil, nil, err
	}
	if err := render.CheckRedline(cs); err != nil {
		return cs, func(string) error { return err }, nil
	}
	p.redline = render.Plan(cs)
	return cs, p.export, nil
}

func (s *PreviewSession) Compare(left, right, engine string) (Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current = nil
	for _, path := range []string{left, right} {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".docx", ".pdf":
		default:
			return Report{}, fmt.Errorf("unsupported preview input %q. Choose a DOCX or PDF file", path)
		}
	}
	s.sequence++
	p := &preview{id: strconv.FormatUint(s.sequence, 10), files: make(map[string][sha256.Size]byte)}
	cs, _, err := compareWith(left, right, engine, p.read)
	if err != nil {
		return Report{}, err
	}
	rep := ToReport(cs, cs.Engine)
	rep.PreviewID = p.id
	p.redline, rep.Redline = render.Preview(cs)
	if err := render.CheckRedline(cs); err != nil {
		rep.RedlineError = err.Error()
		return rep, nil
	}
	p.left, p.right = left, right
	s.current = p
	return rep, nil
}

// Reading from the same buffer or stream used to calculate the digest
// avoids binding the preview to an earlier or later version of the file.
func (p *preview) read(path string) (*model.Document, error) {
	var sum [sha256.Size]byte
	var doc *model.Document
	var err error
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pdf":
		f, openErr := os.Open(path)
		if openErr != nil {
			return nil, openErr
		}
		defer f.Close()
		h := sha256.New()
		doc, err = extract.ReadPDF(path, io.TeeReader(f, h))
		copy(sum[:], h.Sum(nil))
	case ".docx", ".docm":
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, readErr
		}
		sum = sha256.Sum256(data)
		z, openErr := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if openErr != nil {
			return nil, fmt.Errorf("open %s: %w", path, openErr)
		}
		doc, err = extract.ReadDocx(path, z)
	default:
		return extract.Extract(path)
	}
	if err != nil {
		return nil, err
	}
	if previous, ok := p.files[path]; ok && previous != sum {
		return nil, fmt.Errorf("%s: %w", path, ErrStalePreview)
	}
	p.files[path] = sum
	return doc, nil
}

// A delayed dismissal of an older report must not clear a newer one.
func (s *PreviewSession) Discard(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil && s.current.id == id {
		s.current = nil
	}
}

func (s *PreviewSession) Export(id, outPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.current
	if p == nil || p.id != id {
		return ErrStalePreview
	}
	err := p.export(outPath)
	if errors.Is(err, ErrStalePreview) {
		s.current = nil
	}
	return err
}

func (p *preview) export(outPath string) error {
	left, right := p.left, p.right
	if right != left {
		if err := p.verify(right); err != nil {
			return err
		}
	}
	data, err := os.ReadFile(left)
	if err != nil || sha256.Sum256(data) != p.files[left] {
		return fmt.Errorf("%s: %w", left, ErrStalePreview)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	return p.redline.Write(z, outPath)
}

func (p *preview) verify(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("%s: %w", path, ErrStalePreview)
	}
	defer f.Close()
	h := sha256.New()
	sum := p.files[path]
	if _, err := io.Copy(h, f); err != nil || !bytes.Equal(h.Sum(nil), sum[:]) {
		return fmt.Errorf("%s: %w", path, ErrStalePreview)
	}
	return nil
}
