package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveExactRebuildAtoms(t *testing.T) {
	dir := t.TempDir()
	portageq := `#!/bin/sh
case "$1 $2 $3" in
  "best_version / app-misc/foo" | "best_version / =app-misc/foo-1.2.0-r1")
    echo app-misc/foo-1.2.0-r1 ;;
  "best_version / app-misc/bar")
    echo app-misc/bar-4.0 ;;
  "metadata / ebuild")
    case "$4" in
      app-misc/foo-1.2.0-r1)
        echo 'foo bar'
        echo 'foo? ( bar )' ;;
      app-misc/bar-4.0)
        echo "Package not found: '$4'" >&2
        exit 1 ;;
      *) exit 3 ;;
    esac ;;
  *) echo "unexpected: $*" >&2; exit 3 ;;
esac
`
	emerge := `#!/bin/sh
[ "$1" = -pvO ] || exit 3
[ "$2" = app-misc/bar ] || exit 3
echo '[ebuild  N] app-misc/bar-4.1::gentoo'
`
	if err := os.WriteFile(filepath.Join(dir, "portageq"), []byte(portageq), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "emerge"), []byte(emerge), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	atoms, err := resolveExactRebuildAtoms([]string{"app-misc/foo"})
	if err != nil || len(atoms) != 1 || atoms[0] != "=app-misc/foo-1.2.0-r1" {
		t.Fatalf("%v %v", atoms, err)
	}
	_, err = resolveExactRebuildAtoms([]string{"app-misc/foo", "app-misc/bar"})
	if err == nil || !strings.Contains(err.Error(), "Unable to rebuild app-misc/bar") || !strings.Contains(err.Error(), "portico update app-misc/bar --use") {
		t.Fatalf("expected unavailable source error, got %v", err)
	}
}
