package catalog

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"golang.org/x/mod/semver"
)

type DistributionRetention struct {
	Releases []DistributionReleaseID
	BlobKeys []string
}

// PlanDistributionRetention computes the protected closure from reviewed
// release history. protected must include all current channel, installed,
// in-flight and recovery references collected by the operator.
func PlanDistributionRetention(history map[DistributionReleaseID]DistributionRelease, protected []DistributionReleaseID, recent int) (DistributionRetention, error) {
	var result DistributionRetention
	if len(history) == 0 || len(protected) == 0 || recent < 1 {
		return result, errors.New("distribution: retention requires release history, active references and a version window")
	}
	products := make(map[string][]DistributionReleaseID)
	for id, release := range history {
		if _, err := id.Target(); err != nil || release.ID != id {
			return result, errors.New("distribution: invalid retention release identity")
		}
		if release.Kind != DistributionFiles && release.Kind != DistributionService {
			products[id.Component] = append(products[id.Component], id)
		}
	}
	roots := append([]DistributionReleaseID(nil), protected...)
	for _, versions := range products {
		sort.Slice(versions, func(a, b int) bool { return compareDistributionVersions(versions[a], versions[b]) > 0 })
		var last string
		kept := 0
		for _, id := range versions {
			if id.Version == last {
				continue
			}
			roots = append(roots, id)
			last = id.Version
			kept++
			if kept == recent {
				break
			}
		}
	}
	saved := make(map[DistributionReleaseID]DistributionRelease)
	pending := roots
	for len(pending) > 0 {
		id := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if _, ok := saved[id]; ok {
			continue
		}
		release, exists := history[id]
		if !exists {
			return DistributionRetention{}, fmt.Errorf("distribution: protected history is missing %s %s", id.Component, id.Version)
		}
		saved[id] = release
		for _, p := range release.Platforms {
			for _, dep := range p.Dependencies {
				pending = append(pending, dep.Release)
			}
		}
		if release.UI != nil {
			pending = append(pending, release.UI.Archive.Release)
		}
	}
	for id := range saved {
		result.Releases = append(result.Releases, id)
	}
	sort.Slice(result.Releases, func(a, b int) bool {
		left, right := result.Releases[a], result.Releases[b]
		if left.Component != right.Component {
			return left.Component < right.Component
		}
		return compareDistributionVersions(left, right) > 0
	})
	objects, err := (DistributionIndex{Releases: saved}).Blobs()
	if err != nil {
		return DistributionRetention{}, err
	}
	for _, blob := range objects {
		key, err := blob.Key()
		if err != nil {
			return DistributionRetention{}, err
		}
		result.BlobKeys = append(result.BlobKeys, key)
	}
	return result, nil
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
