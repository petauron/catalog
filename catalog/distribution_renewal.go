package catalog

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
)

// BuildDistributionRenewal preserves the exact published target documents.
// Normally only the timestamp changes. Snapshot and targets metadata are
// renewed before the timestamp would outlive them.
func BuildDistributionRenewal(rootBytes []byte, read func(string) ([]byte, error), revision int64, previous DistributionPublicationState, now time.Time, expiry DistributionExpiry, signers map[string][]signature.Signer) (DistributionPublication, error) {
	var empty DistributionPublication
	if read == nil || revision <= previous.Revision || revision > maxPortableInteger ||
		!expiry.Timestamp.After(now) || expiry.Snapshot.Before(expiry.Timestamp) || expiry.Targets.Before(expiry.Snapshot) {
		return empty, errors.New("distribution: invalid renewal parameters")
	}
	root, err := publicationRoot(rootBytes, now, expiry.Timestamp)
	if err != nil {
		return empty, err
	}
	rootPath := fmt.Sprintf("metadata/%d.root.json", root.Signed.Version)
	if raw, err := read(rootPath); err != nil || !bytes.Equal(raw, rootBytes) {
		return empty, errors.New("distribution: renewal cannot change a published root")
	}
	timestampBytes, err := read("metadata/timestamp.json")
	if err != nil {
		return empty, err
	}
	timestamp, err := metadata.Timestamp().FromBytes(timestampBytes)
	if err != nil {
		return empty, err
	}
	if root.VerifyDelegate("timestamp", timestamp) != nil || timestamp.Signed.Version >= revision ||
		len(timestamp.Signed.Meta) != 1 {
		return empty, errors.New("distribution: invalid prior timestamp")
	}
	snapshotMeta := timestamp.Signed.Meta["snapshot.json"]
	snapshotPath, snapshotBytes, err := renewalRole(read, "snapshot", snapshotMeta, timestamp.Signed.Version)
	if err != nil {
		return empty, err
	}
	snapshot, err := metadata.Snapshot().FromBytes(snapshotBytes)
	if err != nil {
		return empty, err
	}
	if root.VerifyDelegate("snapshot", snapshot) != nil || snapshot.Signed.Version != snapshotMeta.Version ||
		len(snapshot.Signed.Meta) != 1 {
		return empty, errors.New("distribution: invalid prior snapshot")
	}
	targetsMeta := snapshot.Signed.Meta["targets.json"]
	targetsPath, targetsBytes, err := renewalRole(read, "targets", targetsMeta, snapshot.Signed.Version)
	if err != nil {
		return empty, err
	}
	targets, err := metadata.Targets().FromBytes(targetsBytes)
	if err != nil {
		return empty, err
	}
	if root.VerifyDelegate("targets", targets) != nil || targets.Signed.Delegations != nil ||
		targets.Signed.Version != targetsMeta.Version || targets.Signed.Version != previous.Revision ||
		len(targets.Signed.Targets) == 0 || len(targets.Signed.Targets) > 4096 {
		return empty, errors.New("distribution: invalid prior targets")
	}
	files := map[string][]byte{rootPath: rootBytes, targetsPath: targetsBytes}
	documents := make(map[string][]byte, len(targets.Signed.Targets))
	channels := 0
	for name, target := range targets.Signed.Targets {
		if target == nil || name != path.Clean(name) || !strings.HasSuffix(name, ".json") ||
			!(strings.HasPrefix(name, "channels/") || strings.HasPrefix(name, "releases/") || strings.HasPrefix(name, "updates/")) ||
			target.Length <= 0 || target.Length > MaxEnvelopeBytes || len(target.Hashes) != 1 || len(target.Hashes["sha256"]) != 32 {
			return empty, errors.New("distribution: invalid target in renewal ledger")
		}
		hash := hex.EncodeToString(target.Hashes["sha256"])
		nameInRepository := path.Join("targets", path.Dir(name), hash+"."+path.Base(name))
		raw, err := read(nameInRepository)
		if err != nil || target.VerifyLengthHashes(raw) != nil {
			return empty, errors.New("distribution: published target bytes differ from the signed renewal ledger")
		}
		if channel, ok := strings.CutPrefix(name, "channels/"); ok {
			channels++
			if previous.ChannelDigests[strings.TrimSuffix(channel, ".json")] != hash {
				return empty, errors.New("distribution: renewal channel differs from the signed ledger")
			}
		} else if previous.ImmutableTargets[name] != hash {
			return empty, errors.New("distribution: renewal release differs from the immutable ledger")
		}
		files[nameInRepository], documents[name] = raw, raw
	}
	if channels == 0 || channels != len(previous.ChannelDigests) {
		return empty, errors.New("distribution: renewal channel set changed")
	}

	// Keep a six-hour margin so the next scheduled run can renew the outer
	// metadata before it would be the first role to expire.
	margin := expiry.Timestamp.Add(6 * time.Hour)
	if !targets.Signed.Expires.After(margin) {
		return BuildDistributionRepository(rootBytes, documents, revision, previous, now, expiry, signers)
	}
	if !snapshot.Signed.Expires.After(margin) {
		expires := expiry.Snapshot
		if targets.Signed.Expires.Before(expires) {
			expires = targets.Signed.Expires
		}
		newSnapshot := metadata.Snapshot(expires)
		newSnapshot.Signed.Version = revision
		newSnapshot.Signed.Meta["targets.json"] = targetsMeta
		snapshotBytes, err = signOfficialRole(root, "snapshot", newSnapshot, signers["snapshot"])
		if err != nil {
			return empty, err
		}
		snapshotMeta = officialMetaFile(revision, snapshotBytes)
		snapshotPath = renewalMetadataPath(revision, "snapshot")
	}
	files[snapshotPath] = snapshotBytes
	nextTimestamp := metadata.Timestamp(expiry.Timestamp)
	nextTimestamp.Signed.Version = revision
	nextTimestamp.Signed.Meta["snapshot.json"] = snapshotMeta
	files["metadata/timestamp.json"], err = signOfficialRole(root, "timestamp", nextTimestamp, signers["timestamp"])
	if err != nil {
		return empty, err
	}
	return DistributionPublication{Files: files, State: previous}, nil
}

func renewalRole(read func(string) ([]byte, error), role string, expected *metadata.MetaFiles, maximumVersion int64) (string, []byte, error) {
	if expected == nil || expected.Version <= 0 || expected.Version > maximumVersion ||
		expected.Length <= 0 || expected.Length > MaxEnvelopeBytes ||
		len(expected.Hashes) != 1 || len(expected.Hashes["sha256"]) != 32 {
		return "", nil, errors.New("distribution: invalid renewal metadata coordinate")
	}
	name := renewalMetadataPath(expected.Version, role)
	raw, err := read(name)
	if err != nil || expected.VerifyLengthHashes(raw) != nil {
		return "", nil, errors.New("distribution: prior metadata differs from the signed renewal ledger")
	}
	return name, raw, nil
}

func renewalMetadataPath(version int64, role string) string {
	return fmt.Sprintf("metadata/%d.%s.json", version, role)
}
