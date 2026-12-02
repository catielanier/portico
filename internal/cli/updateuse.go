package cli

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/catielanier/portico/internal/portage"
	"github.com/catielanier/portico/internal/ui"
	"github.com/catielanier/portico/internal/useflags"
	"github.com/spf13/cobra"
)

var errUpdateUseCancelled = errors.New("interactive update USE selection cancelled")

func init() {
	updateCmd.Flags().Bool("use", false, "Interactively select USE flags for a single package update")
	updateCmd.Args = func(cmd *cobra.Command, args []string) error {
		use, err := cmd.Flags().GetBool("use")
		if err != nil {
			return err
		}
		if use && len(args) != 1 {
			return fmt.Errorf("--use requires exactly one package atom.\n\n" +
				"Interactive USE flag selection is not supported for\n" +
				"system-wide or multi-package updates.\n\n" +
				"Usage:\n    portico update <atom> --use")
		}
		return validateZeroOrMorePackageTargetArgs(cmd, args)
	}
}

// updateSelection contains the requested, explicit delta. An empty flags slice
// is valid: the package may have no selectable IUSE flags.
type updateSelection struct {
	Atom            string
	Flags           []string
	PriorUseChanges []portage.RequiredUseChange
}

// prepareUpdateSelection resolves Portage's update graph in the sandbox first,
// so masks and keyword policy decide the target version, not Portico's own
// version comparison. This may ask to confirm sandbox-only dependency changes.
func prepareUpdateSelection(atom string, sandbox *portage.ConfigSandbox, actions *InstallMaskActions) (updateSelection, error) {
	preview, err := resolveUpdatePretendProblemsInSandbox([]string{atom}, sandbox, actions)
	if err != nil {
		return updateSelection{}, err
	}
	if preview == nil || preview.Err != nil || preview.Result == nil {
		if preview != nil && preview.Result != nil {
			return updateSelection{}, fmt.Errorf("unable to resolve the package update:\n%s", preview.Result.Raw)
		}
		return updateSelection{}, fmt.Errorf("Portage could not resolve the requested package update")
	}

	target, err := updateTargetFromPretend(preview.Result.Raw, atom, true)
	if err != nil {
		return updateSelection{}, err
	}

	metadata, err := portage.LookupEbuildMetadata(target, sandbox.Root)
	if errors.Is(err, portage.ErrEbuildUnavailable) {
		return updateSelection{}, fmt.Errorf("the update candidate %s has no available ebuild; --use requires source metadata", target)
	}
	if err != nil {
		return updateSelection{}, err
	}

	selection := updateSelection{Atom: target, PriorUseChanges: preview.RequiredUseChanges}
	if len(metadata.IUSE) == 0 {
		return selection, nil
	}

	query, err := portage.NewEqueryQuerierWithConfigRoot(sandbox.Root).Query(target)
	if err != nil {
		return updateSelection{}, fmt.Errorf("cannot inspect USE configuration for %s: %w", target, err)
	}

	// IUSE from the exact ebuild is authoritative. An equery lookup on its own
	// must not accidentally add flags belonging only to the installed version.
	query.Uses, err = useFlagsFromExactEbuild(metadata.IUSE, query.Uses)
	if err != nil {
		return updateSelection{}, fmt.Errorf("incomplete USE metadata for %s: %w", target, err)
	}
	selections := useflags.FromQuery(query)
	if len(selections) == 0 {
		return selection, nil
	}

	fmt.Println()
	fmt.Println(ui.Info("Select USE flags for the package version Portage will update to:"))
	fmt.Printf("  %s\n\n", target)
	chosen, ok, err := ui.RunUsePicker(target, selections, metadata.RequiredUse)
	if err != nil {
		return updateSelection{}, err
	}
	if !ok {
		return updateSelection{}, errUpdateUseCancelled
	}

	selection.Flags = useflags.SelectedFlags(chosen)
	if len(selection.Flags) > 0 {
		if _, err := portage.WritePackageUseEntry(sandbox.PortageConfigPath, target, selection.Flags); err != nil {
			return updateSelection{}, err
		}
	}
	return selection, nil
}

