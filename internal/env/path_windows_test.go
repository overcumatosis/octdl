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

func TestRemovePathEntry(t *testing.T) {
	t.Setenv("USERPROFILE", `C:\Users\Test`)
	shims := filepath.Join(`C:\Users\Test`, ".octdl", "shims")

	cases := []struct {
		name    string
		value   string
		dir     string
		want    string
		changed bool
	}{
		{
			name:    "middle entry",
			value:   `C:\Tools;%USERPROFILE%\.octdl\shims;D:\Other`,
			dir:     shims,
			want:    `C:\Tools;D:\Other`,
			changed: true,
		},
		{
			name:    "only entry",
			value:   `%USERPROFILE%\.octdl\shims`,
			dir:     shims,
			want:    "",
			changed: true,
		},
		{
			name:    "missing",
			value:   `C:\Tools;D:\Other`,
			dir:     shims,
			want:    `C:\Tools;D:\Other`,
			changed: false,
		},
		{
			name:    "case and quoting",
			value:   `"C:\Tools";"c:\users\test\.OCTDL\shims"`,
			dir:     shims,
			want:    `"C:\Tools"`,
			changed: true,
		},
	}

	for _, test := range cases {
		got, changed := removePathEntry(test.value, test.dir)
		if changed != test.changed {
			t.Errorf("%s: changed=%v want %v", test.name, changed, test.changed)
		}
		if got != test.want {
			t.Errorf("%s: got %q want %q", test.name, got, test.want)
		}
	}
}

func TestRemovePathEntryPreservesUnrelatedEntries(t *testing.T) {
	t.Setenv("USERPROFILE", `C:\Users\Test`)
	value := `%USERPROFILE%\bin;%USERPROFILE%\.octdl\shims`
	got, changed := removePathEntry(value, filepath.Join(`C:\Users\Test`, ".octdl", "shims"))
	if !changed {
		t.Fatal("expected change")
	}
	if got != `%USERPROFILE%\bin` {
		t.Fatalf("got %q", got)
	}
}
