package portage

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// InstalledPackageState is read from Portage's installed-package database.
// Repository selection is intentionally separate from installed identity.
type InstalledPackageState struct {
	RequestedAtom         string
	Package               string
	InstalledVersion      string
	VersionQualified      bool
	ExactVersionInstalled bool
}

func LookupInstalledPackage(atom string) (InstalledPackageState, error) {
	atom = strings.TrimSpace(atom)
	pkg := requestedCategoryPackage(atom)
	if pkg == "" {
		return InstalledPackageState{}, fmt.Errorf(
			"cannot determine package identity for %q", atom,
		)
	}

	state := InstalledPackageState{
		RequestedAtom:    displayRequestedAtom(atom),
		Package:          pkg,
		VersionQualified: strings.HasPrefix(atom, "="),
	}

	installed, err := bestInstalledVersion(pkg)
	if err != nil {
		return state, err
	}

	if installed != "" && !strings.HasPrefix(installed, pkg+"-") {
		return state, fmt.Errorf(
			"portageq returned unexpected installed version %q for %s",
			installed, pkg,
		)
	}

	state.InstalledVersion = installed

	if !state.VersionQualified || installed == "" {
		state.ExactVersionInstalled = installed != ""
		return state, nil
	}

	// A version-qualified atom must match that installed version,
	// not merely another installed version of the same package.
	//
	// Repository qualifiers are excluded because source selection
	// is distinct from installed package identity.
	versionedAtom := strings.TrimPrefix(atom, "=")
	versionedAtom, _, _ = strings.Cut(versionedAtom, "::")

	exact, err := bestInstalledVersion("=" + versionedAtom)
	if err != nil {
		return state, err
	}

	if exact != "" && !strings.HasPrefix(exact, pkg+"-") {
		return state, fmt.Errorf(
			"portageq returned unexpected installed version %q for %s",
			exact, atom,
		)
	}

	state.ExactVersionInstalled = exact != ""
	return state, nil
}

// bestInstalledVersion queries Portage's installed-package database.
//
// An empty successful response means the atom is not installed.
// Command failures are never interpreted as "not installed".
func bestInstalledVersion(atom string) (string, error) {
	cmd := exec.Command("portageq", "best_version", "/", atom)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())

		if detail != "" {
			return "", fmt.Errorf(
				"could not query installed state of %s: %s: %w",
				atom, detail, err,
			)
		}

		return "", fmt.Errorf(
			"could not query installed state of %s: %w",
			atom, err,
		)
	}

	return strings.TrimSpace(stdout.String()), nil
}
