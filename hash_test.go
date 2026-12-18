package autoruns

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHashFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "abc")
	if err := os.WriteFile(path, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	md5Sum, sha1Sum, sha256Sum := hashFile(path)
	if want := "900150983cd24fb0d6963f7d28e17f72"; md5Sum != want {
		t.Errorf("md5: got %q, want %q", md5Sum, want)
	}
	if want := "a9993e364706816aba3e25717850c26c9cd0d89d"; sha1Sum != want {
		t.Errorf("sha1: got %q, want %q", sha1Sum, want)
	}
	if want := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"; sha256Sum != want {
		t.Errorf("sha256: got %q, want %q", sha256Sum, want)
	}
}

func TestHashFileUnreadable(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{filepath.Join(dir, "missing"), dir} {
		md5Sum, sha1Sum, sha256Sum := hashFile(path)
		if md5Sum != "" || sha1Sum != "" || sha256Sum != "" {
			t.Errorf("%s: expected empty hashes, got %q %q %q", path, md5Sum, sha1Sum, sha256Sum)
		}
	}
}
