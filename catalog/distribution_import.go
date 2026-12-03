package catalog

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"

	"golang.org/x/mod/semver"
)

// ImportVerifiedApplications is a one-time authoring operation for moving
// already verified applications into the distribution. It keeps ordinary
// publication and consumption independent of the historical target format.
func ImportVerifiedApplications(verified OfficialFetchResult, load func(Artifact) ([]byte, error), emit func(DistributionBlob, []byte) error) (DistributionSource, error) {
	if verified.State.Acceptance.Revision == 0 || len(verified.Catalog.Apps) == 0 || load == nil || emit == nil {
		return DistributionSource{}, errors.New("distribution: verified cutover source and blob transport are required")
	}
	importer := distributionImporter{
		load: load, emit: emit,
		dependencies: make(map[DistributionReleaseID]DistributionRelease),
		uiMembers:    make(map[DistributionReleaseID]map[string][]DistributionMember),
	}
	channel := DistributionChannel{Name: "stable", Presentation: make(map[string]DistributionPresentation)}
	var releases []DistributionRelease
	for _, app := range verified.Catalog.Apps {
		release, presentation, err := importer.application(app, verified.UIBundles)
		if err != nil {
			return DistributionSource{}, fmt.Errorf("distribution: import %q: %w", app.ID, err)
		}
		releases = append(releases, release)
		channel.Releases = append(channel.Releases, DistributionReleaseRef{Release: release.ID})
		channel.Presentation[app.ID] = presentation
	}
	for i := range releases {
		if releases[i].ID.Component != "glivela" {
			continue
		}
		ui, err := importer.glivelaUI(releases[i].ID)
		if err != nil {
			return DistributionSource{}, err
		}
		releases[i].UI = ui
	}
	var deps []DistributionRelease
	for _, release := range importer.dependencies {
		sort.Slice(release.Platforms, func(a, b int) bool {
			return release.Platforms[a].Architecture < release.Platforms[b].Architecture
		})
		deps = append(deps, release)
	}
	sort.Slice(deps, func(a, b int) bool {
		if deps[a].ID.Component != deps[b].ID.Component {
			return deps[a].ID.Component < deps[b].ID.Component
		}
		return compareDistributionVersions(deps[a].ID, deps[b].ID) < 0
	})
	return DistributionSource{Channels: []DistributionChannel{channel}, Releases: append(releases, deps...)}, nil
}

type distributionImporter struct {
	load         func(Artifact) ([]byte, error)
	emit         func(DistributionBlob, []byte) error
	dependencies map[DistributionReleaseID]DistributionRelease
	uiMembers    map[DistributionReleaseID]map[string][]DistributionMember
}

func (b *distributionImporter) application(app AppManifest, uiBundles map[string][]byte) (DistributionRelease, DistributionPresentation, error) {
	var release DistributionRelease
	var view DistributionPresentation
	if err := ValidateApp(app); err != nil {
		return release, view, err
	}
	if app.PackageRevision < 1 || uint64(app.PackageRevision) >= uint64(^uint32(0)) {
		return release, view, errors.New("invalid application package revision")
	}
	release.ID = DistributionReleaseID{Component: app.ID, Version: "v" + app.Version, Revision: uint32(app.PackageRevision)}
	runtime := *app.Runtime
	release.Deployment = &DistributionDeployment{
		Runtime: &runtime, Services: app.Services, Homepage: app.Homepage, HostAccess: app.HostAccess,
		Settings: make([]DistributionSetting, 0, len(app.Config)),
	}
	view = DistributionPresentation{
		Name: app.Name, Description: app.Description, License: app.License,
		Settings: make(map[string]DistributionSettingText, len(app.Config)),
	}
	for _, field := range app.Config {
		release.Deployment.Settings = append(release.Deployment.Settings, DistributionSetting{
			Key: field.Key, Type: field.Type, Required: field.Required, Secret: field.Secret, Default: field.Default,
		})
		var options []ConfigOption
		if len(field.Options) > 0 {
			options = append([]ConfigOption(nil), field.Options...)
		}
		view.Settings[field.Key] = DistributionSettingText{Label: field.Label, Description: field.Description, Options: options}
	}
	switch {
	case runtime.Kind == "docker" && runtime.Version == 1:
		release.Kind, release.Images = DistributionContainer, app.Images
	case runtime.Kind == "native" && runtime.Version == NativePackageVersion:
		release.Kind = DistributionApplication
		release.ID.Revision++
		runtime.RequiredCapabilities = append(append([]string(nil), runtime.RequiredCapabilities...), VastPackageCapability)
		if err := b.native(&release, app.Artifacts, runtime.NativeServices.Package, uiBundles); err != nil {
			return release, view, err
		}
	default:
		return release, view, errors.New("cutover requires the native package or container executor")
	}
	return release, view, nil
}

