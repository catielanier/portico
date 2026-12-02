package portage

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// AtomNotFoundError represents a confirmed missing Portage package target.
// It is not used for masked packages, dependency errors, or an inconclusive
// package lookup.
type AtomNotFoundError struct {
	Atom        string
	Suggestions []string
}

func (e *AtomNotFoundError) Error() string {
	if e == nil {
		return ""
	}

	message := fmt.Sprintf("Atom %s does not exist.", e.Atom)
	switch len(e.Suggestions) {
	case 0:
		return message
	case 1:
		return message + " Did you mean " + e.Suggestions[0] + "?"
	default:
		return message + "\n\nPackages with the same name were found:\n\n  " +
			strings.Join(e.Suggestions, "\n  ")
	}
}

var noEbuildsToSatisfyPattern = regexp.MustCompile(`(?i)\b(?:there are )?no ebuilds to satisfy\s+["']?([^"'\s]+)`)

// IsMissingEbuildsOutput recognizes Portage's explicit no-match diagnostic
// for the requested target. A dependency may itself be missing while the
// requested package exists, so the target must match, not merely the phrase.
func IsMissingEbuildsOutput(raw string, atom string) bool {
	if strings.Contains(strings.ToLower(raw), "all ebuilds that could satisfy") {
		return false
	}

	for _, match := range noEbuildsToSatisfyPattern.FindAllStringSubmatch(raw, -1) {
		if len(match) <= 1 {
			continue
		}
		found := strings.TrimSpace(match[1])
		requested := strings.TrimSpace(atom)
		if found == requested || strings.TrimSuffix(found, ".") == requested {
			return true
		}
	}
	return false
}

// NewAtomNotFoundError looks for exact package-name matches in the configured
// Portage repositories. Search errors only suppress suggestions; the explicit
// no-ebuilds diagnostic has already established that the target is missing.
func NewAtomNotFoundError(atom string) *AtomNotFoundError {
	name := requestedPackageName(atom)
	if name == "" {
		return &AtomNotFoundError{Atom: displayRequestedAtom(atom)}
	}

	results, err := NewEmergeSearcher().Find(name)
	if err != nil {
		return &AtomNotFoundError{Atom: displayRequestedAtom(atom)}
	}

	return BuildAtomNotFoundError(atom, results)
}

// BuildAtomNotFoundError is kept separate from the search command for testing.
func BuildAtomNotFoundError(atom string, results []SearchResult) *AtomNotFoundError {
	missing := &AtomNotFoundError{Atom: displayRequestedAtom(atom)}
	name := requestedPackageName(atom)
	categoryPackage := requestedCategoryPackage(atom)
	if name == "" {
		return missing
	}

	// If the requested category/package exists, the mismatch is the version
	// or repository qualifier. Suggesting an entirely different category
	// would be misleading in that situation.
	for _, result := range results {
		if result.Atom == categoryPackage {
			return missing
		}
	}

	seen := make(map[string]bool)
	for _, result := range results {
		if result.Name != name || result.Atom == categoryPackage || result.Atom == "" {
			continue
		}
		if seen[result.Atom] {
			continue
		}
		seen[result.Atom] = true
		missing.Suggestions = append(missing.Suggestions, result.Atom)
	}

	sort.Strings(missing.Suggestions)
	return missing
}

// displayRequestedAtom presents exact version atoms in Portico's public
// atom@version syntax, rather than the internal =category/package-version form.
func displayRequestedAtom(atom string) string {
	atom = strings.TrimSpace(atom)
	if !strings.HasPrefix(atom, "=") {
		return atom
	}

	cp := requestedCategoryPackage(atom)
	withoutRepo := stripPackageSourceAtomDecoration(atom)
	if cp == "" || !strings.HasPrefix(withoutRepo, cp+"-") {
		return atom
	}

	result := cp + "@" + strings.TrimPrefix(withoutRepo, cp+"-")
	if repo := repositoryQualifier(atom); repo != "" {
		result += "::" + repo
	}
	return result
}

func requestedCategoryPackage(atom string) string {
	atom = strings.TrimSpace(atom)
	exactVersion := strings.HasPrefix(atom, "=")
	atom = stripPackageSourceAtomDecoration(atom)
	category, name, ok := strings.Cut(atom, "/")
	if !ok || category == "" || name == "" {
		return ""
	}
	if exactVersion {
		if start := findVersionStart(name); start > 0 {
			name = name[:start-1]
		}
	}
	return category + "/" + name
}

func requestedPackageName(atom string) string {
	cp := requestedCategoryPackage(atom)
	_, name, _ := strings.Cut(cp, "/")
	return name
}

// CheckMissingPackageAtom performs a read-only Portage discovery pass and
// returns an error only if Portage explicitly says that no ebuild matches.
// Other errors stay with the normal dependency/mask resolution workflow.
func CheckMissingPackageAtom(atom string) error {
	_, err := runPackageSourceDiscovery(atom)
	var missing *AtomNotFoundError
	if errors.As(err, &missing) {
		return missing
	}
	return nil
}

func CheckMissingPackageAtoms(atoms []string) error {
	for _, atom := range atoms {
		if err := CheckMissingPackageAtom(atom); err != nil {
			return err
		}
	}
	return nil
}
