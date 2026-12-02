package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
)

type DistributionSource struct {
	Channels []DistributionChannel      `json:"channels"`
	Releases []DistributionRelease      `json:"releases"`
	Updaters map[string]json.RawMessage `json:"updaters,omitempty"`
}

func ParseDistributionSource(raw []byte) (DistributionSource, error) {
	var input DistributionSource
	err := decodeDistributionTarget(raw, &input)
	return input, err
}

// CompileDistribution accepts reviewed authoring records. It resolves every
// release and updater reference against the same source, computes exact-byte
// digests and verifies the output through the ordinary reader before signing.
func CompileDistribution(source []byte) (map[string][]byte, error) {
	input, err := ParseDistributionSource(source)
	if err != nil {
		return nil, err
	}
	if len(input.Channels) == 0 || len(input.Releases) == 0 || len(input.Releases) > 4096 {
		return nil, errors.New("distribution: source requires channels and releases")
	}
	builder := distributionCompiler{
		releases:  make(map[DistributionReleaseID]DistributionRelease, len(input.Releases)),
		updaters:  input.Updaters,
		digests:   make(map[DistributionReleaseID]string),
		documents: make(map[string][]byte),
		visiting:  make(map[DistributionReleaseID]bool),
	}
	for _, release := range input.Releases {
		if _, err := release.ID.Target(); err != nil {
			return nil, err
		}
		if _, exists := builder.releases[release.ID]; exists {
			return nil, errors.New("distribution: duplicate source release")
		}
		builder.releases[release.ID] = release
	}
	for _, channel := range input.Channels {
		name, err := DistributionChannelTarget(channel.Name)
		if err != nil {
			return nil, err
		}
		if _, exists := builder.documents[name]; exists {
			return nil, errors.New("distribution: duplicate source channel")
		}
		for i := range channel.Releases {
			if err := builder.pin(&channel.Releases[i], 0); err != nil {
				return nil, err
			}
		}
		raw, err := json.Marshal(channel)
		if err != nil {
			return nil, err
		}
		builder.documents[name] = raw
		if _, err := ReadDistribution(channel.Name, func(name string) ([]byte, error) {
			raw, exists := builder.documents[name]
			if !exists {
				return nil, fmt.Errorf("distribution: compiled target %q is missing", name)
			}
			return raw, nil
		}); err != nil {
			return nil, err
		}
	}
	if len(builder.digests) != len(input.Releases) ||
		len(builder.documents) != len(input.Releases)+len(input.Channels)+len(input.Updaters) {
		return nil, errors.New("distribution: source contains unreferenced releases or updaters")
	}
	return builder.documents, nil
}

type distributionCompiler struct {
	releases  map[DistributionReleaseID]DistributionRelease
	updaters  map[string]json.RawMessage
	digests   map[DistributionReleaseID]string
	documents map[string][]byte
	visiting  map[DistributionReleaseID]bool
}

func (b *distributionCompiler) pin(ref *DistributionReleaseRef, depth int) error {
	id := ref.Release
	digest := b.digests[id]
	if digest == "" {
		var err error
		digest, err = b.compileRelease(id, depth)
		if err != nil {
			return err
		}
	}
	if ref.SHA256 != "" && ref.SHA256 != digest {
		return fmt.Errorf("distribution: reviewed release digest differs for %q", id.Component)
	}
	ref.SHA256 = digest
	return nil
}

func (b *distributionCompiler) compileRelease(id DistributionReleaseID, depth int) (string, error) {
	if b.visiting[id] || depth >= 32 {
		return "", errors.New("distribution: source release graph is cyclic or too deep")
	}
	release, exists := b.releases[id]
	if !exists {
		return "", fmt.Errorf("distribution: source release %q is missing", id.Component)
	}
	b.visiting[id] = true
	defer delete(b.visiting, id)
	for i := range release.Platforms {
		platform := &release.Platforms[i]
		for j := range platform.Dependencies {
			if err := b.pin(&platform.Dependencies[j], depth+1); err != nil {
				return "", err
			}
		}
	}
	if release.UI != nil {
		if err := b.pin(&release.UI.Archive, depth+1); err != nil {
			return "", err
		}
	}
	if release.Updater != nil {
		updater := release.Updater
		raw, exists := b.updaters[updater.Path]
		if !exists {
			return "", errors.New("distribution: source updater target is missing")
		}
		digest := distributionSHA256(raw)
		if updater.SHA256 != "" && updater.SHA256 != digest {
			return "", errors.New("distribution: reviewed updater digest differs")
		}
		updater.SHA256 = digest
		b.documents[updater.Path] = raw
	}
	name, err := id.Target()
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(release)
	if err != nil {
		return "", err
	}
	digest := distributionSHA256(raw)
	if _, err := ParseDistributionRelease(raw, DistributionReleaseRef{Release: id, SHA256: digest}); err != nil {
		return "", fmt.Errorf("distribution: source release %q: %w", id.Component, err)
	}
	b.documents[name], b.digests[id] = raw, digest
	return digest, nil
}
