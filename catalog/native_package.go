package catalog

import (
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/petauron/catalog/platform"
)

const NativePackageVersion = 3
const NativePackageCapability = "native-packages"

const nativeManifestPath = "manifest.json"

var dependencyVersion = regexp.MustCompile(`^[0-9][0-9A-Za-z]*(?:[.+-][0-9A-Za-z]+)*$`)

func safeNativePackagePath(name string) bool {
	return safeRelative(name) && !strings.ContainsAny(name, ":%") &&
		name != nativeManifestPath && !strings.HasPrefix(name, nativeManifestPath+"/")
}

func validateNativePackage(app AppManifest, caps map[string]bool) error {
	pkg := app.Runtime.NativeServices.Package
	if pkg == nil || !caps[NativePackageCapability] || !identifierPattern.MatchString(pkg.Artifact) || !runtimeName.MatchString(pkg.Bundle) {
		return errors.New("catalog: native package requires an artifact, a bundle, and native-packages capability")
	}
	if len(pkg.Dependencies) > 16 {
		return errors.New("catalog: too many native package dependencies")
	}

	expected := map[string]bool{pkg.Artifact: true}
	destinations := map[string]NativePackageFile{}
	for _, dependency := range pkg.Dependencies {
		if !identifierPattern.MatchString(dependency.Artifact) || expected[dependency.Artifact] ||
			len(dependency.Version) > 64 || !dependencyVersion.MatchString(dependency.Version) ||
			len(dependency.Files) == 0 || len(dependency.Files) > 128 {
			return errors.New("catalog: invalid native dependency declaration")
		}
		expected[dependency.Artifact] = true
		sources := map[string]bool{}
		for _, file := range dependency.Files {
			if !safeNativePackagePath(file.Source) || !safeNativePackagePath(file.Path) || sources[file.Source] {
				return errors.New("catalog: invalid native dependency file")
			}
			sources[file.Source] = true
			if err := addNativePackageFile(destinations, NativePackageFile{Path: file.Path}); err != nil {
				return err
			}
		}
	}

	targets := map[platform.Target]map[string]bool{}
	for _, artifact := range app.Artifacts {
		if !expected[artifact.Name] || artifact.Format != "tar.gz" || artifact.StripComponents != 0 {
			return errors.New("catalog: native package artifacts must be declared tar.gz archives with no path stripping")
		}
		target, err := platform.Parse(artifact.OperatingSystem, artifact.Architecture)
		if err != nil {
			return err
		}
		if targets[target] == nil {
			targets[target] = map[string]bool{}
		}
		if targets[target][artifact.Name] {
			return errors.New("catalog: duplicate artifact for a native package platform")
		}
		targets[target][artifact.Name] = true
	}
	if len(targets) == 0 {
		return errors.New("catalog: native package requires a supported platform")
	}
	for target, artifacts := range targets {
		for name := range expected {
			if !artifacts[name] {
				return fmt.Errorf("catalog: native package artifact %q missing on %s/%s", name, target.OS, target.Architecture)
			}
		}
	}
	return nil
}

// NativePackageFile is a verified file relative to the declared bundle. It
// carries no host path, ownership, or service policy.
type NativePackageFile struct {
	Path       string
	Executable bool
	Data       []byte
}

type nativeArchiveManifest struct {
	Package *distributionArchiveIdentity `json:"package,omitempty"`
	Files   []nativeArchiveMember        `json:"files"`
}

type nativeArchiveMember struct {
	Path       string `json:"path"`
	SHA256     string `json:"sha256"`
	Executable bool   `json:"executable,omitempty"`
}

// AssembleNativePackage verifies the complete package for one target without
// installing or executing it. Load may use a cache, but returned bytes always
// receive the same verification as a fresh download.
func AssembleNativePackage(app AppManifest, target platform.Target, load func(Artifact) ([]byte, error)) ([]NativePackageFile, error) {
	if load == nil {
		return nil, errors.New("catalog: archive loader is required")
	}
	if err := ValidateApp(app); err != nil {
		return nil, err
	}
	if app.Runtime.Kind != "native" || app.Runtime.Version != NativePackageVersion {
		return nil, errors.New("catalog: native package runtime required")
	}
	pkg := app.Runtime.NativeServices.Package
	artifacts := map[string]Artifact{}
	for _, artifact := range app.Artifacts {
		if artifact.OperatingSystem == target.OS && artifact.Architecture == target.Architecture {
			artifacts[artifact.Name] = artifact
		}
	}
	main, ok := artifacts[pkg.Artifact]
	if !ok {
		return nil, errors.New("catalog: no native package on this platform")
	}

	var totalBytes int64
	files := map[string]NativePackageFile{}
	add := func(file NativePackageFile) error {
		totalBytes += int64(len(file.Data))
		if totalBytes > MaxArtifactBytes || len(files) >= MaxArtifactEntries {
			return errors.New("catalog: assembled native package exceeds bounds")
		}
		return addNativePackageFile(files, file)
	}
	var expected *distributionArchiveIdentity
	origin, _ := url.Parse(main.URL) // ValidateApp already checked this URL.
	if strings.HasSuffix(origin.EscapedPath(), "/blobs/sha256/"+main.SHA256) {
		if uint64(app.PackageRevision) > uint64(^uint32(0)) {
			return nil, errors.New("catalog: package revision exceeds distribution identity range")
		}
		expected = &distributionArchiveIdentity{
			Release: DistributionReleaseID{Component: app.ID, Version: "v" + app.Version, Revision: uint32(app.PackageRevision)},
			OS:      target.OS, Architecture: target.Architecture,
		}
	}
	mainFiles, err := readNativeArchive(main, load, expected)
	if err != nil {
		return nil, fmt.Errorf("catalog: main package %q: %w", main.Name, err)
	}
	for _, file := range mainFiles {
		if err := add(file); err != nil {
			return nil, err
		}
	}
	for _, dependency := range pkg.Dependencies {
		depFiles, err := readNativePackageArtifact(artifacts[dependency.Artifact], load)
		if err != nil {
			return nil, fmt.Errorf("catalog: dependency %q: %w", dependency.Artifact, err)
		}
		for _, member := range dependency.Files {
			file, ok := depFiles[member.Source]
			if !ok || file.Executable != member.Executable {
				return nil, fmt.Errorf("catalog: dependency %q does not provide declared file %q", dependency.Artifact, member.Source)
			}
			file.Path = member.Path
			if err := add(file); err != nil {
				return nil, err
			}
		}
	}
	if len(app.Runtime.NativeServices.Services) == 0 {
		for _, file := range files {
			if file.Executable {
				return nil, fmt.Errorf("catalog: content-only native package cannot contain executable %q", file.Path)
			}
		}
	}
	for _, service := range app.Runtime.NativeServices.Services {
		if !files[service.Process.Executable].Executable {
			return nil, fmt.Errorf("catalog: service %q must name a verified executable in the assembled bundle", service.Name)
		}
	}
	result := make([]NativePackageFile, 0, len(files))
	for _, file := range files {
		result = append(result, file)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Path < result[j].Path })
	return result, nil
}

