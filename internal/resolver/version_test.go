package resolver

import "testing"

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"1.2.3", "1.2.3", 0},
		{"v1.2.3", "1.2.3", 0},
		{"1.2.4", "1.2.3", 1},
		{"1.2.3", "1.2.4", -1},
		{"3.0.0.0", "3.0.0", 1},
		{"1.0.0-beta", "1.0.0", -1},
	}
	for _, test := range tests {
		if got := CompareVersions(test.a, test.b); got != test.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", test.a, test.b, got, test.want)
		}
	}
}

func TestNeedsUpdate(t *testing.T) {
	if NeedsUpdate("1.0.0", "1.0.0") {
		t.Fatal("same version should not update")
	}
	if !NeedsUpdate("1.0.1", "1.0.0") {
		t.Fatal("newer version should update")
	}
	if NeedsUpdate("1.0.0", "1.0.1") {
		t.Fatal("older version should not update")
	}
	if !NeedsUpdate("nightly-2", "nightly-1") {
		t.Fatal("unparseable different tags should update")
	}
}
