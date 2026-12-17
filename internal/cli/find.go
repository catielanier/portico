package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/catielanier/portico/internal/i18n"
	"github.com/catielanier/portico/internal/portage"
	"github.com/catielanier/portico/internal/privilege"
	"github.com/catielanier/portico/internal/ui"
	"github.com/spf13/cobra"
)

var findCmd = &cobra.Command{
	Use:   "find <query>",
	Short: "Search for packages by atom name or description",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		query := strings.Join(args, " ")

		if err := maybeSyncNeverSyncedRepositories(); err != nil {
			return err
		}

		results, err := portage.NewEmergeSearcher().Find(query)
		if err != nil {
			return err
		}

		renderFindResults(query, results)

		return nil
	},
}

func maybeSyncNeverSyncedRepositories() error {
	repositories, err := portage.EnabledRepositories()
	if err != nil {
		return err
	}

	pending := dedupeRepositories(
		portage.NeverSyncedRepositories(repositories),
	)

	if len(pending) == 0 {
		return nil
	}

	fmt.Println(ui.Warning(
		i18n.MustDefault().T("privilege_repos_unsynced", nil),
	))
	fmt.Println()

	for _, repository := range pending {
		fmt.Printf("  %s\n", repository.Name)
	}
	fmt.Println()

	if !privilege.IsRoot() {
		fmt.Println(
			i18n.MustDefault().T("privilege_sync_manual", nil),
		)

		choice := privilege.Resolve()

		if notice := privilegeNotice(choice); notice != "" {
			fmt.Println(ui.Warning(notice))
		}

		for _, repository := range pending {
			fmt.Printf(
				"  %s\n",
				choice.Format(
					"portico",
					"repo",
					"sync",
					repository.Name,
				),
			)
		}

		fmt.Println()
		return nil
	}

	confirmed, err := confirmDefaultNo(
		i18n.MustDefault().T("privilege_sync_confirm", nil),
	)
	if err != nil {
		return err
	}

	if !confirmed {
		return nil
	}

	syncer := portage.NewRepositorySyncer()

	for _, repository := range pending {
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

func renderFindResults(
	query string,
	results []portage.SearchResult,
) {
	fmt.Println(ui.Selected("Portico Find"))
	fmt.Println()
	fmt.Println(ui.Accent("Search:"))
	fmt.Printf("  %s\n", query)
	fmt.Println()

	if len(results) == 0 {
		fmt.Println("No packages found.")
		return
	}

	fmt.Println(ui.Accent("Matches:"))
	fmt.Println()

	for _, result := range results {
		fmt.Printf("  %s\n", result.Atom)

		if result.Description != "" {
			fmt.Printf("    %s\n", result.Description)
		}

		if len(result.Sources) > 0 {
			fmt.Println("    Available from:")

			for _, source := range result.Sources {
				status := strings.TrimSpace(source.Status)
				version := strings.TrimSpace(source.Version)

				if status == "" {
					status = "available"
				}

				styledStatus := ui.Success(status)

				switch strings.ToLower(status) {
				case "masked":
					styledStatus = ui.Warning(status)
				case "live":
					styledStatus = ui.Info(status)
				}

				if version == "" {
					fmt.Printf(
						"      %-10s %s\n",
						source.Repository,
						styledStatus,
					)
				} else {
					fmt.Printf(
						"      %-10s %-12s %s\n",
						source.Repository,
						version,
						styledStatus,
					)
				}
			}
		}

		fmt.Println()
	}

	fmt.Println(ui.Accent("Next:"))

	choice := privilege.Resolve()
	if notice := privilegeNotice(choice); notice != "" {
		fmt.Println(ui.Warning(notice))
	}

	if len(results) == 1 {
		fmt.Printf(
			"  %s\n",
			privilege.ShellJoin(
				"portico",
				"query",
				results[0].Atom,
			),
		)

		fmt.Printf(
			"  %s\n",
			choice.Format(
				"portico",
				"install",
				results[0].Atom,
			),
		)
		return
	}

	fmt.Println("  portico query <atom>")
	fmt.Printf(
		"  %s\n",
		choice.Format("portico", "install", "<atom>"),
	)
}
