package resolver

import "testing"

func ghostFrameRelease() *Release {
	return &Release{
		TagName: "3.0.0.0",
		Assets: []Asset{
			{Name: "GfBrand.exe", Size: 1000, BrowserDownloadURL: "https://example.test/GfBrand.exe"},
			{Name: "GfBrand.exe.sha256", Size: 80, BrowserDownloadURL: "https://example.test/GfBrand.exe.sha256"},
			{Name: "GhostFrame-3.0.0.0.zip", Size: 673202, BrowserDownloadURL: "https://example.test/GhostFrame-3.0.0.0.zip"},
			{Name: "GhostFrame.exe", Size: 900000, BrowserDownloadURL: "https://example.test/GhostFrame.exe"},
			{Name: "GhostFrame.exe.sha256", Size: 80, BrowserDownloadURL: "https://example.test/GhostFrame.exe.sha256"},
			{Name: "install.ps1", Size: 100, BrowserDownloadURL: "https://example.test/install.ps1"},
		},
	}
}

func TestSelectAssetPrefersZip(t *testing.T) {
	selected, err := SelectAsset(ghostFrameRelease(), "GhostFrame")
	if err != nil {
		t.Fatal(err)
	}
	if selected.Name != "GhostFrame-3.0.0.0.zip" || selected.Kind != AssetZip {
		t.Fatalf("selected %q (%s), want GhostFrame zip", selected.Name, selected.Kind)
	}
}

func TestSelectAssetRejectsUnsupported(t *testing.T) {
	release := &Release{TagName: "1.0", Assets: []Asset{
		{Name: "tool-linux.tar.gz"},
		{Name: "tool.7z"},
		{Name: "tool.sha256"},
	}}
	if _, err := SelectAsset(release, "tool"); err == nil {
		t.Fatal("expected no supported asset error")
	}
}

func TestFindChecksumAsset(t *testing.T) {
	release := ghostFrameRelease()
	checksum := FindChecksumAsset(release.Assets, "GhostFrame.exe")
	if checksum == nil || checksum.Name != "GhostFrame.exe.sha256" {
		t.Fatalf("checksum = %+v", checksum)
	}
	if checksum := FindChecksumAsset(release.Assets, "GhostFrame-3.0.0.0.zip"); checksum != nil {
		t.Fatalf("unexpected checksum %q", checksum.Name)
	}
}

func TestSelectAssetFallsBackToExe(t *testing.T) {
	release := &Release{TagName: "1.0", Assets: []Asset{
		{Name: "tool-linux.zip"},
		{Name: "tool.exe", Size: 10},
	}}
	selected, err := SelectAsset(release, "tool")
	if err != nil {
		t.Fatal(err)
	}
	if selected.Name != "tool.exe" || selected.Kind != AssetExe {
		t.Fatalf("selected %q", selected.Name)
	}
}
