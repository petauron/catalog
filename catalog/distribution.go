package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/mod/semver"
)

const (
	DistributionApplication = "application"
	DistributionFiles       = "files"
	DistributionService     = "service"
	DistributionDesktop     = "desktop"
	DistributionBootstrap   = "bootstrap"
	DistributionContainer   = "container"
)

var distributionBaseName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,159}$`)
var distributionCommit = regexp.MustCompile(`^[a-f0-9]{40}$`)

// DistributionReleaseID identifies a release independently of its channel.
// Revision distinguishes packaging changes within the same upstream version.
type DistributionReleaseID struct {
	Component string `json:"component"`
	Version   string `json:"version"`
	Revision  uint32 `json:"revision,omitempty"`
}

func (id DistributionReleaseID) Target() (string, error) {
	if !identifierPattern.MatchString(id.Component) || !distributionBaseName.MatchString(id.Version) ||
		!semver.IsValid(id.Version) || id.Version == semver.Major(id.Version) {
		return "", errors.New("distribution: invalid release identity")
	}
	// Preserve the upstream spelling, including two-part versions such as
	// iperf3 v3.22 and any SemVer build metadata.
	return path.Join("releases", id.Component, id.versionName()+".json"), nil
}

func (id DistributionReleaseID) versionName() string {
	if id.Revision == 0 {
		return id.Version
	}
	return fmt.Sprintf("%s_r%d", id.Version, id.Revision)
}

type DistributionReleaseRef struct {
	Release DistributionReleaseID `json:"release"`
	SHA256  string                `json:"sha256"`
}

type DistributionChannel struct {
	Name         string                              `json:"name"`
	Releases     []DistributionReleaseRef            `json:"releases"`
	Presentation map[string]DistributionPresentation `json:"presentation,omitempty"`
}

func DistributionChannelTarget(name string) (string, error) {
	if !identifierPattern.MatchString(name) {
		return "", errors.New("distribution: invalid channel")
	}
	return path.Join("channels", name+".json"), nil
}

// DistributionBlob describes immutable bytes. Download names are independent
// of the storage key and are never interpreted as host paths.
type DistributionBlob struct {
	Name         string `json:"name"`
	Role         string `json:"role"`
	SHA256       string `json:"sha256"`
	Size         int64  `json:"size"`
	BinarySHA256 string `json:"binarySha256,omitempty"`
}

func (b DistributionBlob) Key() (string, error) {
	if !validDistributionSHA256(b.SHA256) || b.Size <= 0 || b.Size > maxPortableInteger || !distributionBaseName.MatchString(b.Name) {
		return "", errors.New("distribution: invalid blob")
	}
	return "blobs/sha256/" + b.SHA256, nil
}

type DistributionPlatform struct {
	OS           string                   `json:"os"`
	Architecture string                   `json:"architecture"`
	Blobs        []DistributionBlob       `json:"blobs"`
	Dependencies []DistributionReleaseRef `json:"dependencies,omitempty"`
}

type DistributionMember struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// DistributionUI identifies exact files to serve from a verified native
// archive. A container release can reference its matching application archive.
type DistributionUI struct {
	Archive      DistributionReleaseRef `json:"archive"`
	OS           string                 `json:"os"`
	Architecture string                 `json:"architecture"`
	Members      []DistributionMember   `json:"members"`
}

type DistributionRelease struct {
	ID         DistributionReleaseID      `json:"release"`
	Kind       string                     `json:"kind"`
	Platforms  []DistributionPlatform     `json:"platforms,omitempty"`
	Images     []Image                    `json:"images,omitempty"`
	Deployment *DistributionDeployment    `json:"deployment,omitempty"`
	UI         *DistributionUI            `json:"ui,omitempty"`
	Updater    *DistributionTarget        `json:"updater,omitempty"`
	Bootstrap  *DistributionBootstrapInfo `json:"bootstrap,omitempty"`
}

type DistributionBootstrapInfo struct {
	SourceCommit string `json:"sourceCommit"`
	Image        string `json:"image,omitempty"`
}

type DistributionTarget struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

func ParseDistributionChannel(raw []byte, expectedName string) (DistributionChannel, error) {
	var channel DistributionChannel
	if err := decodeDistributionTarget(raw, &channel); err != nil {
		return channel, err
	}
	if _, err := DistributionChannelTarget(expectedName); err != nil {
		return channel, err
	}
	if channel.Name != expectedName || len(channel.Releases) == 0 || len(channel.Releases) > 1024 {
		return channel, errors.New("distribution: invalid channel releases")
	}
	seen := make(map[string]bool, len(channel.Releases))
	for _, ref := range channel.Releases {
		if !ref.valid() || seen[ref.Release.Component] {
			return channel, errors.New("distribution: invalid or duplicate channel release")
		}
		seen[ref.Release.Component] = true
	}
	for component := range channel.Presentation {
		if !seen[component] {
			return channel, errors.New("distribution: presentation refers to an unlisted component")
		}
	}
	return channel, nil
}

// ParseDistributionRelease verifies the channel or dependency's exact target
// digest and identity. The caller obtains the reference from verified TUF data.
func ParseDistributionRelease(raw []byte, ref DistributionReleaseRef) (DistributionRelease, error) {
	var release DistributionRelease
	if !ref.valid() || distributionSHA256(raw) != ref.SHA256 {
		return release, errors.New("distribution: release target digest mismatch")
	}
	if err := decodeDistributionTarget(raw, &release); err != nil {
		return release, err
	}
	if release.ID != ref.Release {
		return release, errors.New("distribution: release target identity mismatch")
	}
	isApp := release.Kind == DistributionApplication || release.Kind == DistributionContainer
	if isApp != (release.Deployment != nil) || isApp && release.ID.Revision == 0 {
		return release, errors.New("distribution: managed releases require a deployment recipe and package revision")
	}
	switch release.Kind {
	case DistributionContainer:
		if len(release.Platforms) != 0 || len(release.Images) == 0 || release.Updater != nil {
			return release, errors.New("distribution: invalid container release")
		}
		seen := make(map[string]bool, len(release.Images))
		for _, image := range release.Images {
			if seen[image.Name] || !identifierPattern.MatchString(image.Name) ||
				!ociReferencePattern.MatchString(image.Reference) || !digestPattern.MatchString(image.Reference) {
				return release, errors.New("distribution: invalid digest-pinned image")
			}
			seen[image.Name] = true
		}
	case DistributionApplication, DistributionFiles, DistributionService, DistributionDesktop, DistributionBootstrap:
		if len(release.Images) != 0 || len(release.Platforms) == 0 || len(release.Platforms) > 6 {
			return release, errors.New("distribution: invalid release platforms")
		}
		seen := make(map[string]bool, len(release.Platforms))
		for _, target := range release.Platforms {
			key := target.OS + "/" + target.Architecture
			if seen[key] {
				return release, errors.New("distribution: duplicate release platform")
			}
			seen[key] = true
			if err := target.validate(release.Kind); err != nil {
				return release, err
			}
		}
	default:
		return release, errors.New("distribution: unknown release kind")
	}
	if release.Updater != nil {
		expected := path.Join("updates", release.ID.Component, release.ID.versionName()+".tauri.json")
		if release.Kind != DistributionDesktop || release.Updater.Path != expected || !validDistributionSHA256(release.Updater.SHA256) {
			return release, errors.New("distribution: invalid desktop updater target")
		}
	}
	if release.Kind == DistributionBootstrap {
		if err := release.validateBootstrap(); err != nil {
			return release, err
		}
	} else if release.Bootstrap != nil {
		return release, errors.New("distribution: bootstrap information requires an installer release")
	}
	if release.UI != nil {
		ui := release.UI
		if release.Kind != DistributionContainer || !ui.Archive.valid() ||
			ui.Archive.Release == release.ID || ui.OS != "linux" || !validDistributionArchitecture(ui.Architecture) ||
			len(ui.Members) == 0 || len(ui.Members) > 128 {
			return release, errors.New("distribution: invalid packaged UI source")
		}
		seen := make(map[string]bool, len(ui.Members))
		for _, member := range ui.Members {
			if !safeNativePackagePath(member.Path) || !validDistributionSHA256(member.SHA256) || seen[member.Path] {
				return release, errors.New("distribution: invalid packaged UI member")
			}
			seen[member.Path] = true
		}
	}
	return release, nil
}

func (p DistributionPlatform) validate(kind string) error {
	if !validDistributionArchitecture(p.Architecture) ||
		p.OS != "linux" && (kind != DistributionDesktop || p.OS != "darwin" && p.OS != "windows") ||
		len(p.Blobs) == 0 || len(p.Blobs) > 8 || len(p.Dependencies) > 16 {
		return errors.New("distribution: invalid platform artifacts")
	}
	switch kind {
	case DistributionApplication, DistributionFiles, DistributionService:
		if len(p.Blobs) != 1 || p.Blobs[0].Role != "primary" {
			return errors.New("distribution: platform requires exactly one primary package")
		}
		suffix := ".tar.gz"
		if kind == DistributionApplication {
			suffix = ".vast"
		}
		if !strings.HasSuffix(p.Blobs[0].Name, suffix) {
			return errors.New("distribution: invalid primary package format")
		}
	default:
		if len(p.Dependencies) != 0 {
			return errors.New("distribution: only managed packages may declare dependencies")
		}
	}
	seenRoles := make(map[string]bool, len(p.Blobs))
	for _, blob := range p.Blobs {
		if _, err := blob.Key(); err != nil {
			return err
		}
		if blob.BinarySHA256 != "" && (kind != DistributionBootstrap || blob.Role != "primary" || !validDistributionSHA256(blob.BinarySHA256)) {
			return errors.New("distribution: invalid packaged binary digest")
		}
		switch blob.Role {
		case "primary", "install", "download", "update":
		default:
			return errors.New("distribution: unknown blob role")
		}
		if seenRoles[blob.Role] {
			return errors.New("distribution: duplicate platform blob role")
		}
		seenRoles[blob.Role] = true
	}
	seenDependencies := make(map[string]bool, len(p.Dependencies))
	for _, dep := range p.Dependencies {
		if !dep.valid() || seenDependencies[dep.Release.Component] {
			return errors.New("distribution: invalid or duplicate platform dependency")
		}
		seenDependencies[dep.Release.Component] = true
	}
	return nil
}

func (r DistributionRelease) validateBootstrap() error {
	if r.Bootstrap == nil || !distributionCommit.MatchString(r.Bootstrap.SourceCommit) ||
		r.Bootstrap.Image != "" && !ociReferencePattern.MatchString(r.Bootstrap.Image) {
		return errors.New("distribution: installer requires a verified source commit and pinned image when specified")
	}
	amd64, arm64 := r.platform("linux", "amd64"), r.platform("linux", "arm64")
	if (r.ID.Component == "vastora-agent" || r.ID.Component == "vastora-center") && (amd64 == nil || arm64 == nil) {
		return errors.New("distribution: Vastora installers require Linux amd64 and arm64")
	}
	for _, target := range r.Platforms {
		switch r.ID.Component {
		case "vastora-agent":
			if len(target.Blobs) != 1 || target.Blobs[0].Role != "primary" || target.Blobs[0].Size > 256<<20 ||
				!strings.HasSuffix(target.Blobs[0].Name, ".tar.gz") || !validDistributionSHA256(target.Blobs[0].BinarySHA256) ||
				r.Bootstrap.Image != "" {
				return errors.New("distribution: Agent installer requires one archive and its binary digest per platform")
			}
		case "vastora-center":
			if len(target.Blobs) != 2 || !strings.HasPrefix(r.Bootstrap.Image, "ghcr.io/petauron/vastora-center@sha256:") ||
				!hasDistributionBlob(target.Blobs, "install", ".sh", 1<<20) ||
				!hasDistributionBlob(target.Blobs, "primary", ".tar.gz", 256<<20) {
				return errors.New("distribution: Center installer requires the script, archive and pinned image")
			}
		}
	}
	if r.ID.Component == "vastora-center" {
		for _, blob := range amd64.Blobs {
			if !slices.Contains(arm64.Blobs, blob) {
				return errors.New("distribution: Center must share one installer script and archive across Linux architectures")
			}
		}
	}
	return nil
}

func hasDistributionBlob(blobs []DistributionBlob, role, suffix string, maximum int64) bool {
	for _, blob := range blobs {
		if blob.Role == role && strings.HasSuffix(blob.Name, suffix) && blob.Size <= maximum {
			return true
		}
	}
	return false
}

func (ref DistributionReleaseRef) valid() bool {
	_, err := ref.Release.Target()
	return err == nil && validDistributionSHA256(ref.SHA256)
}

func validDistributionArchitecture(arch string) bool {
	return arch == "amd64" || arch == "arm64"
}

func validDistributionSHA256(value string) bool {
	raw, err := hex.DecodeString(value)
	return err == nil && len(raw) == sha256.Size && strings.ToLower(value) == value
}

func distributionSHA256(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func decodeDistributionTarget(raw []byte, v any) error {
	if len(raw) == 0 || int64(len(raw)) > MaxEnvelopeBytes {
		return errors.New("distribution: invalid target size")
	}
	return decodeStrictJSON(raw, v)
}
