package cli

import (
	"context"
	"time"

	"github.com/catielanier/portico/internal/portage"
	"github.com/catielanier/portico/internal/privilege"
	"github.com/catielanier/portico/internal/ui"
)

const repositoryStaleAfter = 24 * time.Hour

func syncRepositoriesForMutation() error {
	if !privilege.IsRoot() {
		return requireRoot("sync repositories")
	}

	repositories, err := portage.EnabledRepositories()
	if err != nil {
		return err
	}

	repositoriesToSync := dedupeRepositories(
		portage.RepositoriesNeedingSync(
			repositories,
			repositoryStaleAfter,
		),
	)

	if len(repositoriesToSync) == 0 {
		return nil
	}

	syncer := portage.NewRepositorySyncer()

	for _, repository := range repositoriesToSync {
		repository := repository

		if err := ui.RunStepContext(
			"Syncing "+repository.Name,
			func(ctx context.Context) error {
				return syncer.SyncContext(ctx, repository.Name)
			},
		); err != nil {
			return err
		}
	}

	return nil
}

func dedupeRepositories(
	repositories []portage.RepositoryStatus,
) []portage.RepositoryStatus {
	seen := make(map[string]bool)
	out := make([]portage.RepositoryStatus, 0, len(repositories))

	for _, repository := range repositories {
		if repository.Name == "" || seen[repository.Name] {
			continue
		}

		seen[repository.Name] = true
		out = append(out, repository)
	}

	return out
}