func useFlagsFromExactEbuild(iuse []string, current []portage.UseFlag) ([]portage.UseFlag, error) {
	known := make(map[string]portage.UseFlag, len(current))
	for _, flag := range current {
		known[flag.Name] = flag
	}
	result := make([]portage.UseFlag, 0, len(iuse))
	seen := make(map[string]bool)
	for _, raw := range iuse {
		name := strings.TrimLeft(raw, "+-")
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		flag, found := known[name]
		if !found {
			return nil, fmt.Errorf("equery did not report target-version flag %s", name)
		}
		result = append(result, flag)
	}
	return result, nil
}

// merge lines retain the exact CPV and ::repository in Raw even though the
// public MergePackage.Atom intentionally stores only category/package.
var updateCandidatePattern = regexp.MustCompile(`([A-Za-z0-9+_.-]+/[A-Za-z0-9+_.-]+-[0-9][A-Za-z0-9+_.-]*)(?::[^:\s]+)?::([A-Za-z0-9+_.-]+)`)

// requireUpgrade is used for the initial candidate. On a revalidation pass a
// legitimate update may be listed with another action code, but must remain
// pinned to precisely the version selected by the user.
func updateTargetFromPretend(raw, requested string, requireUpgrade bool) (string, error) {
	transaction := portage.ParseMergeTransaction(raw)
	if transaction == nil {
		return "", fmt.Errorf("no update transaction was returned for %s", requested)
	}

	base, _, _ := strings.Cut(strings.TrimPrefix(requested, "="), "::")
	if hyphen := portageVersionStart(base); strings.HasPrefix(requested, "=") && hyphen > 0 {
		base = base[:hyphen]
	}

	for _, pkg := range transaction.Packages {
		if requireUpgrade && pkg.Action != portage.MergeActionUpdate {
			continue
		}
		// Never mistake a downgrade for an update.
		if requireUpgrade && strings.Contains(strings.SplitN(pkg.Raw, "]", 2)[0], " D") {
			continue
		}
		matches := updateCandidatePattern.FindStringSubmatch(pkg.Raw)
		if len(matches) != 3 || !strings.HasPrefix(matches[1], base+"-") {
			continue
		}
		versionText := strings.TrimPrefix(matches[1], base+"-")
		if versionText == "" || versionText[0] < '0' || versionText[0] > '9' {
			continue
		}
		if strings.HasPrefix(requested, "=") {
			exactRequested, _, _ := strings.Cut(strings.TrimPrefix(requested, "="), "::")
			if exactRequested != matches[1] {
				continue
			}
		}
		if requestedRepo := portageRepository(requested); requestedRepo != "" && requestedRepo != matches[2] {
			continue
		}
		return "=" + matches[1] + "::" + matches[2], nil
	}
	return "", fmt.Errorf("no newer update candidate was selected by Portage for %s", requested)
}

func portageVersionStart(atom string) int {
	slash := strings.IndexByte(atom, '/')
	if slash < 0 {
		return 0
	}
	for i := slash + 1; i < len(atom)-1; i++ {
		if atom[i] == '-' && atom[i+1] >= '0' && atom[i+1] <= '9' {
			return i
		}
	}
	return 0
}

func portageRepository(atom string) string {
	_, repo, _ := strings.Cut(atom, "::")
	return strings.TrimSpace(repo)
}

func mergeRequiredUseForUpdate(first, second []portage.RequiredUseChange) []portage.RequiredUseChange {
	return dedupeRequiredUseChanges(append(append([]portage.RequiredUseChange(nil), first...), second...))
}

// applyInteractiveUpdateConfigToSystem preserves the sandbox's package.use
// append order: preliminary dependency changes, explicit user choices, then
// any additional requirements found during final pretend resolution.
func applyInteractiveUpdateConfigToSystem(selection updateSelection, subsequent []portage.RequiredUseChange, actions *InstallMaskActions) error {
	if _, err := applyInstallConfigToSystem(nil, actions, selection.PriorUseChanges); err != nil {
		return err
	}
	if len(selection.Flags) > 0 {
		if _, err := portage.WritePackageUseEntry(portage.SystemPortageConfigPath, selection.Atom, selection.Flags); err != nil {
			return err
		}
	}
	for _, change := range dedupeRequiredUseChanges(subsequent) {
		if _, err := portage.WritePackageUseEntry(portage.SystemPortageConfigPath, change.Atom, change.Flags); err != nil {
			return err
		}
	}
	return nil
}
