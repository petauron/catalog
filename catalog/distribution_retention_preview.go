package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"
)

// ReadDistributionReleaseHistory restores the immutable release inventory
// from authenticated publication history and exact historical target bytes.
func ReadDistributionReleaseHistory(state DistributionPublicationState, read func(string) ([]byte, error)) (map[DistributionReleaseID]DistributionRelease, error) {
	if state.Revision <= 0 || len(state.ImmutableTargets) == 0 || read == nil {
		return nil, errors.New("distribution: authenticated immutable history is required")
	}
	history := make(map[DistributionReleaseID]DistributionRelease)
	digests := make(map[DistributionReleaseID]string)
	for name, digest := range state.ImmutableTargets {
		if !strings.HasPrefix(name, "releases/") {
			continue
		}
		parts := strings.Split(name, "/")
		if len(parts) != 3 || !identifierPattern.MatchString(parts[1]) ||
			!distributionBaseName.MatchString(parts[2]) || !strings.HasSuffix(parts[2], ".json") ||
			!validDistributionSHA256(digest) {
			return nil, errors.New("distribution: invalid historical release coordinate")
		}
		file := path.Join("targets", path.Dir(name), digest+"."+path.Base(name))
		raw, err := read(file)
		if err != nil {
			return nil, fmt.Errorf("distribution: read historical release %q: %w", name, err)
		}
		var identity struct {
			Release DistributionReleaseID `json:"release"`
		}
		if err := json.Unmarshal(raw, &identity); err != nil {
			return nil, err
		}
		id := identity.Release
		if expected, err := id.Target(); err != nil || expected != name {
			return nil, errors.New("distribution: historical target identity differs from its coordinate")
		}
		release, err := ParseDistributionRelease(raw, DistributionReleaseRef{Release: id, SHA256: digest})
		if err != nil {
			return nil, err
		}
		history[id], digests[id] = release, digest
	}
	if len(history) == 0 {
		return nil, errors.New("distribution: immutable ledger contains no release history")
	}
	for _, release := range history {
		for _, platform := range release.Platforms {
			for _, ref := range platform.Dependencies {
				if ref.SHA256 != digests[ref.Release] {
					return nil, errors.New("distribution: historical dependency is missing or differs")
				}
			}
		}
		if release.UI != nil && release.UI.Archive.SHA256 != digests[release.UI.Archive.Release] {
			return nil, errors.New("distribution: historical packaged UI is missing or differs")
		}
	}
	return history, nil
}

type DistributionStoredObject struct {
	Key          string    `json:"Key"`
	Size         int64     `json:"Size"`
	ETag         string    `json:"ETag"`
	LastModified time.Time `json:"LastModified"`
}

type DistributionRetentionReferenceSet struct {
	Releases   []DistributionReleaseID `json:"releases"`
	BlobSHA256 []string                `json:"blobSHA256"`
}

type DistributionRetentionPreview struct {
	RecentVersions       int                        `json:"recentVersions"`
	ProtectedReleases    []DistributionReleaseID    `json:"protectedReleases"`
	ProtectedCount       int                        `json:"protectedCount"`
	OutsideScopeCount    int                        `json:"outsideScopeCount"`
	MissingProtectedKeys []string                   `json:"missingProtectedKeys"`
	UnattributedObjects  []DistributionStoredObject `json:"unattributedObjects"`
	ReviewObjects        []DistributionStoredObject `json:"reviewObjects"`
	ReviewBytes          int64                      `json:"reviewBytes"`
	ReviewBlocked        bool                       `json:"reviewBlocked"`
}

// PreviewDistributionRetention sorts a complete storage inventory. Only
// digest objects that belong to signed history can become review candidates.
func PreviewDistributionRetention(history map[DistributionReleaseID]DistributionRelease, references DistributionRetentionReferenceSet, objects []DistributionStoredObject, recent int) (DistributionRetentionPreview, error) {
	result := DistributionRetentionPreview{
		RecentVersions: recent, ReviewObjects: []DistributionStoredObject{},
		UnattributedObjects: []DistributionStoredObject{}, MissingProtectedKeys: []string{},
	}
	pins := make(map[string]bool)
	for _, digest := range references.BlobSHA256 {
		if !validDistributionSHA256(digest) {
			return result, errors.New("distribution: invalid directly referenced blob digest")
		}
		pins["blobs/sha256/"+digest] = true
	}
	roots := append([]DistributionReleaseID(nil), references.Releases...)
	if len(roots) == 0 {
		return result, errors.New("distribution: verified active release references are required")
	}
	for id, release := range history {
		for _, platform := range release.Platforms {
			for _, blob := range platform.Blobs {
				if pins["blobs/sha256/"+blob.SHA256] {
					roots = append(roots, id)
				}
			}
		}
	}
	protected, err := PlanDistributionRetention(history, roots, recent)
	if err != nil {
		return result, err
	}
	result.ProtectedReleases = protected.Releases
	for _, key := range protected.BlobKeys {
		pins[key] = true
	}
	known := make(map[string]int64)
	blobs, err := (DistributionIndex{Releases: history}).Blobs()
	if err != nil {
		return result, err
	}
	for _, blob := range blobs {
		known["blobs/sha256/"+blob.SHA256] = blob.Size
	}
	seen := make(map[string]bool)
	for _, object := range objects {
		if object.Key == "" || object.Size < 0 || seen[object.Key] {
			return result, errors.New("distribution: invalid or duplicate inventory object")
		}
		seen[object.Key] = true
		digest, inScope := strings.CutPrefix(object.Key, "blobs/sha256/")
		if !inScope || !validDistributionSHA256(digest) {
			result.OutsideScopeCount++
			continue
		}
		size, isKnown := known[object.Key]
		if isKnown && size != object.Size {
			return result, fmt.Errorf("distribution: inventory size differs from signed history for %q", object.Key)
		}
		switch {
		case pins[object.Key]:
			result.ProtectedCount++
		case !isKnown:
			result.UnattributedObjects = append(result.UnattributedObjects, object)
		default:
			if object.ETag == "" || object.LastModified.IsZero() || result.ReviewBytes > maxPortableInteger-object.Size {
				return result, fmt.Errorf("distribution: incomplete candidate identity for %q", object.Key)
			}
			result.ReviewObjects = append(result.ReviewObjects, object)
			result.ReviewBytes += object.Size
		}
	}
	for key := range pins {
		if !seen[key] {
			result.MissingProtectedKeys = append(result.MissingProtectedKeys, key)
		}
	}
	result.ReviewBlocked = len(result.MissingProtectedKeys) != 0
	sort.Strings(result.MissingProtectedKeys)
	sort.Slice(result.ReviewObjects, func(a, b int) bool { return result.ReviewObjects[a].Key < result.ReviewObjects[b].Key })
	sort.Slice(result.UnattributedObjects, func(a, b int) bool {
		return result.UnattributedObjects[a].Key < result.UnattributedObjects[b].Key
	})
	return result, nil
}
