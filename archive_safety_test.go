package main

import (
	"compress/gzip"
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/subcommands"
)

func TestStoreArchivePreservesOriginalOnFailure(t *testing.T) {
	for _, test := range []struct {
		name string
		fail func(t *testing.T, dir string)
	}{
		{
			name: "storage path",
			fail: func(t *testing.T, dir string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, "default"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "log write",
			fail: func(t *testing.T, dir string) {
				t.Helper()
				deprLog.filename = filepath.Join(dir, "missing", "depr.log")
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			input, dir, staging := setupArchiveTest(t)
			test.fail(t, dir)

			if status := runStoreArchive(t, input); status != subcommands.ExitFailure {
				t.Fatalf("exit status = %v, want failure", status)
			}
			got, err := os.ReadFile(input)
			if err != nil || string(got) != "original content" {
				t.Fatalf("original = %q, error = %v", got, err)
			}
			assertEmptyDir(t, staging)
		})
	}
}

func TestStoreArchiveRemovesOriginalAfterLogging(t *testing.T) {
	input, dir, staging := setupArchiveTest(t)
	if status := runStoreArchive(t, input); status != subcommands.ExitSuccess {
		t.Fatalf("exit status = %v, want success", status)
	}
	if _, err := os.Stat(input); !os.IsNotExist(err) {
		t.Fatalf("original still exists or cannot be checked: %v", err)
	}
	entries, err := deprLog.Read()
	if err != nil || len(entries) != 1 {
		t.Fatalf("log entries = %v, error = %v", entries, err)
	}
	entry := entries[0]
	if entry.Old != input || !entry.Archived {
		t.Fatalf("unexpected log entry: %+v", entry)
	}
	if _, err := os.Stat(filepath.Join(dir, entry.New)); err != nil {
		t.Fatalf("stored archive: %v", err)
	}
	assertEmptyDir(t, staging)
}

func TestStoreRetainsAllOriginalsWhenOneArchiveFails(t *testing.T) {
	input, _, staging := setupArchiveTest(t)
	other := filepath.Join(filepath.Dir(input), "other.txt")
	if err := os.WriteFile(other, []byte("other content"), 0600); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(staging, "input.zip")
	if err := os.WriteFile(archive, []byte("archive"), 0600); err != nil {
		t.Fatal(err)
	}
	files := map[string]storeDetails{
		input: {origPath: input, modPath: archive, archived: true},
		other: {origPath: other, modPath: filepath.Join(staging, "missing.zip"), archived: true},
	}
	if store(files, "default", "test") {
		t.Fatal("store succeeded with a missing archive")
	}
	for _, path := range []string{input, other} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("original %s: %v", path, err)
		}
	}
}

func setupArchiveTest(t *testing.T) (string, string, string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "storage")
	staging := filepath.Join(root, "staging")
	for _, path := range []string{dir, staging} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TMPDIR", staging)
	input := filepath.Join(root, "input.txt")
	if err := os.WriteFile(input, []byte("original content"), 0600); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "depr.log")
	if err := os.WriteFile(logPath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	oldDir, oldLog := deprDir, deprLog
	deprDir, deprLog = dir, &logfile{deprDir: dir, filename: logPath}
	t.Cleanup(func() { deprDir, deprLog = oldDir, oldLog })
	return input, dir, staging
}

func runStoreArchive(t *testing.T, inputs ...string) subcommands.ExitStatus {
	t.Helper()
	cmd := &storeCmd{}
	flags := flag.NewFlagSet("store", flag.ContinueOnError)
	cmd.SetFlags(flags)
	if err := flags.Parse(append([]string{"-a", "-msg", "test"}, inputs...)); err != nil {
		t.Fatal(err)
	}
	return cmd.Execute(context.Background(), flags)
}

func assertEmptyDir(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("staging entries = %v, error = %v", entries, err)
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestErrorWriterCapturesCloseWriteFailure(t *testing.T) {
	want := errors.New("write failed")
	w := &errorWriter{Writer: failingWriter{err: want}}
	gz := gzip.NewWriter(w)
	if _, err := io.WriteString(gz, "content"); err != nil && !errors.Is(err, want) {
		t.Fatal(err)
	}
	_ = gz.Close()
	if !errors.Is(w.err, want) {
		t.Fatalf("captured error = %v, want %v", w.err, want)
	}
}
