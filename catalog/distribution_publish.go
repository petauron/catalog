package catalog

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
)

// DistributionPublicationState belongs to the protected publication ledger.
// It is carried forward even after a release leaves every active channel.
type DistributionPublicationState struct {
	Revision         int64             `json:"revision"`
	ImmutableTargets map[string]string `json:"immutableTargets"`
	ChannelDigests   map[string]string `json:"channelDigests"`
}

type DistributionExpiry struct {
	Targets   time.Time
	Snapshot  time.Time
	Timestamp time.Time
}

type DistributionPublication struct {
	Files map[string][]byte
	State DistributionPublicationState
}

// BuildDistributionRepository signs a complete repository snapshot from
// logical target documents. Upload immutable objects and verify their bytes
// before conditionally replacing metadata/timestamp.json.
func BuildDistributionRepository(rootBytes []byte, documents map[string][]byte, revision int64, previous DistributionPublicationState, now time.Time, expiry DistributionExpiry, signers map[string][]signature.Signer) (DistributionPublication, error) {
	var result DistributionPublication
	if previous.Revision < 0 || revision <= previous.Revision || revision > maxPortableInteger {
		return result, errors.New("distribution: publication requires a new revision")
	}
	if !expiry.Timestamp.After(now) || expiry.Snapshot.Before(expiry.Timestamp) || expiry.Targets.Before(expiry.Snapshot) {
		return result, errors.New("distribution: invalid publication expiry")
	}
	root, err := publicationRoot(rootBytes, now, expiry.Targets)
	if err != nil {
		return result, err
	}
	if len(documents) == 0 || len(documents) > 4096 {
		return result, errors.New("distribution: invalid publication target count")
	}
	used := make(map[string]bool, len(documents))
	read := func(name string) ([]byte, error) {
		raw, exists := documents[name]
		if !exists {
			return nil, fmt.Errorf("distribution: missing target %q", name)
		}
		used[name] = true
		return raw, nil
	}
	channels := 0
	origin, err := url.Parse(DistributionOrigin)
	if err != nil {
		return result, err
	}
	for name := range documents {
		if !strings.HasPrefix(name, "channels/") {
			continue
		}
		channel := strings.TrimSuffix(strings.TrimPrefix(name, "channels/"), ".json")
		if name != "channels/"+channel+".json" {
			return result, fmt.Errorf("distribution: invalid channel target %q", name)
		}
		index, err := ReadDistribution(channel, read)
		if err != nil {
			return result, err
		}
		if err := index.validateUpdaterOrigin(origin); err != nil {
			return result, err
		}
		channels++
	}
	if channels == 0 || len(used) != len(documents) {
		return result, errors.New("distribution: snapshot contains unreachable targets or has no channel")
	}
	state := DistributionPublicationState{
		Revision: revision, ImmutableTargets: make(map[string]string, len(previous.ImmutableTargets)),
		ChannelDigests: make(map[string]string, channels),
	}
	for name, hash := range previous.ImmutableTargets {
		state.ImmutableTargets[name] = hash
	}
	files := map[string][]byte{fmt.Sprintf("metadata/%d.root.json", root.Signed.Version): rootBytes}
	targets := metadata.Targets(expiry.Targets)
	targets.Signed.Version = revision
	for name, raw := range documents {
		hash := distributionSHA256(raw)
		if strings.HasPrefix(name, "channels/") {
			state.ChannelDigests[strings.TrimSuffix(path.Base(name), ".json")] = hash
		} else {
			if previousHash, exists := state.ImmutableTargets[name]; exists && previousHash != hash {
				return result, fmt.Errorf("distribution: immutable target %q changed", name)
			}
			state.ImmutableTargets[name] = hash
		}
		target, err := metadata.TargetFile().FromBytes(name, raw, "sha256")
		if err != nil {
			return result, err
		}
		targets.Signed.Targets[name] = target
		files[path.Join("targets", path.Dir(name), hash+"."+path.Base(name))] = raw
	}
	targetsBytes, err := signOfficialRole(root, "targets", targets, signers["targets"])
	if err != nil {
		return result, err
	}
	files[fmt.Sprintf("metadata/%d.targets.json", revision)] = targetsBytes
	snapshot := metadata.Snapshot(expiry.Snapshot)
	snapshot.Signed.Version = revision
	snapshot.Signed.Meta["targets.json"] = officialMetaFile(revision, targetsBytes)
	snapshotBytes, err := signOfficialRole(root, "snapshot", snapshot, signers["snapshot"])
	if err != nil {
		return result, err
	}
	files[fmt.Sprintf("metadata/%d.snapshot.json", revision)] = snapshotBytes
	timestamp := metadata.Timestamp(expiry.Timestamp)
	timestamp.Signed.Version = revision
	timestamp.Signed.Meta["snapshot.json"] = officialMetaFile(revision, snapshotBytes)
	files["metadata/timestamp.json"], err = signOfficialRole(root, "timestamp", timestamp, signers["timestamp"])
	if err != nil {
		return result, err
	}
	return DistributionPublication{Files: files, State: state}, nil
}
