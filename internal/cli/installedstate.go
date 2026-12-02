package cli

import (
	"errors"
	"fmt"

	"github.com/catielanier/portico/internal/portage"
	"github.com/spf13/cobra"
)

// These checks run after Cobra's argument validation but before RunE.
//
// An invalid command/state combination stops before repository
// synchronization, sandbox creation, USE selection, or emerge.
func init() {
	installCmd.PreRunE = installedStatePreRun("install")
	rebuildCmd.PreRunE = installedStatePreRun("rebuild")
	updateCmd.PreRunE = installedStatePreRun("update")
}

func installedStatePreRun(
	action string,
) func(*cobra.Command, []string) error {
	return func(_ *cobra.Command, args []string) error {
		if action == "update" && len(args) == 0 {
			// Global @world updates have no individual input atom.
			return nil
		}

		atoms, err := packageAtomsFromArgs(args)
		if err != nil {
			return err
		}

		return validateInstalledStates(
			action,
			atoms,
			portage.LookupInstalledPackage,
		)
	}
}

type installedStateLookup func(string) (
	portage.InstalledPackageState,
	error,
)

func validateInstalledStates(
	action string,
	atoms []string,
	lookup installedStateLookup,
) error {
	var violations []error

	for _, atom := range atoms {
		state, err := lookup(atom)
		if err != nil {
			// An unavailable VDB query is not proof of absence.
			// Fail closed before any transaction side effects.
			return err
		}

		switch action {
		case "install":
			if state.InstalledVersion != "" {
				violations = append(
					violations,
					installAlreadyInstalledError(state),
				)
			}

		case "rebuild":
			if state.InstalledVersion == "" ||
				(state.VersionQualified &&
					!state.ExactVersionInstalled) {
				violations = append(
					violations,
					rebuildNotInstalledError(state),
				)
			}

		case "update":
			if state.InstalledVersion == "" {
				violations = append(
					violations,
					fmt.Errorf(
						"Atom %s is not installed.\n\n"+
							"Use:\n\n"+
							"  portico install %s",
						state.RequestedAtom,
						state.RequestedAtom,
					),
				)
			}

		default:
			return fmt.Errorf(
				"unsupported package action %q", action,
			)
		}
	}

	return errors.Join(violations...)
}

func installAlreadyInstalledError(
	state portage.InstalledPackageState,
) error {
	message := fmt.Sprintf(
		"Atom %s is already installed.",
		state.RequestedAtom,
	)

	if state.VersionQualified &&
		!state.ExactVersionInstalled {
		message = fmt.Sprintf(
			"Atom %s cannot be installed because %s is already installed.",
			state.RequestedAtom,
			state.Package,
		)
	}

	return fmt.Errorf(
		"%s\n"+
			"Installed: %s\n\n"+
			"To change USE flags or rebuild the installed package, use:\n\n"+
			"  portico rebuild %s\n\n"+
			"To update the installed package, use:\n\n"+
			"  portico update %s",
		message,
		state.InstalledVersion,
		state.Package,
		updateSuggestionTarget(state),
	)
}

func rebuildNotInstalledError(
	state portage.InstalledPackageState,
) error {
	if state.InstalledVersion == "" {
		return fmt.Errorf(
			"Atom %s is not installed.\n\n"+
				"Use:\n\n"+
				"  portico install %s",
			state.RequestedAtom,
			state.RequestedAtom,
		)
	}

	return fmt.Errorf(
		"Atom %s is not installed.\n"+
			"Installed: %s\n\n"+
			"To rebuild the installed version, use:\n\n"+
			"  portico rebuild %s\n\n"+
			"To update to the requested version (if available), use:\n\n"+
			"  portico update %s",
		state.RequestedAtom,
		state.InstalledVersion,
		state.Package,
		state.RequestedAtom,
	)
}

func updateSuggestionTarget(
	state portage.InstalledPackageState,
) string {
	if state.VersionQualified &&
		!state.ExactVersionInstalled {
		return state.RequestedAtom
	}

	return state.Package
}
