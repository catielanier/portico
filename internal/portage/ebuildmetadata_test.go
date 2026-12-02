package portage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLookupEbuildMetadata(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
[ "$1" = metadata ] || exit 3
[ "$2" = / ] || exit 3
[ "$3" = ebuild ] || exit 3
case "$4" in
  app-misc/foo-1.2.0)
    echo 'foo +bar'
    echo '|| ( foo bar )' ;;
  app-misc/no-flags-1.0)
    echo ''
    echo '' ;;
  app-misc/removed-1.0)
    echo "Package not found: '$4'" >&2
    exit 1 ;;
  *) exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "portageq"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	m, err := LookupEbuildMetadata("=app-misc/foo-1.2.0", "")
	if err != nil || len(m.IUSE) != 2 || m.RequiredUse != "|| ( foo bar )" {
		t.Fatalf("got %+v %v", m, err)
	}
	empty, err := LookupEbuildMetadata("=app-misc/no-flags-1.0", "")
	if err != nil || len(empty.IUSE) != 0 || empty.RequiredUse != "" {
		t.Fatalf("empty metadata: %+v %v", empty, err)
	}
	_, err = LookupEbuildMetadata("=app-misc/removed-1.0", "")
	if !errors.Is(err, ErrEbuildUnavailable) {
		t.Fatalf("expected missing ebuild, got %v", err)
	}
}
