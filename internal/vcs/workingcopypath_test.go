package vcs

import "testing"

func TestCheckWorkingCopyPath(t *testing.T) {
	valid := []string{
		"main.go",
		"cmd/opencodereview/main.go",
		"./cmd/main.go",
		"dir/../dir/file.txt",
		"weird name/file (1).txt",
	}
	for _, p := range valid {
		if err := CheckWorkingCopyPath(p); err != nil {
			t.Errorf("CheckWorkingCopyPath(%q) = %v, want nil", p, err)
		}
	}

	invalid := []string{
		"",
		"-r",
		"--config-dir=/tmp/evil",
		"https://evil.example.com/repo/file.txt",
		"file:///etc/passwd",
		"/etc/passwd",
		"//host/share/file",
		"C:/Windows/win.ini",
		`c:\Windows\win.ini`,
		"../../etc/passwd",
		"..",
		`..\..\secret`,
		"dir/../../outside.txt",
		"file\nname",
		"file\x00name",
	}
	for _, p := range invalid {
		if err := CheckWorkingCopyPath(p); err == nil {
			t.Errorf("CheckWorkingCopyPath(%q) = nil, want error", p)
		}
	}
}
