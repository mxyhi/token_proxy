package testenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// OtherDrive is a folder with the permissions Windows gives a drive other
// than the profile's: every account of the computer reads and writes there,
// and a file made there is as open, whatever mode it was made with.
func OtherDrive(t testing.TB) string {
	t.Helper()
	d := filepath.Join(t.TempDir(), "drive")
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;0x1301bf;;;AU)(A;OICIIO;0x1301bf;;;AU)(A;OICI;0x1200a9;;;BU)(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		t.Fatal(err)
	}
	acl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(d, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(d, "plain")
	if err := os.WriteFile(plain, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !OpenToAll(t, plain) {
		t.Fatal("a file made there isn't open to every account: nothing to test")
	}
	if err := os.Remove(plain); err != nil {
		t.Fatal(err)
	}
	return d
}

// OpenToAll is whether every account of the computer may open p.
func OpenToAll(t testing.TB, p string) bool {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	a := sd.String()
	return strings.Contains(a, ";;;AU)") || strings.Contains(a, ";;;BU)") || strings.Contains(a, ";;;WD)")
}

// OnlyMine fails the test for each of ps that every account may open.
func OnlyMine(t testing.TB, ps ...string) {
	t.Helper()
	for _, p := range ps {
		if OpenToAll(t, p) {
			t.Errorf("%s is open to every account", filepath.Base(p))
		}
	}
}
