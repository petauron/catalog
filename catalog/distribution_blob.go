package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sort"
)

// Blobs returns the unique downloads reachable from the verified channel,
// including desktop installers, dependencies and packaged UI.
func (i DistributionIndex) Blobs() ([]DistributionBlob, error) {
	byDigest := make(map[string]DistributionBlob)
	for _, release := range i.Releases {
		for _, target := range release.Platforms {
			for _, blob := range target.Blobs {
				if _, err := blob.Key(); err != nil {
					return nil, err
				}
				if existing, ok := byDigest[blob.SHA256]; ok {
					if existing.Size != blob.Size {
						return nil, errors.New("distribution: contradictory sizes for one blob digest")
					}
					if existing.Name <= blob.Name {
						continue
					}
				}
				byDigest[blob.SHA256] = blob
			}
		}
	}
	blobs := make([]DistributionBlob, 0, len(byDigest))
	for _, blob := range byDigest {
		blobs = append(blobs, blob)
	}
	sort.Slice(blobs, func(a, b int) bool { return blobs[a].SHA256 < blobs[b].SHA256 })
	return blobs, nil
}

// VerifyDistributionBlob checks exact length and digest without loading an
// installer into memory. Pass a staging or read-back stream.
func VerifyDistributionBlob(blob DistributionBlob, content io.Reader) error {
	if _, err := blob.Key(); err != nil {
		return err
	}
	hash := sha256.New()
	size, err := io.Copy(hash, io.LimitReader(content, blob.Size+1))
	if err != nil {
		return err
	}
	if size != blob.Size || hex.EncodeToString(hash.Sum(nil)) != blob.SHA256 {
		return errors.New("distribution: blob length or SHA-256 differs")
	}
	return nil
}

// ReadDistributionUI extracts signed member bytes from one verified package.
// It only returns the requested, non-executable members.
func (i DistributionIndex) ReadDistributionUI(id DistributionReleaseID, load func(DistributionBlob) ([]byte, error)) (map[string][]byte, error) {
	release, ok := i.Releases[id]
	if !ok || release.UI == nil || load == nil {
		return nil, errors.New("distribution: UI source is unavailable")
	}
	ui := release.UI
	archive, ok := i.Releases[ui.Archive.Release]
	if !ok || archive.Kind != DistributionApplication {
		return nil, errors.New("distribution: verified UI archive is missing")
	}
	p := archive.platform(ui.OS, ui.Architecture)
	if p == nil || len(p.Blobs) != 1 {
		return nil, errors.New("distribution: verified UI platform is missing")
	}
	blob := p.Blobs[0]
	if blob.Size <= 0 || blob.Size > MaxArtifactBytes {
		return nil, errors.New("distribution: invalid UI archive size")
	}
	expected := &distributionArchiveIdentity{Release: archive.ID, OS: ui.OS, Architecture: ui.Architecture}
	members, err := readNativeArchive(Artifact{SHA256: blob.SHA256, Architecture: ui.Architecture}, func(Artifact) ([]byte, error) {
		raw, err := load(blob)
		if err == nil && int64(len(raw)) != blob.Size {
			return nil, errors.New("distribution: UI archive size differs")
		}
		return raw, err
	}, expected)
	if err != nil {
		return nil, err
	}
	result := make(map[string][]byte, len(ui.Members))
	for _, member := range ui.Members {
		file, ok := members[member.Path]
		if !ok || file.Executable || len(file.Data) == 0 || len(file.Data) > MaxOfficialUIBytes ||
			distributionSHA256(file.Data) != member.SHA256 {
			return nil, fmt.Errorf("distribution: missing or mismatched UI member %q", member.Path)
		}
		result[member.Path] = file.Data
	}
	return result, nil
}
