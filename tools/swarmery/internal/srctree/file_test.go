package srctree

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestReadFile_Text(t *testing.T) {
	dir := realDir(t)
	p := filepath.Join(dir, "main.go")
	body := "package main\n"
	writeFile(t, p, body)
	f, err := ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	sum := sha256.Sum256([]byte(body))
	if f.Content != body || f.Size != int64(len(body)) || f.Binary || f.Truncated ||
		f.Language != "go" || f.Hash != hex.EncodeToString(sum[:]) {
		t.Fatalf("file = %+v", f)
	}
}

func TestReadFile_Binary(t *testing.T) {
	p := filepath.Join(realDir(t), "blob.bin")
	if err := os.WriteFile(p, []byte{'a', 0, 'b'}, 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !f.Binary || f.Content != "" || f.Size != 3 || f.Hash == "" {
		t.Fatalf("file = %+v, want binary with no content", f)
	}
}

// A NUL past the first 8000 bytes does not make the file binary.
func TestReadFile_LateNulIsText(t *testing.T) {
	p := filepath.Join(realDir(t), "late.txt")
	data := append(bytes.Repeat([]byte("a"), 8000), 0)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if f.Binary {
		t.Fatal("NUL at offset 8000 flagged binary")
	}
}

func TestReadFile_TooLarge(t *testing.T) {
	p := filepath.Join(realDir(t), "big.ts")
	data := bytes.Repeat([]byte("x"), MaxFileBytes+1)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	sum := sha256.Sum256(data)
	if !f.Truncated || f.Content != "" || f.Size != int64(len(data)) ||
		f.Language != "typescript" || f.Hash != hex.EncodeToString(sum[:]) {
		t.Fatalf("file = %+v, want truncated with empty content", f)
	}
}

func TestReadFile_ExactlyMaxIsNotTruncated(t *testing.T) {
	p := filepath.Join(realDir(t), "edge.txt")
	if err := os.WriteFile(p, bytes.Repeat([]byte("x"), MaxFileBytes), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if f.Truncated || len(f.Content) != MaxFileBytes {
		t.Fatalf("truncated=%v len=%d", f.Truncated, len(f.Content))
	}
}

func TestReadFile_Language(t *testing.T) {
	for name, want := range map[string]string{
		"a.ts": "typescript", "a.tsx": "tsx", "a.go": "go", "a.md": "markdown",
		"a.json": "json", "a.py": "python", "a.unknownext": "", "Makefile": "",
	} {
		if got := LanguageFor(name); got != want {
			t.Errorf("LanguageFor(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestReadFile_Directory(t *testing.T) {
	if _, err := ReadFile(realDir(t)); err == nil {
		t.Fatal("ReadFile on a directory must fail")
	}
}
