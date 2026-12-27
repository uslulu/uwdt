package backend

import (
	"archive/zip"
	"os"
	"testing"
)

func TestMacArchivePolicy(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode os.FileMode
		ok   bool
	}{
		{"UWDT.app/Contents/MacOS/pwdtt", 0755, true}, {"__MACOSX/UWDT.app/._Contents", 0600, true}, {"UWDT.app/Contents/", os.ModeDir | 0755, true},
		{"../outside", 0600, false}, {"/absolute", 0600, false}, {"UWDT.app/Contents", os.ModeSymlink | 0777, false}, {"a\\b", 0600, false},
	} {
		f, err := os.CreateTemp(t.TempDir(), "update")
		if err != nil {
			t.Fatal(err)
		}
		z := zip.NewWriter(f)
		h := zip.FileHeader{Name: tc.name}
		h.SetMode(tc.mode)
		if _, err = z.CreateHeader(&h); err != nil {
			t.Fatal(err)
		}
		if err = z.Close(); err != nil {
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
		if err = validateMacArchive(f.Name()); (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}
