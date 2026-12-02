package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/catielanier/portico/internal/portage"
)

// resolveExactRebuildAtoms resolves every target against the installed VDB and
// checks the actual ebuild before any sandbox or interactive UI is created.
func resolveExactRebuildAtoms(atoms []string) ([]string, error) {
	result := make([]string, 0, len(atoms))
	for _, atom := range atoms {
		state, err := portage.LookupInstalledPackage(atom)
		if err != nil {
			return nil, err
		}
		if state.InstalledVersion == "" || (state.VersionQualified && !state.ExactVersionInstalled) {
			return nil, rebuildNotInstalledError(state)
		}
		exact := "=" + state.InstalledVersion
		if state.VersionQualified {
			exact = strings.TrimSpace(atom)
		} else if _, repository, ok := strings.Cut(atom, "::"); ok {
			exact += "::" + repository
		}
		// VDB is the authority on installed versions; the repository is the
		// authority on whether that version has a buildable ebuild.
		if _, err := portage.LookupEbuildMetadata(exact, ""); err != nil {
			if errors.Is(err, portage.ErrEbuildUnavailable) {
				return nil, unavailableRebuildError(state, exact)
			}
			return nil, err
		}
		result = append(result, exact)
	}
	return result, nil
}

func unavailableRebuildError(state portage.InstalledPackageState, exact string) error {
	version := strings.TrimPrefix(state.InstalledVersion, state.Package+"-")
	if state.VersionQualified {
		cpv, _, _ := strings.Cut(strings.TrimPrefix(exact, "="), "::")
		version = strings.TrimPrefix(cpv, state.Package+"-")
	}
	available := "not determined"
	if report, err := portage.FindPackageSourceCandidates(state.Package); err == nil {
		for _, candidate := range report.Candidates {
			if candidate.Version != "" && candidate.Version != version {
				available = candidate.Version
				break
			}
		}
	}
	return fmt.Errorf(
		"Unable to rebuild %s.\n\n"+
			"Installed version: %s\nRequested version: %s\nAvailable candidate: %s\n\n"+
			"The installed version is no longer available as an ebuild.\n"+
			"Portico cannot rebuild it against a different version without updating.\n\n"+
			"To update using your existing USE configuration:\n"+
			"  portico update %s\n\n"+
			"To update and modify USE flags:\n"+
			"  portico update %s --use\n\n"+
			"No changes have been made to your system.",
		state.Package, version, version, available, state.Package, state.Package,
	)
}
