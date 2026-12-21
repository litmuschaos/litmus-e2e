package pkg

import (
	"io/ioutil"
	"path/filepath"
	"strings"
	"testing"
)

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "manifest.yaml")
	if err := ioutil.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := ioutil.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestEditFile(t *testing.T) {
	path := writeTemp(t, "image: old\nname: old-name\nother: keep\n")

	if err := EditFile(path, "old", "new"); err != nil {
		t.Fatalf("EditFile failed: %v", err)
	}
	if got, want := readFile(t, path), "image: new\nname: new-name\nother: keep\n"; got != want {
		t.Fatalf("unexpected content %q, want %q", got, want)
	}

	if err := EditFile(path, "missing", "x"); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected an error naming the text that was not found, got %v", err)
	}
	if err := EditFile(filepath.Join(t.TempDir(), "nope.yaml"), "a", "b"); err == nil {
		t.Fatal("expected an error for a file that does not exist")
	}
}

func TestEditKeyValue(t *testing.T) {
	path := writeTemp(t, "- name: TOTAL_CHAOS_DURATION\n  value: '30'\n- name: OTHER\n  value: '30'\n")

	if err := EditKeyValue(path, "TOTAL_CHAOS_DURATION", "30", "60"); err != nil {
		t.Fatalf("EditKeyValue failed: %v", err)
	}
	// only the line after the key changes
	if got, want := readFile(t, path), "- name: TOTAL_CHAOS_DURATION\n  value: '60'\n- name: OTHER\n  value: '30'\n"; got != want {
		t.Fatalf("unexpected content %q, want %q", got, want)
	}

	if err := EditKeyValue(path, "NOT_THERE", "30", "60"); err == nil {
		t.Fatal("expected an error when the key is not in the file")
	}
	if err := EditKeyValue(filepath.Join(t.TempDir(), "nope.yaml"), "k", "a", "b"); err == nil {
		t.Fatal("expected an error for a file that does not exist")
	}
}

func TestAddAfterMatch(t *testing.T) {
	path := writeTemp(t, "spec:\n  components:\n    env:\n")

	if err := AddAfterMatch(path, "components:", "    runner: x"); err != nil {
		t.Fatalf("AddAfterMatch failed: %v", err)
	}
	if got, want := readFile(t, path), "spec:\n  components:\n    runner: x\n    env:\n"; got != want {
		t.Fatalf("unexpected content %q, want %q", got, want)
	}

	if err := AddAfterMatch(path, "NOT_THERE", "x"); err == nil {
		t.Fatal("expected an error when the key is not in the file")
	}
	if err := AddAfterMatch(filepath.Join(t.TempDir(), "nope.yaml"), "k", "x"); err == nil {
		t.Fatal("expected an error for a file that does not exist")
	}
}

func TestInt32Ptr(t *testing.T) {
	p := Int32Ptr(7)
	if p == nil || *p != 7 {
		t.Fatalf("Int32Ptr(7) = %v", p)
	}
	if Int32Ptr(7) == p {
		t.Fatal("each call should return a new pointer")
	}
}

func TestFetchManifestReadsLocalPaths(t *testing.T) {
	path := writeTemp(t, "kind: ChaosEngine\n")
	data, err := FetchManifest(path)
	if err != nil || string(data) != "kind: ChaosEngine\n" {
		t.Fatalf("unexpected result %q, %v", data, err)
	}
	if _, err := FetchManifest(filepath.Join(t.TempDir(), "nope.yaml")); err == nil {
		t.Fatal("expected an error for a local manifest that does not exist")
	}
}
