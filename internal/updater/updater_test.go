package updater

import "testing"

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.2.0", "v0.1.9", 1},
		{"v1.0.0", "0.9.9", 1},
		{"v0.2.0", "0.2.0", 0},
		{"v0.2.0", "v0.2.1", -1},
		{"v0.2.0-godesk", "v0.2.0", 0},
	}
	for _, tc := range cases {
		if got := CompareSemver(tc.a, tc.b); got != tc.want {
			t.Fatalf("CompareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