func (b *distributionImporter) native(release *DistributionRelease, artifacts []Artifact, recipe *NativePackage, uiBundles map[string][]byte) error {
	for _, main := range artifacts {
		if main.Name != recipe.Artifact {
			continue
		}
		source, err := b.load(main)
		if err != nil {
			return err
		}
		var packed bytes.Buffer
		if err := PackageVast(&packed, release.ID, main.Architecture, main.SHA256, source); err != nil {
			return err
		}
		name := fmt.Sprintf("%s-%s-linux-%s.vast", release.ID.Component, release.ID.Version, main.Architecture)
		blob, err := b.blob(name, packed.Bytes())
		if err != nil {
			return err
		}
		platform := DistributionPlatform{OS: "linux", Architecture: main.Architecture, Blobs: []DistributionBlob{blob}}
		for _, dependency := range recipe.Dependencies {
			artifact, ok := distributionArtifact(artifacts, dependency.Artifact, main.Architecture)
			if !ok {
				return errors.New("native dependency artifact is missing")
			}
			id := DistributionReleaseID{Component: dependency.Artifact, Version: "v" + dependency.Version}
			if err := b.dependency(id, artifact); err != nil {
				return err
			}
			platform.Dependencies = append(platform.Dependencies, DistributionReleaseRef{Release: id})
		}
		if release.ID.Component == "glivela-agent" {
			members, err := glivelaDistributionMembers(release.ID.Version, main, source, uiBundles)
			if err != nil {
				return err
			}
			if b.uiMembers[release.ID] == nil {
				b.uiMembers[release.ID] = make(map[string][]DistributionMember)
			}
			b.uiMembers[release.ID][main.Architecture] = members
		}
		release.Platforms = append(release.Platforms, platform)
	}
	sort.Slice(release.Platforms, func(a, b int) bool {
		return release.Platforms[a].Architecture < release.Platforms[b].Architecture
	})
	return nil
}

func distributionArtifact(artifacts []Artifact, name, arch string) (Artifact, bool) {
	for _, artifact := range artifacts {
		if artifact.Name == name && artifact.Architecture == arch {
			return artifact, true
		}
	}
	return Artifact{}, false
}

func (b *distributionImporter) dependency(id DistributionReleaseID, artifact Artifact) error {
	if _, err := id.Target(); err != nil {
		return err
	}
	release := b.dependencies[id]
	if release.ID == (DistributionReleaseID{}) {
		release.ID, release.Kind = id, DistributionFiles
		if id.Component == "caddy" {
			release.Kind = DistributionService
		}
	}
	if existing := release.platform("linux", artifact.Architecture); existing != nil {
		if existing.Blobs[0].SHA256 != artifact.SHA256 {
			return errors.New("one dependency release and platform references different bytes")
		}
		return nil
	}
	raw, err := b.load(artifact)
	if err != nil {
		return err
	}
	if distributionSHA256(raw) != artifact.SHA256 {
		return errors.New("dependency source digest mismatch")
	}
	blob, err := b.blob(fmt.Sprintf("%s-%s-linux-%s.tar.gz", id.Component, id.Version, artifact.Architecture), raw)
	if err != nil {
		return err
	}
	release.Platforms = append(release.Platforms, DistributionPlatform{OS: "linux", Architecture: artifact.Architecture, Blobs: []DistributionBlob{blob}})
	b.dependencies[id] = release
	return nil
}

func (b *distributionImporter) blob(name string, raw []byte) (DistributionBlob, error) {
	blob := DistributionBlob{Name: name, Role: "primary", SHA256: distributionSHA256(raw), Size: int64(len(raw))}
	if _, err := blob.Key(); err != nil {
		return DistributionBlob{}, err
	}
	return blob, b.emit(blob, raw)
}

func glivelaDistributionMembers(version string, artifact Artifact, source []byte, bundles map[string][]byte) ([]DistributionMember, error) {
	name, err := OfficialUITargetName("glivela", strings.TrimPrefix(version, "v"))
	if err != nil {
		return nil, err
	}
	files, err := readNativePackageArtifact(artifact, func(Artifact) ([]byte, error) { return source, nil })
	if err != nil {
		return nil, err
	}
	var result []DistributionMember
	for _, suffix := range []string{".js", ".css"} {
		bundle := bundles[strings.TrimSuffix(name, ".js")+suffix]
		if len(bundle) == 0 {
			return nil, errors.New("verified Glivela UI target is missing")
		}
		var member string
		for filename, file := range files {
			if !file.Executable && path.Ext(filename) == suffix && bytes.Equal(file.Data, bundle) {
				if member != "" {
					return nil, errors.New("verified UI target appears in multiple package members")
				}
				member = filename
			}
		}
		if member == "" {
			return nil, errors.New("verified Glivela UI target is absent from the native package")
		}
		result = append(result, DistributionMember{Path: member, SHA256: distributionSHA256(bundle)})
	}
	return result, nil
}

func (b *distributionImporter) glivelaUI(controller DistributionReleaseID) (*DistributionUI, error) {
	for id, platforms := range b.uiMembers {
		if id.Version == controller.Version && len(platforms["amd64"]) != 0 {
			return &DistributionUI{
				Archive: DistributionReleaseRef{Release: id}, OS: "linux", Architecture: "amd64", Members: platforms["amd64"],
			}, nil
		}
	}
	return nil, errors.New("matching Glivela native package with verified UI is missing")
}

func compareDistributionVersions(left, right DistributionReleaseID) int {
	if order := semver.Compare(left.Version, right.Version); order != 0 {
		return order
	}
	if order := strings.Compare(left.Version, right.Version); order != 0 {
		return order
	}
	switch {
	case left.Revision > right.Revision:
		return 1
	case left.Revision < right.Revision:
		return -1
	default:
		return 0
	}
}
