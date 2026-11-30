package env

import (
	"path/filepath"
	"testing"
)

func TestFindPathEntryCaseInsensitiveAndExpanded(t *testing.T) {
	t.Setenv("USERPROFILE", `C:\Users\Test`)
	shims := filepath.Join(`C:\Users\Test`, ".octdl", "shims")
	entries, found := findPathEntry(`C:\Tools;%USERPROFILE%\.octdl\shims;`, shims)
	if !found {
		t.Fatal("expected expanded path to be found")
	}
	if len(entries) != 2 || entries[0] != `C:\Tools` {
		t.Fatalf("entries = %v", entries)
	}
}

func TestFindPathEntryMissing(t *testing.T) {
	_, found := findPathEntry(`C:\Tools;D:\Other`, `C:\Users\Test\.octdl\shims`)
	if found {
		t.Fatal("unexpected match")
	}
}

func TestCanonicalPathQuotes(t *testing.T) {
	got := canonicalPath(` "C:\Users\Test\.octdl\shims" `)
	want := `c:\users\test\.octdl\shims`
	if got != want {
		t.Fatalf("canonicalPath = %q, want %q", got, want)
	}
}
