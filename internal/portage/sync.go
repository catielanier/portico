package portage

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type RepositorySyncer struct{}

func NewRepositorySyncer() *RepositorySyncer {
	return &RepositorySyncer{}
}

func (s *RepositorySyncer) Sync(
	repositoryName string,
) error {
	return s.SyncContext(context.Background(), repositoryName)
}

func (s *RepositorySyncer) SyncContext(
	ctx context.Context,
	repositoryName string,
) error {
	repositoryName = strings.TrimSpace(repositoryName)

	if repositoryName == "" {
		return fmt.Errorf("repository name cannot be empty")
	}

	if os.Geteuid() != 0 {
		return fmt.Errorf(
			"repository synchronization requires root privileges",
		)
	}

	cmd := exec.CommandContext(
		ctx,
		"emaint",
		"sync",
		"-r",
		repositoryName,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		return fmt.Errorf(
			"emaint sync -r %s failed: %w\n%s",
			repositoryName,
			err,
			string(output),
		)
	}

	if err := RecordRepositorySync(repositoryName); err != nil {
		return fmt.Errorf(
			"failed to record sync stamp for %s: %w",
			repositoryName,
			err,
		)
	}

	return nil
}
