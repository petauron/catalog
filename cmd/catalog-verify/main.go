// catalog-verify verifies a published repository from an independent trust root.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/petauron/catalog/catalog"
	"golang.org/x/mod/semver"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	f := flag.NewFlagSet("catalog-verify", flag.ContinueOnError)
	origin := f.String("origin", "", "published TUF metadata HTTPS URL")
	directory := f.String("directory", "", "staged repository to verify without network access (instead of origin)")
	distribution := f.Bool("distribution", false, "verify a content-addressed distribution")
	vastoraInstallers := f.Bool("require-vastora-installers", false, "require stable Center and Agent installer records")
	rootPath := f.String("root", "", "independently trusted root JSON")
	channel := f.String("channel", "stable", "expected channel")
	revision := f.Uint64("revision", 0, "exact expected published revision")
	hash := f.String("sha256", "", "expected catalog target SHA256 from protected publication ledger")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 || *rootPath == "" || (*origin == "") == (*directory == "") || *revision == 0 || *hash == "" {
		return errors.New("catalog-verify: exactly one of origin/directory, root, revision and sha256 are required")
	}
	if *vastoraInstallers && (!*distribution || *channel != "stable") {
		return errors.New("catalog-verify: Vastora installers require the stable distribution")
	}
	root, err := os.ReadFile(*rootPath)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if *distribution {
		var result catalog.DistributionVerification
		if *directory != "" {
			result, err = catalog.VerifyDistributionRepository(ctx, *directory, *channel, root)
		} else {
			var fetched catalog.DistributionFetchResult
			fetched, _, err = catalog.FetchDistribution(ctx, *origin, *channel, root, catalog.DistributionFetchState{})
			result = fetched.DistributionVerification
		}
		if err != nil {
			return err
		}
		if uint64(result.Revision) != *revision || result.ChannelSHA256 != *hash {
			return errors.New("catalog-verify: distribution revision or channel hash does not match the approved release")
		}
		blobs, err := result.Index.Blobs()
		if err != nil {
			return err
		}
		output := map[string]any{
			"channel":  result.Index.Channel.Name,
			"revision": result.Revision,
			"sha256":   result.ChannelSHA256,
			"blobs":    blobs,
		}
		if *vastoraInstallers {
			installer, err := verifyVastoraInstallers(result.Index)
			if err != nil {
				return err
			}
			output["centerInstaller"] = installer
		}
		return json.NewEncoder(os.Stdout).Encode(output)
	}
	var result catalog.OfficialFetchResult
	if *directory != "" {
		result, err = catalog.VerifyOfficialRepository(ctx, *directory, *channel, root)
	} else {
		result, err = catalog.FetchOfficial(ctx, *origin, *channel, root, catalog.OfficialFetchState{})
	}
	if err != nil {
		return err
	}
	if result.State.Acceptance.Revision != *revision || result.State.Acceptance.SHA256 != *hash {
		return errors.New("catalog-verify: published revision or target hash does not match the approved release")
	}
	return json.NewEncoder(os.Stdout).Encode(result.State.Acceptance)
}

type centerInstallerPins struct {
	InstallerSHA256 string `json:"installerSha256"`
	BundleSHA256    string `json:"bundleSha256"`
	Image           string `json:"image"`
}

func verifyVastoraInstallers(index catalog.DistributionIndex) (centerInstallerPins, error) {
	var pins centerInstallerPins
	for _, component := range []string{"vastora-center", "vastora-agent"} {
		release, ok := index.CurrentRelease(component)
		if !ok || release.Kind != catalog.DistributionBootstrap || release.Bootstrap == nil ||
			len(release.Platforms) != 2 || !semver.IsValid(release.ID.Version) ||
			semver.Canonical(release.ID.Version) != release.ID.Version ||
			semver.Prerelease(release.ID.Version) != "" {
			return pins, fmt.Errorf("catalog-verify: stable distribution requires a complete %s installer release", component)
		}
		if component == "vastora-center" {
			// The verified records already require both architectures to share
			// exactly the same installer, archive and image.
			pins.Image = release.Bootstrap.Image
			for _, blob := range release.Platforms[0].Blobs {
				switch blob.Role {
				case "install":
					pins.InstallerSHA256 = blob.SHA256
				case "primary":
					pins.BundleSHA256 = blob.SHA256
				}
			}
		}
	}
	return pins, nil
}