func addNativePackageFile(files map[string]NativePackageFile, file NativePackageFile) error {
	if _, exists := files[file.Path]; exists {
		return fmt.Errorf("catalog: duplicate native package path %q", file.Path)
	}
	for existing := range files {
		if strings.HasPrefix(file.Path, existing+"/") || strings.HasPrefix(existing, file.Path+"/") {
			return fmt.Errorf("catalog: conflicting native package paths %q and %q", file.Path, existing)
		}
	}
	files[file.Path] = file
	return nil
}

// ReadNativePackage verifies one standalone native package archive (digest,
// manifest.json, per-member digests/modes, and ELF target architecture) without
// executing any member.
func ReadNativePackage(artifact Artifact, load func(Artifact) ([]byte, error)) ([]NativePackageFile, error) {
	if load == nil {
		return nil, errors.New("catalog: archive loader is required")
	}
	if _, err := platform.Parse(artifact.OperatingSystem, artifact.Architecture); err != nil {
		return nil, err
	}
	if artifact.Format != "tar.gz" || artifact.StripComponents != 0 {
		return nil, errors.New("catalog: native package archive must be tar.gz with no path stripping")
	}
	if !validDistributionSHA256(artifact.SHA256) {
		return nil, errors.New("catalog: native package archive requires a valid sha256 digest")
	}
	files, err := readNativePackageArtifact(artifact, load)
	if err != nil {
		return nil, err
	}
	result := make([]NativePackageFile, 0, len(files))
	for _, file := range files {
		result = append(result, file)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Path < result[j].Path })
	return result, nil
}

func readNativePackageArtifact(artifact Artifact, load func(Artifact) ([]byte, error)) (map[string]NativePackageFile, error) {
	return readNativeArchive(artifact, load, nil)
}

func readNativeArchive(artifact Artifact, load func(Artifact) ([]byte, error), expected *distributionArchiveIdentity) (map[string]NativePackageFile, error) {
	raw, err := load(artifact)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(raw)
	if int64(len(raw)) > MaxArtifactBytes || hex.EncodeToString(digest[:]) != artifact.SHA256 {
		return nil, errors.New("archive size or digest mismatch")
	}
	members, err := readTarArtifact(bytes.NewReader(raw), 0, nil)
	if err != nil {
		return nil, err
	}
	index, ok := members[nativeManifestPath]
	if !ok || len(index.data) > 1<<20 || index.mode != 0644 {
		return nil, errors.New("missing or invalid native package manifest")
	}
	delete(members, nativeManifestPath)
	var manifest nativeArchiveManifest
	if err := decodeStrictJSON(index.data, &manifest); err != nil {
		return nil, err
	}
	if manifest.Package != nil {
		if _, err := manifest.Package.Release.Target(); err != nil || manifest.Package.OS != "linux" ||
			manifest.Package.Architecture != artifact.Architecture {
			return nil, errors.New("invalid native package identity")
		}
	}
	if expected != nil && (manifest.Package == nil || *manifest.Package != *expected) {
		return nil, errors.New("native package identity does not match its release")
	}
	if len(manifest.Files) == 0 || len(manifest.Files) != len(members) {
		return nil, errors.New("native package manifest must list every file exactly once")
	}

	files := make(map[string]NativePackageFile, len(members))
	for _, declared := range manifest.Files {
		member, ok := members[declared.Path]
		if !ok || !safeNativePackagePath(declared.Path) {
			return nil, fmt.Errorf("invalid or missing package member %q", declared.Path)
		}
		mode := int64(0644)
		if declared.Executable {
			mode = 0755
		}
		digest := sha256.Sum256(member.data)
		if hex.EncodeToString(digest[:]) != declared.SHA256 || member.mode != mode {
			return nil, fmt.Errorf("digest or mode mismatch for package member %q", declared.Path)
		}
		if declared.Executable {
			executable, err := elf.NewFile(bytes.NewReader(member.data))
			if err != nil {
				return nil, fmt.Errorf("package member %q is not a valid ELF executable", declared.Path)
			}
			if err := verifyELFPlatform(executable, artifact.Architecture); err != nil {
				return nil, fmt.Errorf("package member %q: %w", declared.Path, err)
			}
		}
		if err := addNativePackageFile(files, NativePackageFile{Path: declared.Path, Executable: declared.Executable, Data: member.data}); err != nil {
			return nil, err
		}
	}
	return files, nil
}
