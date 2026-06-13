package cli

import (
	"github.com/spf13/cobra"
)

func (a *App) chartCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "chart <slug>",
		Short: "Show chart metadata (e.g. owid chart life-expectancy)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			slug := args[0]
			a.progressf("fetching chart %q...", slug)
			chart, err := a.client.Chart(cmd.Context(), slug)
			if err != nil {
				return mapFetchErr(err)
			}
			return a.render(chart)
		},
	}
}
