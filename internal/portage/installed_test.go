package portage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLookupInstalledPackage(t *testing.T) {
	installFakePortageq(t)

	cases := []struct {
		atom      string
		packageID string
		installed string
		exact     bool
		qualified bool
	}{
		{
			"app-misc/absent",
			"app-misc/absent",
			"",
			false,
			false,
		},
		{
			"app-misc/installed",
			"app-misc/installed",
			"app-misc/installed-1.2",
			true,
			false,
		},
		{
			"=app-misc/installed-1.2",
			"app-misc/installed",
			"app-misc/installed-1.2",
			true,
			true,
		},
		{
			"=app-misc/installed-2.0",
			"app-misc/installed",
			"app-misc/installed-1.2",
			false,
			true,
		},
		{
			"=app-misc/absent-2.0",
			"app-misc/absent",
			"",
			false,
			true,
		},
		{
			"=app-misc/installed-1.2::local",
			"app-misc/installed",
			"app-misc/installed-1.2",
			true,
			true,
		},
		{
			"app-misc/installed::another-repo",
			"app-misc/installed",
			"app-misc/installed-1.2",
			true,
			false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.atom, func(t *testing.T) {
			got, err := LookupInstalledPackage(tc.atom)
			if err != nil {
				t.Fatal(err)
			}

			if got.Package != tc.packageID ||
				got.InstalledVersion != tc.installed ||
				got.ExactVersionInstalled != tc.exact ||
				got.VersionQualified != tc.qualified {
				t.Fatalf(
					"LookupInstalledPackage(%q) = %+v",
					tc.atom,
					got,
				)
			}
		})
	}
}

func TestLookupInstalledPackageFailsClosed(t *testing.T) {
	installFakePortageq(t)

	_, err := LookupInstalledPackage("app-misc/query-fails")

	if err == nil ||
		!strings.Contains(
			err.Error(),
			"could not query installed state",
		) {
		t.Fatalf(
			"expected a VDB lookup failure, got %v",
			err,
		)
	}
}

func installFakePortageq(t *testing.T) {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "portageq")

	script := `#!/bin/sh
[ "$1" = best_version ] && [ "$2" = / ] || exit 3
case "$3" in
  app-misc/installed|=app-misc/installed-1.2)
    echo app-misc/installed-1.2 ;;
  app-misc/absent|=app-misc/absent-2.0|=app-misc/installed-2.0)
    : ;;
  app-misc/query-fails)
    echo 'test query failure' >&2
    exit 7 ;;
  *)
    echo "unexpected query: $3" >&2
    exit 3 ;;
esac
`

	if err := os.WriteFile(
		path,
		[]byte(script),
		0o755,
	); err != nil {
		t.Fatal(err)
	}

	t.Setenv(
		"PATH",
		dir+string(os.PathListSeparator)+os.Getenv("PATH"),
	)
}
