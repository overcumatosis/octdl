package resolver

import "testing"

func TestParseTarget(t *testing.T) {
	tests := []struct {
		input string
		kind  TargetKind
		owner string
		repo  string
		name  string
		ok    bool
	}{
		{"GhostFrame", ShortName, "", "", "GhostFrame", true},
		{"overcumatosis/GhostFrame", GitHubRepo, "overcumatosis", "GhostFrame", "", true},
		{"overcumatosis/GhostFrame.git", GitHubRepo, "overcumatosis", "GhostFrame", "", true},
		{"https://github.com/overcumatosis/GhostFrame", GitHubRepo, "overcumatosis", "GhostFrame", "", true},
		{"https://github.com/overcumatosis/GhostFrame/releases", GitHubRepo, "overcumatosis", "GhostFrame", "", true},
		{"", 0, "", "", "", false},
		{"owner/repo/extra", 0, "", "", "", false},
		{"../evil", 0, "", "", "", false},
		{"con", 0, "", "", "", false},
		{"https://gitlab.com/owner/repo", 0, "", "", "", false},
	}
	for _, test := range tests {
		got, err := ParseTarget(test.input)
		if err != nil {
			if test.ok {
				t.Errorf("ParseTarget(%q) unexpected error: %v", test.input, err)
			}
			continue
		}
		if !test.ok {
			t.Errorf("ParseTarget(%q) expected error, got %+v", test.input, got)
			continue
		}
		if got.Kind != test.kind || got.Owner != test.owner || got.Repo != test.repo || got.Name != test.name {
			t.Errorf("ParseTarget(%q) = %+v, want kind=%v owner=%q repo=%q name=%q", test.input, got, test.kind, test.owner, test.repo, test.name)
		}
	}
}

func TestSafeName(t *testing.T) {
	if got := SafeName("../Ghost Frame"); got == "" || got == ".." || got == "." {
		t.Fatalf("SafeName produced unsafe segment %q", got)
	}
	if got := SafeName("CON"); got != "CON_" {
		t.Fatalf("SafeName(CON) = %q", got)
	}
	if got := SafeVersion("v3.0.0.0"); got != "v3.0.0.0" {
		t.Fatalf("SafeVersion = %q", got)
	}
}
