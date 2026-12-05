package main

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateArchive(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "example.txt")
	content := strings.Repeat("example content\n", 100)
	if err := os.WriteFile(input, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	output := filepath.Join(dir, "example.txt.zip")
	if err := createArchive("example.txt", input, output); err != nil {
		t.Fatal(err)
	}

	archive, err := zip.OpenReader(output)
	if err != nil {
		t.Fatalf("open ZIP archive: %v", err)
	}
	defer archive.Close()

	if len(archive.File) != 1 {
		t.Fatalf("got %d archive entries, want 1", len(archive.File))
	}
	entry := archive.File[0]
	if entry.Name != "example.txt" {
		t.Errorf("entry name = %q, want %q", entry.Name, "example.txt")
	}
	if entry.Method != zip.Deflate {
		t.Errorf("compression method = %d, want %d (deflate)", entry.Method, zip.Deflate)
	}
	reader, err := entry.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	got, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != content {
		t.Errorf("archive contents = %q, want %q", got, content)
	}
}
