package portage

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestIsMissingEbuildsOutput(t *testing.T) {
	for _, test := range []struct {
		name string
		raw  string
		atom string
		want bool
	}{
		{"missing", `emerge: there are no ebuilds to satisfy "net-im/kde".`, "net-im/kde", true},
		{"capitalized", `!!! There are no ebuilds to satisfy "net-im/kde".`, "net-im/kde", true},
		{"masked", `!!! All ebuilds that could satisfy "net-im/kde" have been masked.`, "net-im/kde", false},
		{"masked plus missing dependency", "!!! All ebuilds that could satisfy \"net-im/kde\" have been masked.\n!!! There are no ebuilds to satisfy \"dependency/foo\".", "net-im/kde", false},
		{"dep conflict", `!!! Error: circular dependencies: net-im/kde`, "net-im/kde", false},
		{"license", `!!! net-im/kde is blocked by license requirements`, "net-im/kde", false},
		{"empty", "", "net-im/kde", false},
		{"missing dependency only", `!!! there are no ebuilds to satisfy "dev-libs/dep".`, "net-im/kde", false},
		{"versioned target", `!!! there are no ebuilds to satisfy "=app-misc/foo-1.2::guru".`, "=app-misc/foo-1.2::guru", true},
		{"unquoted target", `!!! there are no ebuilds to satisfy net-im/kde.`, "net-im/kde", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := IsMissingEbuildsOutput(test.raw, test.atom); got != test.want {
				t.Fatalf("IsMissingEbuildsOutput(%q) = %v, want %v", test.raw, got, test.want)
			}
		})
	}
}

func TestBuildAtomNotFoundErrorSingleSuggestion(t *testing.T) {
	result := BuildAtomNotFoundError("net-im/kde", []SearchResult{
		{Atom: "kde-plasma/kde", Name: "kde"},
		{Atom: "app-misc/kde-tools", Name: "kde-tools"},
	})
	if got, want := result.Error(), "Atom net-im/kde does not exist. Did you mean kde-plasma/kde?"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestBuildAtomNotFoundErrorMultipleAndDuplicateSuggestions(t *testing.T) {
	result := BuildAtomNotFoundError("net-im/foo", []SearchResult{
		{Atom: "dev-util/foo", Name: "foo"},
		{Atom: "app-misc/foo", Name: "foo"},
		{Atom: "dev-util/foo", Name: "foo"},
		{Atom: "app-misc/foobar", Name: "foobar"},
	})
	want := []string{"app-misc/foo", "dev-util/foo"}
	if !reflect.DeepEqual(result.Suggestions, want) {
		t.Fatalf("got %v, want %v", result.Suggestions, want)
	}
	if strings.Contains(result.Error(), "Did you mean") || !strings.Contains(result.Error(), "app-misc/foo\n  dev-util/foo") {
		t.Fatalf("ambiguous match was guessed or formatted incorrectly: %s", result.Error())
	}
}

func TestBuildAtomNotFoundErrorNoSuggestion(t *testing.T) {
	result := BuildAtomNotFoundError("net-im/missing", []SearchResult{{Atom: "app-misc/unrelated", Name: "unrelated"}})
	if got, want := result.Error(), "Atom net-im/missing does not exist."; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestBuildAtomNotFoundErrorDoesNotSuggestSameCategory(t *testing.T) {
	result := BuildAtomNotFoundError("=app-misc/foo-2.0::guru", []SearchResult{
		{Atom: "app-misc/foo", Name: "foo"},
		{Atom: "dev-util/foo", Name: "foo"},
	})
	if len(result.Suggestions) != 0 {
		t.Fatalf("unexpected same-category suggestion: %v", result.Suggestions)
	}
}

func TestRequestedCategoryPackage(t *testing.T) {
	for _, test := range []struct{ input, want string }{
		{"net-im/kde", "net-im/kde"},
		{"net-im/kde::guru", "net-im/kde"},
		{"=app-misc/foo-bar-1.2.3-r1::local", "app-misc/foo-bar"},
		{"=app-misc/foo-1.2", "app-misc/foo"},
		{"app-misc/foo-bar", "app-misc/foo-bar"},
	} {
		if got := requestedCategoryPackage(test.input); got != test.want {
			t.Errorf("requestedCategoryPackage(%q)=%q, want %q", test.input, got, test.want)
		}
	}
}

func TestFindPackageSourceCandidatesMissingAtomUsesExactNameSuggestion(t *testing.T) {
	installFakeEmergeForAtomTests(t)

	_, err := FindPackageSourceCandidates("net-im/kde")
	var missing *AtomNotFoundError
	if !errors.As(err, &missing) {
		t.Fatalf("expected AtomNotFoundError, got %v", err)
	}
	if got, want := missing.Error(), "Atom net-im/kde does not exist. Did you mean kde-plasma/kde?"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestFindPackageSourceCandidatesPreservesOtherFailures(t *testing.T) {
	installFakeEmergeForAtomTests(t)

	if err := CheckMissingPackageAtom("app-misc/valid-with-missing-dep"); err != nil {
		t.Fatalf("dependency failure is not a missing requested package: %v", err)
	}

	report, err := FindPackageSourceCandidates("app-misc/masked")
	if err != nil || report == nil || len(report.Candidates) != 1 || !report.Candidates[0].Masked {
		t.Fatalf("masked package should remain a valid source candidate; report=%+v err=%v", report, err)
	}
}

func installFakeEmergeForAtomTests(t *testing.T) {
	t.Helper()
	binDir := t.TempDir()
	path := filepath.Join(binDir, "emerge")
	script := `#!/bin/sh
if [ "$1" = "-pvO" ]; then
    case "$2" in
        net-im/kde)
            echo 'emerge: there are no ebuilds to satisfy "net-im/kde".' >&2
            exit 1 ;;
        app-misc/valid-with-missing-dep)
            echo 'emerge: there are no ebuilds to satisfy "dev-libs/missing".' >&2
            exit 1 ;;
        app-misc/masked)
            echo '!!! All ebuilds that could satisfy "app-misc/masked" have been masked.' >&2
            echo '- app-misc/masked-2.0::gentoo (masked by: ~amd64 keyword)' >&2
            exit 1 ;;
    esac
fi
if [ "$1" = "--search" ]; then
    if [ "$2" = "kde" ]; then
        echo '* kde-plasma/kde'
        echo '      Description: KDE metapackage'
        echo '* app-misc/kde-helper'
        echo '      Description: not an exact name match'
    fi
    exit 0
fi
exit 2
`
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestDisplayRequestedAtom(t *testing.T) {
	for _, test := range []struct{ input, want string }{
		{"net-im/kde", "net-im/kde"},
		{"=app-misc/foo-1.2.3::guru", "app-misc/foo@1.2.3::guru"},
		{"=app-misc/foo-bar-2.4-r1", "app-misc/foo-bar@2.4-r1"},
	} {
		if got := displayRequestedAtom(test.input); got != test.want {
			t.Errorf("displayRequestedAtom(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}
