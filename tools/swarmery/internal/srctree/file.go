package srctree

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// File is one file's content as the source browser serves it.
type File struct {
	Content   string `json:"content"` // "" when Binary or Truncated
	Size      int64  `json:"size"`
	Binary    bool   `json:"binary"`
	Truncated bool   `json:"truncated"`
	Language  string `json:"language"`
	Hash      string `json:"hash"` // sha256 hex of the whole file
}

// MaxFileBytes is the largest file whose content is returned.
const MaxFileBytes = 1 << 20

// binarySniffBytes is how much of the head is searched for a NUL byte.
const binarySniffBytes = 8000

// ReadFile reads an absolute, already-resolved path (see Resolve). Only
// regular files are read — a FIFO or device would block or never end.
func ReadFile(abs string) (File, error) {
	st, err := os.Stat(abs)
	if err != nil {
		return File{}, err
	}
	if !st.Mode().IsRegular() {
		return File{}, ErrNotFile
	}
	fh, err := os.Open(abs)
	if err != nil {
		return File{}, err
	}
	defer fh.Close()

	h := sha256.New()
	head := make([]byte, binarySniffBytes)
	n, err := io.ReadFull(fh, head)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return File{}, err
	}
	head = head[:n]
	h.Write(head)

	f := File{Language: LanguageFor(abs), Binary: bytes.IndexByte(head, 0) >= 0}
	var body []byte
	if st.Size() > MaxFileBytes {
		rest, err := io.Copy(h, fh)
		if err != nil {
			return File{}, err
		}
		f.Size = int64(n) + rest
	} else {
		rest, err := io.ReadAll(io.LimitReader(fh, MaxFileBytes+1-int64(n)))
		if err != nil {
			return File{}, err
		}
		h.Write(rest)
		body = append(head, rest...)
		f.Size = int64(len(body))
		if f.Size > MaxFileBytes {
			// Grew between Stat and read: finish the hash, drop the content.
			more, err := io.Copy(h, fh)
			if err != nil {
				return File{}, err
			}
			f.Size += more
			body = nil
		}
	}
	f.Truncated = f.Size > MaxFileBytes
	if !f.Binary && !f.Truncated {
		f.Content = string(body)
	}
	f.Hash = hex.EncodeToString(h.Sum(nil))
	return f, nil
}

var languages = map[string]string{
	".ts": "typescript", ".mts": "typescript", ".cts": "typescript",
	".tsx": "tsx", ".js": "javascript", ".mjs": "javascript", ".cjs": "javascript",
	".jsx": "jsx", ".go": "go", ".md": "markdown", ".mdx": "markdown",
	".json": "json", ".jsonc": "json", ".py": "python", ".rs": "rust",
	".sh": "bash", ".bash": "bash", ".zsh": "bash", ".yml": "yaml", ".yaml": "yaml",
	".toml": "toml", ".css": "css", ".scss": "scss", ".html": "html", ".htm": "html",
	".xml": "xml", ".svg": "xml", ".sql": "sql", ".swift": "swift", ".java": "java",
	".kt": "kotlin", ".rb": "ruby", ".c": "c", ".h": "c", ".cpp": "cpp", ".cc": "cpp",
	".hpp": "cpp", ".cs": "csharp", ".php": "php", ".lua": "lua", ".tf": "hcl",
	".proto": "protobuf", ".graphql": "graphql", ".vue": "vue", ".svelte": "svelte",
}

// LanguageFor names the syntax-highlighting language of a file by its
// extension; "" when unknown.
func LanguageFor(name string) string {
	return languages[strings.ToLower(filepath.Ext(name))]
}
