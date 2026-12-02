package portage

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// ErrEbuildUnavailable indicates that Portage has no ebuild metadata for an
// exact version. Installed VDB metadata and binary packages are not substitutes.
var ErrEbuildUnavailable = errors.New("ebuild is unavailable")

type EbuildMetadata struct {
	VersionedAtom string
	IUSE          []string
	RequiredUse   string
}

// LookupEbuildMetadata reads repository metadata for an exact CPV, with optional
// ::repository. It deliberately does not call best_visible, since that could
// silently substitute a newer version or hide a keyword-masked ebuild.
func LookupEbuildMetadata(versionedAtom, configRoot string) (EbuildMetadata, error) {
	target := strings.TrimPrefix(strings.TrimSpace(versionedAtom), "=")
	if target == "" || !strings.Contains(target, "/") {
		return EbuildMetadata{}, fmt.Errorf("invalid versioned ebuild %q", versionedAtom)
	}
	command := exec.Command("portageq", "metadata", "/", "ebuild", target, "IUSE", "REQUIRED_USE")
	if configRoot != "" {
		env := make([]string, 0, len(os.Environ())+1)
		for _, value := range os.Environ() {
			if !strings.HasPrefix(value, "PORTAGE_CONFIGROOT=") {
				env = append(env, value)
			}
		}
		command.Env = append(env, "PORTAGE_CONFIGROOT="+configRoot)
	}
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		if strings.Contains(stderr.String(), "Package not found:") {
			return EbuildMetadata{}, fmt.Errorf("%w: %s", ErrEbuildUnavailable, target)
		}
		return EbuildMetadata{}, fmt.Errorf("portageq metadata %s: %v: %w", target, strings.TrimSpace(stderr.String()), err)
	}
	values := strings.SplitN(stdout.String(), "\n", 3)
	if len(values) < 2 {
		return EbuildMetadata{}, fmt.Errorf("portageq metadata %s returned incomplete metadata", target)
	}
	return EbuildMetadata{
		VersionedAtom: target,
		IUSE:          strings.Fields(values[0]),
		RequiredUse:   strings.TrimSpace(values[1]),
	}, nil
}
