// catalog-import-distribution prepares the first content-addressed source from
// an independently verified historical publication and reviewed product records.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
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
	f := flag.NewFlagSet("catalog-import-distribution", flag.ContinueOnError)
	origin := f.String("origin", "", "historical official TUF HTTPS origin")
	rootFile := f.String("root", "", "independently reviewed root JSON")
	revision := f.Uint64("revision", 0, "reviewed historical revision")
	targetSHA := f.String("sha256", "", "reviewed historical channel SHA-256")
	var products, installers []string
	f.Func("products", "reviewed standalone product source JSON (repeatable)", func(value string) error {
		products = append(products, value)
		return nil
	})
	f.Func("bootstrap", "reviewed Center or Agent release record JSON (repeatable)", func(value string) error {
		installers = append(installers, value)
		return nil
	})
	output := f.String("output", "", "new output directory")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 || *origin == "" || *rootFile == "" || *revision == 0 || *targetSHA == "" || *output == "" {
		return errors.New("catalog-import-distribution: origin, root, revision, sha256 and a new output directory are required")
	}
	root, err := os.ReadFile(*rootFile)
	if err != nil {
		return err
	}
	independent, err := readProductSources(products, installers)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	verified, err := catalog.FetchOfficial(ctx, *origin, "stable", root, catalog.OfficialFetchState{})
	if err != nil {
		return err
	}
	if verified.State.Acceptance.Revision != *revision || verified.State.Acceptance.SHA256 != *targetSHA {
		return errors.New("catalog-import-distribution: verified historical source differs from approval")
	}
	if err := os.Mkdir(*output, 0700); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(*output, "blobs", "sha256"), 0700); err != nil {
		return err
	}
	imported, err := catalog.ImportVerifiedApplications(verified, func(a catalog.Artifact) ([]byte, error) {
		return catalog.DownloadArtifact(ctx, nil, a)
	}, func(blob catalog.DistributionBlob, raw []byte) error {
		key, err := blob.Key()
		if err != nil {
			return err
		}
		return writeStagedBlob(filepath.Join(*output, filepath.FromSlash(key)), raw)
	})
	if err != nil {
		return err
	}
	merged, err := mergeDistributionSources(append([]catalog.DistributionSource{imported}, independent...)...)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return err
	}
	if _, err := catalog.CompileDistribution(raw); err != nil {
		return fmt.Errorf("catalog-import-distribution: validate output source: %w", err)
	}
	return os.WriteFile(filepath.Join(*output, "distribution.json"), append(raw, '\n'), 0600)
}

func readProductSources(products, installers []string) ([]catalog.DistributionSource, error) {
	sources := make([]catalog.DistributionSource, 0, len(products)+1)
	for _, filename := range products {
		raw, err := os.ReadFile(filename)
		if err != nil {
			return nil, err
		}
		source, err := catalog.ParseDistributionSource(raw)
		if err != nil {
			return nil, fmt.Errorf("catalog-import-distribution: read product source %q: %w", filename, err)
		}
		sources = append(sources, source)
	}
	var staged catalog.DistributionSource
	stable := catalog.DistributionChannel{Name: "stable"}
	for _, filename := range installers {
		raw, err := os.ReadFile(filename)
		if err != nil {
			return nil, err
		}
		var identity struct {
			Release catalog.DistributionReleaseID `json:"release"`
		}
		if err := json.Unmarshal(raw, &identity); err != nil {
			return nil, fmt.Errorf("catalog-import-distribution: read bootstrap %q: %w", filename, err)
		}
		ref := catalog.DistributionReleaseRef{Release: identity.Release, SHA256: fmt.Sprintf("%x", sha256.Sum256(raw))}
		release, err := catalog.ParseDistributionRelease(raw, ref)
		if err != nil {
			return nil, fmt.Errorf("catalog-import-distribution: read bootstrap %q: %w", filename, err)
		}
		if release.Kind != catalog.DistributionBootstrap ||
			(release.ID.Component != "vastora-center" && release.ID.Component != "vastora-agent") ||
			strings.ContainsAny(release.ID.Version, "-+") || strings.Count(release.ID.Version, ".") != 2 {
			return nil, fmt.Errorf("catalog-import-distribution: %q is not a stable Vastora bootstrap record", filename)
		}
		stable.Releases = append(stable.Releases, catalog.DistributionReleaseRef{Release: release.ID})
		staged.Releases = append(staged.Releases, release)
	}
	if len(staged.Releases) != 0 {
		staged.Channels = []catalog.DistributionChannel{stable}
		sources = append(sources, staged)
	}
	return sources, nil
}

func mergeDistributionSources(sources ...catalog.DistributionSource) (catalog.DistributionSource, error) {
	result := catalog.DistributionSource{Updaters: make(map[string]json.RawMessage)}
	channels := make(map[string]int)
	for _, source := range sources {
		result.Releases = append(result.Releases, source.Releases...)
		for path, raw := range source.Updaters {
			if _, exists := result.Updaters[path]; exists {
				return catalog.DistributionSource{}, fmt.Errorf("catalog-import-distribution: duplicate updater %q", path)
			}
			result.Updaters[path] = raw
		}
		for _, channel := range source.Channels {
			i, exists := channels[channel.Name]
			if !exists {
				i = len(result.Channels)
				channels[channel.Name] = i
				result.Channels = append(result.Channels, catalog.DistributionChannel{
					Name: channel.Name, Presentation: make(map[string]catalog.DistributionPresentation),
				})
			}
			output := &result.Channels[i]
			output.Releases = append(output.Releases, channel.Releases...)
			for component, presentation := range channel.Presentation {
				if _, exists := output.Presentation[component]; exists {
					return catalog.DistributionSource{}, fmt.Errorf("catalog-import-distribution: duplicate presentation for %q in channel %q", component, channel.Name)
				}
				output.Presentation[component] = presentation
			}
		}
	}
	return result, nil
}

func writeStagedBlob(filename string, raw []byte) error {
	file, err := os.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		saved, readErr := os.ReadFile(filename)
		if readErr != nil {
			return readErr
		}
		if !bytes.Equal(saved, raw) {
			return errors.New("catalog-import-distribution: staged blob bytes differ")
		}
		return nil
	}
	if err != nil {
		return err
	}
	_, err = file.Write(raw)
	return errors.Join(err, file.Close())
}
