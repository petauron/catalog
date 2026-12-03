// catalog-check validates reviewed catalog contracts and public release assets.
// It has no signing keys, registry credentials, or publication write capability.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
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
	input := f.String("catalog", "catalog/catalog.json", "reviewed catalog")
	distribution := f.String("distribution-source", "", "reviewed distribution source JSON")
	rootDirectory := f.String("root-directory", "", "optional reviewed public root chain directory (1.root.json onward)")
	customPath := f.String("target-custom", "", "optional reviewed TUF target custom metadata")
	artifacts := f.Bool("artifacts", false, "download and verify public native assets and OCI manifests for both supported platforms")
	schema := f.Int("schema", catalog.SchemaVersion, "catalog payload schema to check (4 or 5)")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return errors.New("catalog-check: unexpected arguments")
	}
	if *rootDirectory != "" {
		if err := catalog.ValidateOfficialRootDirectory(*rootDirectory, time.Now().UTC()); err != nil {
			return err
		}
	}
	if *distribution != "" {
		combined := false
		f.Visit(func(option *flag.Flag) {
			if option.Name != "distribution-source" && option.Name != "root-directory" {
				combined = true
			}
		})
		if combined {
			return errors.New("catalog-check: distribution-source requires its own input mode")
		}
		raw, err := os.ReadFile(*distribution)
		if err != nil {
			return err
		}
		_, err = catalog.CompileDistribution(raw)
		return err
	}
	raw, err := os.ReadFile(*input)
	if err != nil {
		return err
	}
	var apps []catalog.AppManifest
	switch *schema {
	case catalog.SchemaVersion:
		value, err := catalog.ParseCatalog(raw)
		if err != nil {
			return err
		}
		apps = value.Apps
	case catalog.SchemaVersionV5:
		apps, err = catalog.ParseDirectoryV5(raw)
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("catalog-check: unsupported schema version %d", *schema)
	}
	if *customPath != "" {
		custom, err := os.ReadFile(*customPath)
		if err != nil {
			return err
		}
		customValue, err := catalog.ParseTargetCustom(custom)
		if err != nil {
			return err
		}
		if err := catalog.ValidateTargetCustomForApps(customValue, apps); err != nil {
			return err
		}
	}
	if !*artifacts {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	artifactClient := artifactHTTPClient()
	for _, app := range apps {
		for _, artifact := range app.Artifacts {
			if r := app.Runtime; r.Kind == "native" && r.Version == catalog.NativePackageVersion && artifact.Name != r.NativeServices.Package.Artifact {
				continue // The main package check validates all dependencies for this platform.
			}
			if err := catalog.VerifyNativeArtifactWithClient(ctx, artifactClient, app, artifact); err != nil {
				return fmt.Errorf("catalog-check: %s %s artifact failed verification: %w", app.ID, artifact.Architecture, err)
			}
		}
		for _, image := range app.Images {
			if err := verifyImage(ctx, image.Reference); err != nil {
				return fmt.Errorf("catalog-check: %s image failed verification: %w", app.ID, err)
			}
		}
	}
	fmt.Println("Catalog contracts, native digests/platforms, and pinned OCI platforms verified.")
	return nil
}

func verifyImage(ctx context.Context, reference string) error {
	ref, err := name.NewDigest(reference)
	if err != nil {
		return err
	}
	// Explicit anonymous access: do not read the developer/runner's Docker auth.
	options := []remote.Option{remote.WithContext(ctx), remote.WithAuth(authn.Anonymous)}
	descriptor, err := remote.Get(ref, options...)
	if err != nil {
		return err
	}
	hash, _, err := v1.SHA256(bytes.NewReader(descriptor.Manifest))
	if err != nil || hash.String() != ref.DigestStr() {
		return errors.New("pinned OCI manifest digest mismatch")
	}
	for _, architecture := range []string{"amd64", "arm64"} {
		image, err := remote.Image(ref, append(options, remote.WithPlatform(v1.Platform{OS: "linux", Architecture: architecture}))...)
		if err != nil {
			return err
		}
		manifest, err := image.Manifest()
		if err != nil {
			return err
		}
		if manifest.Config.Size <= 0 || manifest.Config.Size > catalog.MaxEnvelopeBytes {
			return errors.New("OCI image configuration exceeds size limits")
		}
		config, err := image.ConfigFile()
		if err != nil {
			return err
		}
		if config.OS != "linux" || config.Architecture != architecture {
			return errors.New("OCI image platform mismatch")
		}
	}
	return nil
}

type githubAPITokenTransport struct {
	base  http.RoundTripper
	token string
}

func (t githubAPITokenTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	cloned := request.Clone(request.Context())
	if cloned.URL != nil && t.token != "" && cloned.URL.Scheme == "https" && cloned.URL.User == nil && strings.EqualFold(cloned.URL.Host, "api.github.com") {
		if cloned.Header == nil {
			cloned.Header = make(http.Header)
		}
		cloned.Header.Set("Authorization", "Bearer "+t.token)
	} else {
		cloned.Header.Del("Authorization")
	}
	return base.RoundTrip(cloned)
}

func artifactHTTPClient() *http.Client {
	token := strings.TrimSpace(os.Getenv("GH_TOKEN"))
	if token == "" {
		token = strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
	}
	if token == "" || strings.IndexFunc(token, func(r rune) bool { return r <= 0x20 || r >= 0x7f }) >= 0 {
		return nil
	}
	return &http.Client{Transport: githubAPITokenTransport{base: http.DefaultTransport, token: token}}
}
