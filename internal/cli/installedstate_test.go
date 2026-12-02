package cli

import (
	"strings"
	"testing"

	"github.com/catielanier/portico/internal/portage"
)

func TestValidateInstalledStates(t *testing.T) {
	lookup := func(
		atom string,
	) (portage.InstalledPackageState, error) {
		switch atom {
		case "app-misc/installed":
			return portage.InstalledPackageState{
				RequestedAtom:         atom,
				Package:               atom,
				InstalledVersion:      atom + "-1.2",
				ExactVersionInstalled: true,
			}, nil

		case "app-misc/absent":
			return portage.InstalledPackageState{
				RequestedAtom: atom,
				Package:       atom,
			}, nil

		case "=app-misc/installed-2.0":
			return portage.InstalledPackageState{
				RequestedAtom:    "app-misc/installed@2.0",
				Package:          "app-misc/installed",
				InstalledVersion: "app-misc/installed-1.2",
				VersionQualified: true,
			}, nil

		default:
			t.Fatalf("unexpected atom %q", atom)
			return portage.InstalledPackageState{}, nil
		}
	}

	cases := []struct {
		name    string
		action  string
		atoms   []string
		wantErr string
	}{
		{
			"install absent",
			"install",
			[]string{"app-misc/absent"},
			"",
		},
		{
			"install installed",
			"install",
			[]string{"app-misc/installed"},
			"portico rebuild app-misc/installed",
		},
		{
			"rebuild installed",
			"rebuild",
			[]string{"app-misc/installed"},
			"",
		},
		{
			"rebuild absent",
			"rebuild",
			[]string{"app-misc/absent"},
			"portico install app-misc/absent",
		},
		{
			"rebuild wrong version",
			"rebuild",
			[]string{"=app-misc/installed-2.0"},
			"portico update app-misc/installed@2.0",
		},
		{
			"install wrong version",
			"install",
			[]string{"=app-misc/installed-2.0"},
			"cannot be installed",
		},
		{
			"targeted update installed",
			"update",
			[]string{"app-misc/installed"},
			"",
		},
		{
			"targeted update absent",
			"update",
			[]string{"app-misc/absent"},
			"portico install app-misc/absent",
		},
		{
			"targeted update other version",
			"update",
			[]string{"=app-misc/installed-2.0"},
			"",
		},
		{
			"multi-atom failure",
			"rebuild",
			[]string{
				"app-misc/installed",
				"app-misc/absent",
			},
			"Atom app-misc/absent is not installed",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateInstalledStates(
				tc.action,
				tc.atoms,
				lookup,
			)

			if tc.wantErr == "" && err != nil {
				t.Fatalf(
					"unexpected error: %v",
					err,
				)
			}

			if tc.wantErr != "" &&
				(err == nil ||
					!strings.Contains(
						err.Error(),
						tc.wantErr,
					)) {
				t.Fatalf(
					"expected %q in error, got %v",
					tc.wantErr,
					err,
				)
			}
		})
	}
}
