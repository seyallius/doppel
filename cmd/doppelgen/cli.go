// Package main. cli.go - Handles cobra command definition, flag registration, validation,
// and configuration mapping for the doppelgen tool.
package main

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/seyallius/doppel/cmd/doppelgen/internal/types"
	"github.com/spf13/cobra"
)

// -------------------------------------------- Public API --------------------------------------------

// newRootCmd creates and returns the root cobra command for doppelgen.
// It registers flags for type filtering, package targeting, output directory, preview mode,
// custom tag keys, and an optional module-root override for cross-package resolution.
// If type names are provided, they are validated against Go identifier rules.
// Returns an error during execution if any type name is invalid.
func newRootCmd() *cobra.Command {
	var (
		typeNames  string
		packages   []string
		output     string
		preview    bool
		tag        string
		moduleRoot string
		strict     []string
		copyBase   []string
		check      bool
	)

	cmd := &cobra.Command{
		Use:          "doppelgen",
		SilenceUsage: true, // a run error is not a usage error; the flag list would bury it
		Short:        "Generate Clone() method implementations from doppel struct tags",
		Long: `doppelgen is a code generator that reads Go source files with doppel struct tags
and emits Clone() method implementations. It analyses struct fields, resolves type
dependencies across packages, and produces idiomatic Go code with proper
deep/shallow/empty/skip semantics.

Cross-package support:
  - Project-internal types (under the same Go module) are parsed recursively,
    and Clone() implementations are generated for their structs automatically.
  - Third-party types (from external modules) receive convention-function stubs
    with //todo comments indicating the expected function signature.
  - Multiple packages can be specified using multiple --package flags.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := &types.GeneratorConfig{
				Output:     output,
				Preview:    preview,
				Tag:        tag,
				Packages:   packages,
				ModuleRoot: moduleRoot,
				Strict:     strict,
				CopyBase:   copyBase,
				Check:      check || envTrue("DOPPELGEN_CHECK"),
			}
			if cfg.Check && cfg.Preview {
				return fmt.Errorf("--check and --preview cannot be combined: --check writes nothing and prints nothing")
			}
			for flagName, names := range map[string][]string{"strict": strict, "copy-base": copyBase} {
				for _, name := range names {
					if name != "*" && !isValidGoIdent(name) {
						return fmt.Errorf("invalid --%s type name %q: must be a valid Go identifier", flagName, name)
					}
				}
			}

			// Validate type names (CLI-specific syntax check)
			if typeNames != "" {
				cfg.TypeNames = splitComma(typeNames)
				// Validate that type names are valid identifiers.
				for _, name := range cfg.TypeNames {
					if !isValidGoIdent(name) {
						return fmt.Errorf("invalid type name %q: must be a valid Go identifier", name)
					}
				}
			}

			return run(cfg)
		},
	}

	// Register flags — matching the original flagSet interface.
	cmd.Flags().StringVarP(&typeNames, "type", "t", "", "Comma-separated list of type names to generate (default: all tagged structs)")
	cmd.Flags().StringArrayVarP(&packages, "package", "p", nil, "Target package directory (can be specified multiple times)")
	cmd.Flags().StringVarP(&output, "output", "o", "", "Output directory for generated files (default: package directory, locked for multi-package)")
	cmd.Flags().BoolVar(&preview, "preview", false, "Print generated code to stdout without writing files")
	cmd.Flags().StringVar(&tag, "tag", "doppel", "Struct tag key to look for")
	cmd.Flags().BoolVar(&check, "check", false,
		"Write nothing; exit non-zero if any generated file is missing or differs from what doppelgen would write.\n"+
			"Under go generate use DOPPELGEN_CHECK=1 go generate ./... so every directive runs as written.")
	cmd.Flags().StringSliceVar(&strict, "strict", nil,
		"Add a compile-time guard that stops the build when the struct changes after Clone() was generated.\n"+
			"Bare --strict guards every generated type; --strict=A,B guards only those (the value needs the '=').")
	cmd.Flags().Lookup("strict").NoOptDefVal = "*"
	cmd.Flags().StringSliceVar(&copyBase, "copy-base", nil,
		"Start Clone() from a copy of the struct (c := *x) and overwrite only the fields it handles, so a field added\n"+
			"after generation is copied by assignment instead of zeroed. Bare --copy-base applies to every generated type;\n"+
			"--copy-base=A,B only to those (the value needs the '='). Unexported fields are copied too.")
	cmd.Flags().Lookup("copy-base").NoOptDefVal = "*"
	cmd.Flags().StringVar(&moduleRoot, "module-root", "",
		"Override the Go module root directory. Defaults to auto-detection by walking up from --package until go.mod is found.\n"+
			"Use this when go.mod is not in a parent of --package, or when running in unusual project layouts.")

	return cmd
}

// -------------------------------------------- Internal Helpers --------------------------------------------

// envTrue reports whether the environment variable is set to something other than "", "0" or "false".
func envTrue(name string) bool {
	switch strings.ToLower(os.Getenv(name)) {
	case "", "0", "false":
		return false
	}
	return true
}

// splitComma splits a comma-separated string into a sorted slice of trimmed, non-empty strings.
// It safely handles extra whitespace and ignores empty segments.
func splitComma(s string) []string {
	var result []string
	for _, part := range strings.Split(s, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	sort.Strings(result)
	return result
}

// isValidGoIdent checks whether the provided string conforms to Go's identifier syntax rules.
// Identifiers must start with a letter, followed by any number of letters, digits, or underscores.
func isValidGoIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if r < 'A' || (r > 'Z' && r < 'a') || r > 'z' {
				return false
			}
		} else {
			if r < '0' || (r > '9' && r < 'A') || (r > 'Z' && r < 'a') || r > 'z' {
				if r != '_' {
					return false
				}
			}
		}
	}
	return true
}
