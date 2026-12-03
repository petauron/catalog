package catalog

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const SchemaVersionV5 = 5

// DirectoryV5 separates signed presentation from deployment identity. Only
// stable is published initially, with one current release per package.
type DirectoryV5 struct {
	SchemaVersion int         `json:"schemaVersion"`
	GeneratedAt   string      `json:"generatedAt"`
	Packages      []PackageV5 `json:"packages"`
	Releases      []ReleaseV5 `json:"releases"`
	Channels      []ChannelV5 `json:"channels"`
}

type PackageV5 struct {
	ID          string                 `json:"id"`
	Name        LocalizedText          `json:"name"`
	Description LocalizedText          `json:"description"`
	License     string                 `json:"license"`
	Config      []ConfigPresentationV5 `json:"config,omitempty"`
}

type ConfigPresentationV5 struct {
	Key         string         `json:"key"`
	Label       LocalizedText  `json:"label"`
	Description LocalizedText  `json:"description"`
	Options     []ConfigOption `json:"options,omitempty"`
}

type ReleaseV5 struct {
	PackageID       string          `json:"packageId"`
	Version         string          `json:"version"`
	PackageRevision int             `json:"packageRevision"`
	Runtime         *RuntimeSpec    `json:"runtime"`
	Images          []Image         `json:"images,omitempty"`
	Artifacts       []Artifact      `json:"artifacts,omitempty"`
	Services        []Service       `json:"services,omitempty"`
	Homepage        *Homepage       `json:"homepage,omitempty"`
	Config          []ConfigInputV5 `json:"config"`
	HostAccess      bool            `json:"hostAccess,omitempty"`
}

type ConfigInputV5 struct {
	Key      string           `json:"key"`
	Type     string           `json:"type"`
	Required bool             `json:"required"`
	Secret   bool             `json:"secret"`
	Default  *json.RawMessage `json:"default,omitempty"`
}

type ChannelV5 struct {
	Name    string               `json:"name"`
	Entries []ReleaseReferenceV5 `json:"entries"`
}

type ReleaseReferenceV5 struct {
	PackageID        string `json:"packageId"`
	Version          string `json:"version"`
	PackageRevision  int    `json:"packageRevision"`
	DeploymentSHA256 string `json:"deploymentSha256"`
}

// CompileDirectoryV5 is a deterministic projection of reviewed recipe source.
// It produces an unsigned payload for inspection or a TUF publisher.
func CompileDirectoryV5(source Catalog) (DirectoryV5, error) {
	if err := ValidateCatalog(source); err != nil {
		return DirectoryV5{}, err
	}
	directory := DirectoryV5{
		SchemaVersion: SchemaVersionV5,
		GeneratedAt:   source.GeneratedAt.UTC().Format(time.RFC3339Nano),
		Packages:      make([]PackageV5, 0, len(source.Apps)),
		Releases:      make([]ReleaseV5, 0, len(source.Apps)),
	}
	stable := ChannelV5{Name: "stable", Entries: make([]ReleaseReferenceV5, 0, len(source.Apps))}
	for _, app := range source.Apps {
		presentation := PackageV5{
			ID: app.ID, Name: app.Name, Description: app.Description, License: app.License,
			Config: make([]ConfigPresentationV5, 0, len(app.Config)),
		}
		for _, field := range app.Config {
			var options []ConfigOption
			if len(field.Options) > 0 {
				options = append([]ConfigOption(nil), field.Options...)
			}
			presentation.Config = append(presentation.Config, ConfigPresentationV5{
				Key: field.Key, Label: field.Label, Description: field.Description, Options: options,
			})
		}
		canonical, err := CanonicalAppManifest(app)
		if err != nil {
			return DirectoryV5{}, err
		}
		release := deploymentReleaseV5(canonical)
		reference, err := referenceV5(release)
		if err != nil {
			return DirectoryV5{}, err
		}
		directory.Packages = append(directory.Packages, presentation)
		directory.Releases = append(directory.Releases, release)
		stable.Entries = append(stable.Entries, reference)
	}
	directory.Channels = []ChannelV5{stable}
	return directory, nil
}

