package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExitCodes(t *testing.T) {
	left := filepath.Join("..", "..", "testdata", "original.docx")
	right := filepath.Join("..", "..", "testdata", "modified.docx")
	if _, err := os.Stat(left); os.IsNotExist(err) {
		t.Skip("run go run ./cmd/genfixtures first")
	}
	dir := t.TempDir()
	for _, tc := range []struct {
		name string
		args []string
		code int
	}{
		{"equivalent", []string{left, left}, 0},
		{"different", []string{left, right}, 1},
		{"quiet", []string{"--quiet", left, right}, 1},
		{"usage", []string{left}, 2},
		{"bad engine", []string{"--engine=nope", left, right}, 2},
		{"bad format", []string{"--format=xml", "--quiet", left, right}, 2},
		{"bad flag", []string{"--bad-flag"}, 2},
		{"missing input", []string{left, filepath.Join(dir, "missing.docx")}, 3},
		{"failed output", []string{"--out", dir, left, right}, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if got := run(tc.args, &stdout, &stderr); got != tc.code {
				t.Fatalf("exit %d, want %d: %s", got, tc.code, stderr.String())
			}
			if (tc.code >= 2) != (stderr.Len() > 0) {
				t.Fatalf("unexpected stderr: %s", stderr.String())
			}
			if tc.name == "quiet" && stdout.Len() != 0 {
				t.Errorf("unexpected stdout: %s", stdout.String())
			}
		})
	}
}

func TestReportOutput(t *testing.T) {
	left := filepath.Join("..", "..", "testdata", "original.docx")
	right := filepath.Join("..", "..", "testdata", "modified.docx")
	if _, err := os.Stat(left); os.IsNotExist(err) {
		t.Skip("run go run ./cmd/genfixtures first")
	}
	for _, format := range []string{"json", "html", "text"} {
		t.Run(format, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			output := filepath.Join(t.TempDir(), "redline.docx")
			args := []string{"--format", format, "--out", output, left, right}
			if code := run(args, &stdout, &stderr); code != 1 || stderr.Len() != 0 {
				t.Fatalf("exit %d, stderr %s", code, stderr.String())
			}
			if format == "json" && !json.Valid(stdout.Bytes()) {
				t.Fatalf("invalid JSON: %s", stdout.String())
			}
			if format == "html" && !strings.HasSuffix(strings.TrimSpace(stdout.String()), "</html>") {
				t.Fatal("unexpected output after HTML")
			}
			stdout.Reset()
			if code := run(append([]string{"--quiet"}, args...), &stdout, &stderr); code != 1 || stdout.Len() > 0 {
				t.Fatal("quiet mode", code, stdout.String())
			}
			if _, err := os.Stat(output); err != nil {
				t.Fatal(err)
			}
			r, w := io.Pipe()
			r.Close()
			defer w.Close()
			if code := run([]string{"--format", format, left, left}, w, &stderr); code != 3 {
				t.Fatalf("failed write returned %d", code)
			}
		})
	}
}

type onReport func([]byte) (int, error)

func (w onReport) Write(b []byte) (int, error) { return w(b) }

func TestInputChangesDuringReport(t *testing.T) {
	original, err := os.ReadFile(filepath.Join("..", "..", "testdata", "original.docx"))
	if os.IsNotExist(err) {
		t.Skip("run go run ./cmd/genfixtures first")
	}
	if err != nil {
		t.Fatal(err)
	}
	revised, err := os.ReadFile(filepath.Join("..", "..", "testdata", "format-only.docx"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"left.docx", "right.docx"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(file string, data []byte) string {
				path := filepath.Join(dir, file)
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
				return path
			}
			left, right := write("left.docx", original), write("right.docx", original)
			out := write("out.docx", []byte("previous"))
			var stderr bytes.Buffer
			stdout := onReport(func(b []byte) (int, error) { write(name, revised); return len(b), nil })
			code := run([]string{"--format=json", "--out", out, left, right}, stdout, &stderr)
			if code != 3 || !strings.Contains(stderr.String(), "out of date") {
				t.Fatalf("exit %d, stderr %s", code, stderr.String())
			}
			if data, err := os.ReadFile(out); err != nil || string(data) != "previous" {
				t.Fatal("previous export overwritten", err)
			}
		})
	}
}

func TestHeaderOnlyChange(t *testing.T) {
	dir := t.TempDir()
	original := filepath.Join("..", "..", "qa", "edgar-purchase", "original.docx")
	revised := filepath.Join(dir, "addendum.docx")
	out := filepath.Join(dir, "out.docx")
	src, err := zip.OpenReader(original)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	const header = "word/header1.xml"
	data, err := fs.ReadFile(&src.Reader, header)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, part := range src.File {
		if part.Name != header {
			if err := z.Copy(part); err != nil {
				t.Fatal(err)
			}
		}
	}
	w, err := z.Create(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(bytes.Replace(data, []byte("QA COPY ONLY"), []byte("QA COPY ONLY - ADDENDUM"), 1)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(revised, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, engine := range []string{"structural", "text"} {
		for _, pair := range [][2]string{{original, revised}, {revised, original}} {
			for _, flags := range [][]string{{"--format=json"}, {"--format=html", "--out", out}, {"--quiet", "--out", out}} {
				args := append([]string{"--engine", engine}, flags...)
				var stdout, stderr bytes.Buffer
				code := run(append(args, pair[0], pair[1]), &stdout, &stderr)
				if code != 3 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "header") {
					t.Fatalf("%v: exit %d, stdout %d bytes, stderr %q", args, code, stdout.Len(), stderr.String())
				}
				if data, err := os.ReadFile(out); err != nil || string(data) != "previous" {
					t.Fatal("overwrote output", err)
				}
			}
		}
	}
}
