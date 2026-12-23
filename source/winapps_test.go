package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindWinApp(t *testing.T) {
	dir := t.TempDir()
	vid := filepath.Join(dir, "VidUp")
	os.MkdirAll(vid, 0o755)
	os.WriteFile(filepath.Join(vid, "VidUp.exe"), []byte("x"), 0o755)
	lan := filepath.Join(dir, "LANShare Files")
	os.MkdirAll(lan, 0o755)
	os.WriteFile(filepath.Join(lan, "LANShare.exe"), []byte("x"), 0o755)

	out := "\r\nHKEY_CURRENT_USER\\Software\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\{ABC}_is1\r\n" +
		"    DisplayName    REG_SZ    VidUp 2.16.0\r\n" +
		"    InstallLocation    REG_SZ    " + vid + "\\\r\n\r\n" +
		"HKEY_CURRENT_USER\\Software\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\LANShare\r\n" +
		"    DisplayName    REG_SZ    LANShare\r\n" +
		"    DisplayIcon    REG_SZ    \"" + filepath.Join(lan, "LANShare.exe") + "\",0\r\n" +
		"HKEY_CURRENT_USER\\Software\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\Other\r\n" +
		"    DisplayName    REG_SZ    Something Else\r\n"
	entries := parseUninstall(out)
	if len(entries) != 3 {
		t.Fatalf("entries %+v", entries)
	}
	if got := findWinApp(&WinApp{Name: "VidUp", Exe: "VidUp.exe"}, entries); got != filepath.Join(vid, "VidUp.exe") {
		t.Fatalf("vidup: %q", got)
	}
	if got := findWinApp(&WinApp{Name: "lanshare", Exe: "LANShare.exe"}, entries); got != filepath.Join(lan, "LANShare.exe") {
		t.Fatalf("lanshare (from icon, spaces in path): %q", got)
	}
	if got := findWinApp(&WinApp{Name: "CADieux", Exe: "CADieux.exe"}, entries); got != "" {
		t.Fatalf("not installed should be empty: %q", got)
	}
}