// ParseDirectoryV5 validates the wire format and resolves stable to the typed
// recipes used by the existing validation and artifact tooling.
func ParseDirectoryV5(payload []byte) ([]AppManifest, error) {
	value, err := parseCatalogV5(payload)
	return value.Apps, err
}

func parseCatalogV5(payload []byte) (Catalog, error) {
	if int64(len(payload)) > MaxEnvelopeBytes {
		return Catalog{}, errors.New("catalog: v5 payload exceeds size limits")
	}
	var directory DirectoryV5
	if err := decodeStrictJSON(payload, &directory); err != nil {
		return Catalog{}, fmt.Errorf("catalog: decode v5 payload: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	var raw map[string]any
	if err := decoder.Decode(&raw); err != nil {
		return Catalog{}, err
	}
	if err := rejectJSONNull("catalog", raw); err != nil {
		return Catalog{}, err
	}
	packages, _ := raw["packages"].([]any)
	for pkgIndex, value := range packages {
		pkg, ok := value.(map[string]any)
		if !ok {
			return Catalog{}, fmt.Errorf("catalog: package %d must be an object", pkgIndex)
		}
		config, _ := pkg["config"].([]any)
		for fieldIndex, fieldValue := range config {
			field, ok := fieldValue.(map[string]any)
			if !ok {
				continue
			}
			if optionsValue, exists := field["options"]; exists {
				options, ok := optionsValue.([]any)
				if !ok || len(options) == 0 {
					return Catalog{}, fmt.Errorf("catalog: options must be a non-empty array for package %d config field %d", pkgIndex, fieldIndex)
				}
			}
		}
	}
	releases, _ := raw["releases"].([]any)
	for index, value := range releases {
		release, ok := value.(map[string]any)
		if !ok {
			return Catalog{}, fmt.Errorf("catalog: release %d must be an object", index)
		}
		if err := validateAppJSONShape(release, index); err != nil {
			return Catalog{}, err
		}
	}
	generatedAt, err := time.Parse(time.RFC3339Nano, directory.GeneratedAt)
	if err != nil || generatedAt.IsZero() || generatedAt.UTC().Format(time.RFC3339Nano) != directory.GeneratedAt {
		return Catalog{}, errors.New("catalog: generatedAt must be canonical RFC3339 UTC")
	}
	apps, err := directory.stableApps()
	if err != nil {
		return Catalog{}, err
	}
	return Catalog{SchemaVersion: SchemaVersionV5, GeneratedAt: generatedAt.UTC(), Apps: apps}, nil
}

func (d DirectoryV5) stableApps() ([]AppManifest, error) {
	if d.SchemaVersion != SchemaVersionV5 {
		return nil, fmt.Errorf("catalog: unsupported directory schema version %d", d.SchemaVersion)
	}
	if d.Packages == nil || d.Releases == nil || len(d.Channels) != 1 || d.Channels[0].Name != "stable" || d.Channels[0].Entries == nil {
		return nil, errors.New("catalog: v5 requires packages, releases and one stable channel")
	}
	entries := d.Channels[0].Entries
	if len(d.Packages) != len(d.Releases) || len(d.Releases) != len(entries) {
		return nil, errors.New("catalog: stable requires one release and one reference per package")
	}
	packages := make(map[string]PackageV5, len(d.Packages))
	for _, p := range d.Packages {
		if _, exists := packages[p.ID]; exists {
			return nil, fmt.Errorf("catalog: duplicate package %q", p.ID)
		}
		packages[p.ID] = p
	}
	releases := make(map[string]ReleaseV5, len(d.Releases))
	for _, release := range d.Releases {
		if _, exists := releases[release.PackageID]; exists {
			return nil, fmt.Errorf("catalog: duplicate release for %q", release.PackageID)
		}
		releases[release.PackageID] = release
	}
	apps := make([]AppManifest, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		p, hasPackage := packages[entry.PackageID]
		release, hasRelease := releases[entry.PackageID]
		if !hasPackage || !hasRelease || seen[entry.PackageID] {
			return nil, fmt.Errorf("catalog: invalid stable reference for %q", entry.PackageID)
		}
		seen[entry.PackageID] = true
		app, err := release.app(p)
		if err != nil {
			return nil, err
		}
		canonical, err := CanonicalAppManifest(app)
		if err != nil {
			return nil, err
		}
		reference, err := referenceV5(deploymentReleaseV5(canonical))
		if err != nil {
			return nil, err
		}
		if reference != entry {
			return nil, fmt.Errorf("catalog: stable deployment reference differs for %q", entry.PackageID)
		}
		apps = append(apps, canonical)
	}
	return apps, nil
}

func deploymentReleaseV5(app AppManifest) ReleaseV5 {
	config := make([]ConfigInputV5, 0, len(app.Config))
	for _, field := range app.Config {
		config = append(config, ConfigInputV5{
			Key: field.Key, Type: field.Type, Required: field.Required, Secret: field.Secret, Default: field.Default,
		})
	}
	return ReleaseV5{
		PackageID: app.ID, Version: app.Version, PackageRevision: app.PackageRevision, Runtime: app.Runtime,
		Images: app.Images, Artifacts: app.Artifacts, Services: app.Services, Homepage: app.Homepage,
		Config: config, HostAccess: app.HostAccess,
	}
}

func (release ReleaseV5) app(p PackageV5) (AppManifest, error) {
	if release.Config == nil || len(release.Config) != len(p.Config) {
		return AppManifest{}, fmt.Errorf("catalog: configuration presentation differs for %q", p.ID)
	}
	presentation := make(map[string]ConfigPresentationV5, len(p.Config))
	for _, field := range p.Config {
		if _, exists := presentation[field.Key]; exists {
			return AppManifest{}, fmt.Errorf("catalog: duplicate presentation for %q in %q", field.Key, p.ID)
		}
		presentation[field.Key] = field
	}
	config := make([]ConfigField, 0, len(release.Config))
	for _, input := range release.Config {
		field, exists := presentation[input.Key]
		if !exists {
			return AppManifest{}, fmt.Errorf("catalog: missing presentation for %q in %q", input.Key, p.ID)
		}
		config = append(config, ConfigField{
			Key: input.Key, Type: input.Type, Required: input.Required, Secret: input.Secret, Default: input.Default,
			Label: field.Label, Description: field.Description, Options: field.Options,
		})
	}
	return AppManifest{
		ID: p.ID, Name: p.Name, Description: p.Description, License: p.License,
		Version: release.Version, PackageRevision: release.PackageRevision, Runtime: release.Runtime,
		Images: release.Images, Artifacts: release.Artifacts, Services: release.Services, Homepage: release.Homepage,
		Config: config, HostAccess: release.HostAccess,
	}, nil
}

func referenceV5(release ReleaseV5) (ReleaseReferenceV5, error) {
	raw, err := json.Marshal(release)
	if err != nil {
		return ReleaseReferenceV5{}, err
	}
	digest := sha256.Sum256(raw)
	return ReleaseReferenceV5{
		PackageID: release.PackageID, Version: release.Version, PackageRevision: release.PackageRevision,
		DeploymentSHA256: hex.EncodeToString(digest[:]),
	}, nil
}

// DeploymentSHA256V5 derives the identity of an app's deployment fields.
// The recipe may come from a v4 or v5 official directory.
func DeploymentSHA256V5(app AppManifest) (string, error) {
	return DeploymentIdentitySHA256(app)
}

// DeploymentIdentitySHA256 preserves the established installation identity
// across directory formats and excludes presentation-only changes.
func DeploymentIdentitySHA256(app AppManifest) (string, error) {
	canonical, err := CanonicalAppManifest(app)
	if err != nil {
		return "", err
	}
	reference, err := referenceV5(deploymentReleaseV5(canonical))
	return reference.DeploymentSHA256, err
}
