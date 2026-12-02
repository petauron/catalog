package catalog

import (
	"errors"
	"fmt"
)

// DistributionIndex is the verified release graph reachable from a channel.
// It includes dependency and UI artifacts that do not appear in that channel.
type DistributionIndex struct {
	Channel  DistributionChannel
	Releases map[DistributionReleaseID]DistributionRelease
	Updaters map[DistributionReleaseID][]byte
}

func (i DistributionIndex) CurrentRelease(component string) (DistributionRelease, bool) {
	for _, ref := range i.Channel.Releases {
		if ref.Release.Component == component {
			release, exists := i.Releases[ref.Release]
			return release, exists
		}
	}
	return DistributionRelease{}, false
}

// ReadDistribution takes a target reader authenticated by one TUF snapshot.
// Parent references additionally pin the exact bytes of every child target.
func ReadDistribution(channelName string, target func(string) ([]byte, error)) (DistributionIndex, error) {
	if target == nil {
		return DistributionIndex{}, errors.New("distribution: verified target reader is required")
	}
	name, err := DistributionChannelTarget(channelName)
	if err != nil {
		return DistributionIndex{}, err
	}
	raw, err := target(name)
	if err != nil {
		return DistributionIndex{}, err
	}
	channel, err := ParseDistributionChannel(raw, channelName)
	if err != nil {
		return DistributionIndex{}, err
	}
	reader := distributionReader{
		index: DistributionIndex{
			Channel:  channel,
			Releases: make(map[DistributionReleaseID]DistributionRelease),
			Updaters: make(map[DistributionReleaseID][]byte),
		},
		target:   target,
		digests:  make(map[DistributionReleaseID]string),
		visiting: make(map[DistributionReleaseID]bool),
	}
	for _, ref := range channel.Releases {
		if _, err := reader.release(ref, 0); err != nil {
			return DistributionIndex{}, err
		}
	}
	if _, err := reader.index.Blobs(); err != nil {
		return DistributionIndex{}, err
	}
	if _, err := reader.index.Applications("https://distribution.invalid/"); err != nil {
		return DistributionIndex{}, err
	}
	return reader.index, nil
}

type distributionReader struct {
	index    DistributionIndex
	target   func(string) ([]byte, error)
	digests  map[DistributionReleaseID]string
	visiting map[DistributionReleaseID]bool
}

func (r *distributionReader) release(ref DistributionReleaseRef, depth int) (DistributionRelease, error) {
	id := ref.Release
	if r.visiting[id] || depth >= 32 {
		return DistributionRelease{}, errors.New("distribution: release graph is cyclic or too deep")
	}
	if release, ok := r.index.Releases[id]; ok {
		if r.digests[id] != ref.SHA256 {
			return DistributionRelease{}, errors.New("distribution: conflicting digests for one release")
		}
		return release, nil
	}
	if len(r.digests) >= 4096 {
		return DistributionRelease{}, errors.New("distribution: release graph is too large")
	}
	target, err := id.Target()
	if err != nil {
		return DistributionRelease{}, err
	}
	raw, err := r.target(target)
	if err != nil {
		return DistributionRelease{}, fmt.Errorf("distribution: read %q: %w", target, err)
	}
	release, err := ParseDistributionRelease(raw, ref)
	if err != nil {
		return DistributionRelease{}, fmt.Errorf("distribution: validate %q: %w", target, err)
	}
	r.digests[id] = ref.SHA256
	r.visiting[id] = true
	defer delete(r.visiting, id)
	for _, p := range release.Platforms {
		for _, dep := range p.Dependencies {
			d, err := r.release(dep, depth+1)
			if err != nil {
				return DistributionRelease{}, err
			}
			if (d.Kind != DistributionFiles && d.Kind != DistributionService) || d.platform(p.OS, p.Architecture) == nil {
				return DistributionRelease{}, fmt.Errorf("distribution: dependency %q does not support %s/%s", d.ID.Component, p.OS, p.Architecture)
			}
		}
	}
	if release.UI != nil {
		ui := release.UI
		archive, err := r.release(ui.Archive, depth+1)
		if err != nil {
			return DistributionRelease{}, err
		}
		if archive.Kind != DistributionApplication || archive.platform(ui.OS, ui.Architecture) == nil {
			return DistributionRelease{}, errors.New("distribution: UI source must be a native package for its declared platform")
		}
	}
	if release.Updater != nil {
		raw, err := r.target(release.Updater.Path)
		if err != nil {
			return DistributionRelease{}, fmt.Errorf("distribution: read updater target: %w", err)
		}
		if len(raw) == 0 || int64(len(raw)) > MaxEnvelopeBytes || distributionSHA256(raw) != release.Updater.SHA256 {
			return DistributionRelease{}, errors.New("distribution: update target does not match its release")
		}
		if err := validateDistributionUpdater(release, raw); err != nil {
			return DistributionRelease{}, err
		}
		r.index.Updaters[id] = raw
	}
	r.index.Releases[id] = release
	return release, nil
}

func (r DistributionRelease) platform(os, arch string) *DistributionPlatform {
	for i := range r.Platforms {
		target := &r.Platforms[i]
		if target.OS == os && target.Architecture == arch {
			return target
		}
	}
	return nil
}

// DistributionInstall returns releases in dependency order for the requested
// platform. Conflicting versions of one shared host service cannot be applied
// together, although private files may be taken from distinct releases.
type DistributionInstall struct {
	Release DistributionReleaseID
	Kind    string
	Blobs   []DistributionBlob
}

func (i DistributionIndex) InstallPlan(root DistributionReleaseID, os, arch string) ([]DistributionInstall, error) {
	var plan []DistributionInstall
	seen := make(map[DistributionReleaseID]bool)
	services := make(map[string]DistributionReleaseID)
	var visit func(DistributionReleaseID) error
	visit = func(id DistributionReleaseID) error {
		if seen[id] {
			return nil
		}
		seen[id] = true
		release, ok := i.Releases[id]
		if !ok {
			return fmt.Errorf("distribution: unknown release %q", id.Component)
		}
		platform := release.platform(os, arch)
		if platform == nil {
			return fmt.Errorf("distribution: %q does not support %s/%s", id.Component, os, arch)
		}
		if release.Kind == DistributionService {
			if active, exists := services[id.Component]; exists && active != id {
				return fmt.Errorf("distribution: conflicting releases of shared service %q", id.Component)
			}
			services[id.Component] = id
		}
		for _, dep := range platform.Dependencies {
			if err := visit(dep.Release); err != nil {
				return err
			}
		}
		plan = append(plan, DistributionInstall{Release: id, Kind: release.Kind, Blobs: platform.Blobs})
		return nil
	}
	if err := visit(root); err != nil {
		return nil, err
	}
	return plan, nil
}
