package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
)

// BuildOfficialRepository produces immutable objects and the final timestamp
// pointer. It cannot generate/rotate roots or upload content. Publish all other
// files before timestamp.json, under an exclusive channel publication lock.
func BuildOfficialRepository(rootBytes, targetBytes []byte, uiBundles map[string][]byte, targetCustom []byte, channel string, previous OfficialAcceptance, now time.Time, signers map[string][]signature.Signer) (map[string][]byte, error) {
	value, acceptance, err := ValidateOfficialTarget(targetBytes, channel, previous, now)
	if err != nil {
		return nil, err
	}
	if len(targetCustom) > 0 {
		return nil, errors.New("catalog: target custom metadata is unsupported")
	}
	if acceptance.Revision <= previous.Revision {
		return nil, errors.New("catalog: publication requires a new revision")
	}
	root, err := publicationRoot(rootBytes, now, acceptance.ExpiresAt)
	if err != nil {
		return nil, err
	}
	version := int64(acceptance.Revision)
	files := map[string][]byte{fmt.Sprintf("%d.root.json", root.Signed.Version): rootBytes}
	target, err := metadata.TargetFile().FromBytes(channel+".json", targetBytes, "sha256")
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(targetBytes)
	files["targets/"+hex.EncodeToString(hash[:])+"."+channel+".json"] = targetBytes
	targets := metadata.Targets(acceptance.ExpiresAt)
	targets.Signed.Version = version
	targets.Signed.Targets[channel+".json"] = target
	allowedUI := make(map[string]struct{})
	uiApps := 0
	for _, app := range value.Apps {
		if !isOfficialUIAppID(app.ID) {
			continue
		}
		uiApps++
		if uiApps > 1 {
			return nil, errors.New("catalog: conflicting official UI identities")
		}
		script, err := OfficialUITargetName(app.ID, app.Version)
		if err != nil {
			return nil, err
		}
		style, err := OfficialUIStylesheetTargetName(app.ID, app.Version)
		if err != nil {
			return nil, err
		}
		allowedUI[script] = struct{}{}
		allowedUI[style] = struct{}{}
		_, scriptPresent := uiBundles[script]
		_, stylePresent := uiBundles[style]
		if scriptPresent != stylePresent || (app.ID == "glivela" && !scriptPresent) {
			return nil, fmt.Errorf("catalog: incomplete official UI bundle for %q", app.ID)
		}
	}
	for name, raw := range uiBundles {
		if _, ok := allowedUI[name]; !ok || len(raw) == 0 || len(raw) > MaxOfficialUIBytes {
			return nil, fmt.Errorf("catalog: invalid official UI target %q", name)
		}
		file, err := metadata.TargetFile().FromBytes(name, raw, "sha256")
		if err != nil {
			return nil, err
		}
		targets.Signed.Targets[name] = file
		bundleHash := sha256.Sum256(raw)
		files["targets/"+hex.EncodeToString(bundleHash[:])+"."+name] = raw
	}
	targetsBytes, err := signOfficialRole(root, "targets", targets, signers["targets"])
	if err != nil {
		return nil, err
	}
	files[fmt.Sprintf("%d.targets.json", version)] = targetsBytes
	snapshot := metadata.Snapshot(acceptance.ExpiresAt)
	snapshot.Signed.Version = version
	snapshot.Signed.Meta["targets.json"] = officialMetaFile(version, targetsBytes)
	snapshotBytes, err := signOfficialRole(root, "snapshot", snapshot, signers["snapshot"])
	if err != nil {
		return nil, err
	}
	files[fmt.Sprintf("%d.snapshot.json", version)] = snapshotBytes
	// Every role shares the reviewed long-lived publication expiry. New clients
	// cannot detect a mirror that withholds later revisions; accepted clients
	// still enforce their local revision high-water mark.
	timestamp := metadata.Timestamp(acceptance.ExpiresAt)
	timestamp.Signed.Version = version
	timestamp.Signed.Meta["snapshot.json"] = officialMetaFile(version, snapshotBytes)
	files["timestamp.json"], err = signOfficialRole(root, "timestamp", timestamp, signers["timestamp"])
	if err != nil {
		return nil, err
	}
	return files, nil
}
