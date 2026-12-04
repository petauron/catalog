package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalogCheckRejectsInvalidOrMissingInput(t *testing.T) {
	if err := run(nil); err == nil {
		t.Fatal("empty arguments accepted")
	}
	file := filepath.Join(t.TempDir(), "invalid.json")
	if err := os.WriteFile(file, []byte(`{"schemaVersion":999,"apps":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"--catalog", file}); err == nil {
		t.Fatal("invalid catalog accepted")
	}
	if err := run([]string{"--catalog", file, "--distribution-source", "../../catalog/distribution.json"}); err == nil {
		t.Fatal("combined --catalog and --distribution-source accepted")
	}
	for _, args := range [][]string{
		{"--root-directory", "../../catalog/trust", "--catalog", ""},
		{"--root-directory", "../../catalog/trust", "--distribution-source", "   "},
		{"--catalog", "../../catalog/testdata/v4/valid-catalog.json", "--root-directory", ""},
		{"--distribution-source", "../../catalog/distribution.json", "--catalog", ""},
	} {
		if err := run(args); err == nil {
			t.Fatalf("empty or conflicting explicit flag accepted: %v", args)
		}
	}
}

func TestCatalogCheckRequiresReviewedRootsWhenRequested(t *testing.T) {
	// The root gate runs before catalog parsing. A missing catalog must not mask this failure.
	directory := t.TempDir()
	err := run([]string{"--catalog", filepath.Join(directory, "not-read.json"), "--root-directory", directory})
	if err == nil || !strings.Contains(err.Error(), "no reviewed public roots") {
		t.Fatalf("root requirement was not checked first: %v", err)
	}
	if err := run([]string{"--catalog", "../../catalog/testdata/v4/valid-catalog.json"}); err != nil {
		t.Fatalf("contract checking without optional root validation failed: %v", err)
	}
	if err := run([]string{"--root-directory", "../../catalog/trust"}); err != nil {
		t.Fatalf("standalone root directory checking failed: %v", err)
	}
	if err := run([]string{"--distribution-source", "../../catalog/distribution.json"}); err != nil {
		t.Fatalf("distribution source checking failed: %v", err)
	}
}
