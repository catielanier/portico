package cli

import (
	"strings"
	"testing"

	"github.com/catielanier/portico/internal/portage"
)

func TestUpdateTargetFromPretend(t *testing.T) {
	cases := []struct {
		name, output, wanted, result string
		requireUpgrade               bool
		shouldFail                   bool
	}{
		{
			name:   "upgrade with revision",
			output: "[ebuild  U   ] app-misc/foo-1.3.0-r1::gentoo [1.2.0::gentoo] USE=\"bar\"\nTotal: 1 package (1 upgrade)",
			wanted: "app-misc/foo", result: "=app-misc/foo-1.3.0-r1::gentoo", requireUpgrade: true,
		},
		{
			name:   "another package not target",
			output: "[ebuild  U   ] app-misc/foobar-1.3.0::gentoo [1.2.0::gentoo]",
			wanted: "app-misc/foo", requireUpgrade: true, shouldFail: true,
		},
		{
			name:   "rebuild is not update",
			output: "[ebuild  R   ] app-misc/foo-1.2.0::gentoo [1.2.0::gentoo]",
			wanted: "app-misc/foo", requireUpgrade: true, shouldFail: true,
		},
		{
			name:   "downgrade rejected",
			output: "[ebuild  U D ] app-misc/foo-1.1.0::gentoo [1.2.0::gentoo]",
			wanted: "app-misc/foo", requireUpgrade: true, shouldFail: true,
		},
		{
			name:   "repository respected",
			output: "[ebuild  U   ] app-misc/foo-1.3.0::gentoo [1.2.0::gentoo]",
			wanted: "app-misc/foo::guru", requireUpgrade: true, shouldFail: true,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got, err := updateTargetFromPretend(tt.output, tt.wanted, tt.requireUpgrade)
			if tt.shouldFail && err == nil {
				t.Fatalf("expected an error, got %s", got)
			}
			if !tt.shouldFail && (err != nil || got != tt.result) {
				t.Fatalf("got %q, err %v; wanted %q", got, err, tt.result)
			}
		})
	}
}

func TestUseFlagsFromExactEbuild(t *testing.T) {
	installed := []portage.UseFlag{{Name: "old", EnabledForBuild: true}, {Name: "gtk", EnabledForBuild: true}, {Name: "new", EnabledForBuild: false}, {Name: "off", EnabledForBuild: false}}
	flags, err := useFlagsFromExactEbuild([]string{"gtk", "+new", "-off", "gtk"}, installed)
	if err != nil {
		t.Fatal(err)
	}
	if len(flags) != 3 || flags[0].Name != "gtk" || flags[1].Name != "new" || flags[1].EnabledForBuild || flags[2].Name != "off" {
		t.Fatalf("unexpected flags: %+v", flags)
	}
	for _, f := range flags {
		if strings.Contains(f.Name, "old") {
			t.Fatal("old version flag leaked into target")
		}
	}
	if _, err := useFlagsFromExactEbuild([]string{"missing"}, installed); err == nil {
		t.Fatal("missing effective flag should not be guessed")
	}
}
