package cli

import "testing"

func TestVersionedRepositoryPackageTarget(t *testing.T) {
	inputs := []string{
		"app-misc/foo@1.3.0-r1::guru",
		"app-misc/foo::guru@1.3.0-r1",
	}
	for _, input := range inputs {
		got, err := packageAtomFromArg(input)
		if err != nil {
			t.Fatalf("%s: %v", input, err)
		}
		if got != "=app-misc/foo-1.3.0-r1::guru" {
			t.Errorf("%s: got %s", input, got)
		}
	}
}
