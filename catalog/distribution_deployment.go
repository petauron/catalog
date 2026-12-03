package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// DistributionPresentation lives in the signed channel so changing user-facing
// copy cannot change an immutable deployment release.
type DistributionPresentation struct {
	Name        LocalizedText                      `json:"name"`
	Description LocalizedText                      `json:"description"`
	License     string                             `json:"license"`
	Settings    map[string]DistributionSettingText `json:"settings,omitempty"`
}

type DistributionSettingText struct {
	Label       LocalizedText  `json:"label"`
	Description LocalizedText  `json:"description"`
	Options     []ConfigOption `json:"options,omitempty"`
}

type DistributionDeployment struct {
	Runtime    *RuntimeSpec          `json:"runtime"`
	Services   []Service             `json:"services,omitempty"`
	Homepage   *Homepage             `json:"homepage,omitempty"`
	Settings   []DistributionSetting `json:"settings"`
	HostAccess bool                  `json:"hostAccess,omitempty"`
}

type DistributionSetting struct {
	Key      string           `json:"key"`
	Type     string           `json:"type"`
	Required bool             `json:"required"`
	Secret   bool             `json:"secret"`
	Default  *json.RawMessage `json:"default,omitempty"`
}

// Applications projects signed distribution releases onto the existing typed
// runtime API. No historical catalog envelope is read or generated.
func (i DistributionIndex) Applications(origin string) ([]AppManifest, error) {
	base, err := url.Parse(origin)
	if err != nil || base.Scheme != "https" || base.Host == "" || base.User != nil || strings.ContainsAny(origin, "?#") {
		return nil, errors.New("distribution: invalid blob origin")
	}
	var applications []AppManifest
	for _, ref := range i.Channel.Releases {
		release, ok := i.Releases[ref.Release]
		if !ok {
			return nil, errors.New("distribution: missing current release")
		}
		if release.Kind != DistributionApplication && release.Kind != DistributionContainer {
			continue
		}
		presentation, ok := i.Channel.Presentation[release.ID.Component]
		if !ok {
			return nil, fmt.Errorf("distribution: no presentation for %q", release.ID.Component)
		}
		app, err := i.application(release, presentation, base)
		if err != nil {
			return nil, fmt.Errorf("distribution: %s: %w", release.ID.Component, err)
		}
		applications = append(applications, app)
	}
	return applications, nil
}

func (i DistributionIndex) application(r DistributionRelease, view DistributionPresentation, base *url.URL) (AppManifest, error) {
	var app AppManifest
	deploy := r.Deployment
	if deploy == nil || deploy.Runtime == nil || deploy.Settings == nil ||
		!knownRuntimeVersion(deploy.Runtime.Kind, deploy.Runtime.Version) {
		return app, errors.New("deployment requires a supported typed runtime and an explicit settings list")
	}
	app = AppManifest{
		ID: r.ID.Component, Version: strings.TrimPrefix(r.ID.Version, "v"), PackageRevision: int(r.ID.Revision),
		Runtime: deploy.Runtime, Services: deploy.Services, Homepage: deploy.Homepage, HostAccess: deploy.HostAccess,
		Name: view.Name, Description: view.Description, License: view.License, Images: r.Images,
		Config: make([]ConfigField, 0, len(deploy.Settings)),
	}
	if len(view.Settings) != len(deploy.Settings) {
		return AppManifest{}, errors.New("settings presentation does not match the deployment recipe")
	}
	for _, input := range deploy.Settings {
		text, exists := view.Settings[input.Key]
		if !exists {
			return AppManifest{}, errors.New("settings presentation is missing")
		}
		if text.Options != nil && len(text.Options) == 0 {
			return AppManifest{}, errors.New("settings presentation options cannot be empty")
		}
		var options []ConfigOption
		if len(text.Options) > 0 {
			options = append([]ConfigOption(nil), text.Options...)
		}
		app.Config = append(app.Config, ConfigField{
			Key: input.Key, Type: input.Type, Required: input.Required, Secret: input.Secret, Default: input.Default,
			Label: text.Label, Description: text.Description, Options: options,
		})
	}
	switch r.Kind {
	case DistributionApplication:
		if app.Runtime.Kind != "native" || app.Runtime.Version != NativePackageVersion ||
			app.Runtime.NativeServices == nil || app.Runtime.NativeServices.Package == nil ||
			!slices.Contains(app.Runtime.RequiredCapabilities, VastPackageCapability) {
			return AppManifest{}, errors.New("native application requires an executor that supports .vast packages")
		}
		artifacts, err := i.nativeArtifacts(r, app.Runtime.NativeServices.Package, base)
		if err != nil {
			return AppManifest{}, err
		}
		app.Artifacts = artifacts
	case DistributionContainer:
		if app.Runtime.Kind != "docker" {
			return AppManifest{}, errors.New("container release requires the container executor")
		}
	}
	if err := ValidateApp(app); err != nil {
		return AppManifest{}, err
	}
	return app, nil
}

func (i DistributionIndex) nativeArtifacts(r DistributionRelease, recipe *NativePackage, base *url.URL) ([]Artifact, error) {
	expected := make(map[string]string, len(recipe.Dependencies))
	for _, dependency := range recipe.Dependencies {
		expected[dependency.Artifact] = dependency.Version
	}
	var artifacts []Artifact
	for _, p := range r.Platforms {
		if len(p.Blobs) != 1 || len(p.Dependencies) != len(expected) {
			return nil, errors.New("platform artifacts do not match the native recipe")
		}
		blob := p.Blobs[0]
		artifacts = append(artifacts, distributionNativeArtifact(recipe.Artifact, p, blob, base))
		for _, ref := range p.Dependencies {
			id := ref.Release
			if expected[id.Component] != strings.TrimPrefix(id.Version, "v") {
				return nil, errors.New("dependency release does not match the native recipe")
			}
			release, exists := i.Releases[id]
			if !exists {
				return nil, errors.New("verified dependency release is missing")
			}
			target := release.platform(p.OS, p.Architecture)
			if target == nil || len(target.Blobs) != 1 {
				return nil, errors.New("verified dependency platform is missing")
			}
			artifacts = append(artifacts, distributionNativeArtifact(id.Component, p, target.Blobs[0], base))
		}
	}
	return artifacts, nil
}

func distributionNativeArtifact(name string, target DistributionPlatform, blob DistributionBlob, origin *url.URL) Artifact {
	return Artifact{
		Name: name, OperatingSystem: target.OS, Architecture: target.Architecture,
		URL: origin.JoinPath("blobs", "sha256", blob.SHA256).String(), SHA256: blob.SHA256, Format: "tar.gz",
	}
}
