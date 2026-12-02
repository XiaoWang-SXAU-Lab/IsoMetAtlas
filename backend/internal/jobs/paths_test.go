package jobs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateRelComponent(t *testing.T) {
	for _, value := range []string{"neg", "QC_01", "sample-1"} {
		if err := validateRelComponent("polarity", value); err != nil {
			t.Errorf("validateRelComponent(%q) = %v", value, err)
		}
	}
	for _, value := range []string{"", ".", "..", "../neg", `..\neg`, "/neg", `neg\pos`, "C:neg", "a:b", "a/b"} {
		if err := validateRelComponent("polarity", value); err == nil {
			t.Errorf("validateRelComponent(%q) should fail", value)
		}
	}
}

func TestCleanRelPath(t *testing.T) {
	valid := map[string]string{
		"mzml/neg/QC_01.mzML": "mzml/neg/QC_01.mzML",
		`mzml\neg\QC_01.mzML`: "mzml/neg/QC_01.mzML",
		"a/../b":              "b",
	}
	for input, want := range valid {
		got, err := cleanRelPath("mzml_rel", input)
		if err != nil {
			t.Errorf("cleanRelPath(%q) error: %v", input, err)
			continue
		}
		if got != want {
			t.Errorf("cleanRelPath(%q) = %q, want %q", input, got, want)
		}
	}
	for _, input := range []string{
		"",
		".",
		"..",
		"../outside",
		`..\outside`,
		"/abs",
		`C:\abs`,
		"C:relative",
		"//server/share",
		`\\server\share`,
		"a\x00b",
		"a/b:stream",
	} {
		if _, err := cleanRelPath("mzml_rel", input); err == nil {
			t.Errorf("cleanRelPath(%q) should fail", input)
		}
	}
}

func TestResolveWithinRejectsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(root, "escape")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := resolveWithin(root, "escape/file.mzML"); err == nil {
		t.Fatal("expected symlink escape to be rejected")
	}
}

func TestResolveWithinAllowsMissingChildren(t *testing.T) {
	root := t.TempDir()
	got, err := resolveWithin(root, "run/neg/features/QC_01.featureXML")
	if err != nil {
		t.Fatal(err)
	}
	rootReal, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if !withinRoot(rootReal, got) {
		t.Fatalf("resolved path outside root: %s", got)
	}
}
