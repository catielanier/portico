package cli

import (
	"fmt"
	"os"

	"github.com/catielanier/portico/internal/i18n"
	"github.com/catielanier/portico/internal/privilege"
)

func privilegeNotice(choice privilege.Choice) string {
	t := i18n.MustDefault()

	fallback := string(choice.Utility)
	if fallback == "" {
		fallback = t.T("privilege_root_shell", nil)
	}

	switch choice.Warning {
	case privilege.MissingPreference:
		return t.T(
			"privilege_preference_missing",
			map[string]any{
				"Preferred": choice.Preferred,
				"Fallback":  fallback,
			},
		)

	case privilege.UnknownPreference:
		return t.T(
			"privilege_preference_unknown",
			map[string]any{
				"Preferred": choice.Preferred,
				"Fallback":  fallback,
			},
		)

	case privilege.UnreadableConfig:
		return t.T(
			"privilege_config_unreadable",
			map[string]any{
				"Reason":   choice.Cause,
				"Fallback": fallback,
			},
		)

	default:
		return ""
	}
}

// Used only to generate human-readable command suggestions.
func privilegeSuggestion(args ...string) (string, string) {
	choice := privilege.Resolve()
	argv := append([]string{"portico"}, args...)

	return choice.Format(argv...), privilegeNotice(choice)
}

func requireRoot(_ string) error {
	if privilege.IsRoot() {
		return nil
	}

	t := i18n.MustDefault()
	choice := privilege.Resolve()

	// Preserve the original arguments and options, not a reconstructed
	// version assembled from Cobra's positional arguments.
	argv := append([]string{"portico"}, os.Args[1:]...)

	message := t.T("privilege_root_required", nil)

	if notice := privilegeNotice(choice); notice != "" {
		message = notice + "\n\n" + message
	}

	instructions := "privilege_please_run"
	if choice.Utility == "" {
		instructions = "privilege_please_run_as_root"
	}

	return fmt.Errorf(
		"%s\n\n%s\n\n  %s",
		message,
		t.T(instructions, nil),
		choice.Format(argv...),
	)
}
