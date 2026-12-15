package commands

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/lucax88x/wentsketchy/cmd/cli/config"
	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/lucax88x/wentsketchy/internal/homedir"
	"github.com/lucax88x/wentsketchy/internal/version"
	"github.com/spf13/cobra"
)

// These commands support install.zsh and the docs. They read no widget data and
// never talk to SketchyBar.

// NewVersionCmd prints the release version the binary was built from.
func NewVersionCmd(output *console.Console) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the wentsketchy version",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			_, err := fmt.Fprintln(output.Stdout, version.Version)
			return err
		},
	}
}

// NewConfigCmd groups configuration helpers.
func NewConfigCmd(output *console.Console) *cobra.Command {
	configCmd := &cobra.Command{Use: "config", Short: "Configuration helpers"}
	configCmd.AddCommand(&cobra.Command{
		Use:   "check",
		Short: "Validate config.yaml (honours CONFIG_DIR)",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			dir, err := homedir.Get()
			if err != nil {
				return fmt.Errorf("config check: %w", err)
			}
			if _, err := config.ReadYaml(); err != nil {
				return err
			}
			_, err = fmt.Fprintf(output.Stdout, "%s/config.yaml is valid\n", dir)
			return err
		},
	})
	return configCmd
}

// NewCatalogCmd lists the themes, styles, positions and widgets config.yaml accepts.
func NewCatalogCmd(output *console.Console) *cobra.Command {
	var format string
	catalogCmd := &cobra.Command{
		Use:   "catalog",
		Short: "List themes, styles and widgets (json or tsv)",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			catalog := config.NewCatalog()
			switch format {
			case "json":
				encoder := json.NewEncoder(output.Stdout)
				encoder.SetIndent("", "  ")
				return encoder.Encode(catalog)
			case "tsv":
				return writeCatalogTSV(output, catalog)
			default:
				return fmt.Errorf("catalog: format must be json or tsv, got %q", format)
			}
		},
	}
	catalogCmd.Flags().StringVar(&format, "format", "json", "output format: json or tsv")
	return catalogCmd
}

// writeCatalogTSV prints one record per line, tab separated, first field the kind:
//
//	position <name>
//	theme    <name> <description> <background> <surface> <border> <foreground> <accent> <floating>
//	style    <name> <description>
//	widget   <name> <summary> <requires, comma separated>
func writeCatalogTSV(output *console.Console, catalog config.Catalog) error {
	var lines []string
	for _, position := range catalog.Positions {
		lines = append(lines, tsv("position", position))
	}
	for _, theme := range catalog.Themes {
		lines = append(lines, tsv("theme", theme.Name, theme.Description, theme.Background, theme.Surface,
			theme.Border, theme.Foreground, theme.Accent, strconv.FormatBool(theme.Floating)))
	}
	for _, style := range catalog.Styles {
		lines = append(lines, tsv("style", style.Name, style.Description))
	}
	for _, widget := range catalog.Widgets {
		lines = append(lines, tsv("widget", widget.Name, widget.Summary, strings.Join(widget.Requires, ",")))
	}
	_, err := fmt.Fprintln(output.Stdout, strings.Join(lines, "\n"))
	return err
}

func tsv(fields ...string) string {
	return strings.Join(fields, "\t")
}
