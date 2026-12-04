// catalog-check validates reviewed catalog contracts and trust roots.
// It has no signing keys, registry credentials, or publication write capability.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/petauron/catalog/catalog"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	f := flag.NewFlagSet("catalog-check", flag.ContinueOnError)
	input := f.String("catalog", "", "reviewed schema 4 catalog JSON")
	distribution := f.String("distribution-source", "", "reviewed distribution source JSON")
	rootDirectory := f.String("root-directory", "", "reviewed public root chain directory (1.root.json onward)")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return errors.New("catalog-check: unexpected arguments")
	}
	supplied := map[string]bool{}
	f.Visit(func(option *flag.Flag) {
		supplied[option.Name] = true
	})
	for _, item := range []struct {
		name  string
		value string
	}{
		{"catalog", *input},
		{"distribution-source", *distribution},
		{"root-directory", *rootDirectory},
	} {
		if supplied[item.name] && strings.TrimSpace(item.value) == "" {
			return fmt.Errorf("catalog-check: --%s requires a non-empty path", item.name)
		}
	}
	if supplied["distribution-source"] && supplied["catalog"] {
		return errors.New("catalog-check: --distribution-source and --catalog cannot be combined")
	}
	if !supplied["distribution-source"] && !supplied["catalog"] && !supplied["root-directory"] {
		return errors.New("catalog-check: at least one of --distribution-source, --catalog, or --root-directory is required")
	}
	if supplied["root-directory"] {
		if err := catalog.ValidateOfficialRootDirectory(*rootDirectory, time.Now().UTC()); err != nil {
			return err
		}
	}
	if supplied["distribution-source"] {
		raw, err := os.ReadFile(*distribution)
		if err != nil {
			return err
		}
		_, err = catalog.CompileDistribution(raw)
		return err
	}
	if supplied["catalog"] {
		raw, err := os.ReadFile(*input)
		if err != nil {
			return err
		}
		_, err = catalog.ParseCatalog(raw)
		return err
	}
	return nil
}
