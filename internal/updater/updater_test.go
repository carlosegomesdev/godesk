package updater

import "testing"

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.3.1", "v0.3.0", 1},
		{"v1.0.0", "0.9.9", 1},
		{"v0.3.0", "0.3.0", 0},
		{"v0.2.3", "v0.3.0", -1},
		{"v0.3.0-godesk", "v0.3.0", 0},
	}
	for _, tc := range cases {
		if got := CompareSemver(tc.a, tc.b); got != tc.want {
			t.Fatalf("CompareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestDesiredAssetNames(t *testing.T) {
	win64 := desiredAssetNames("windows", "amd64")
	if len(win64) != 2 || win64[0] != "GoDesk-windows-x64.exe" || win64[1] != "GoDesk.exe" {
		t.Fatalf("unexpected win64 assets: %v", win64)
	}
	win32 := desiredAssetNames("windows", "386")
	if len(win32) != 1 || win32[0] != "GoDesk-windows-x86.exe" {
		t.Fatalf("unexpected win32 assets: %v", win32)
	}
	mac := desiredAssetNames("darwin", "arm64")
	if len(mac) != 1 || mac[0] != "godesk-macos-arm64" {
		t.Fatalf("unexpected mac assets: %v", mac)
	}
	lin := desiredAssetNames("linux", "amd64")
	if len(lin) != 1 || lin[0] != "godesk-linux-amd64" {
		t.Fatalf("unexpected linux assets: %v", lin)
	}
}

func TestMatchSHA256(t *testing.T) {
	sample := "\xef\xbb\xbfaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  GoDesk-windows-x64.exe\r\n" +
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb *GoDesk.exe\n"
	if got := matchSHA256(sample, "GoDesk-windows-x64.exe"); got != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("BOM line mismatch: %q", got)
	}
	if got := matchSHA256(sample, "GoDesk.exe"); got != "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" {
		t.Fatalf("asterisk line mismatch: %q", got)
	}
}
