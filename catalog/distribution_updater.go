package catalog

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

type distributionTauriManifest struct {
	Version     string                               `json:"version"`
	Notes       string                               `json:"notes,omitempty"`
	PublishedAt string                               `json:"pub_date,omitempty"`
	Platforms   map[string]distributionTauriPlatform `json:"platforms"`
}

type distributionTauriPlatform struct {
	URL       string `json:"url"`
	Signature string `json:"signature"`
}

// The directory binds the update bytes and chosen installer to the same
// release. Tauri verifies its own signature on the selected installer.
func validateDistributionUpdater(release DistributionRelease, raw []byte) error {
	var update distributionTauriManifest
	if err := decodeDistributionTarget(raw, &update); err != nil {
		return fmt.Errorf("distribution: invalid Tauri update manifest: %w", err)
	}
	if strings.TrimPrefix(update.Version, "v") != strings.TrimPrefix(release.ID.Version, "v") {
		return errors.New("distribution: updater version differs from its release")
	}
	platforms := make(map[string]DistributionBlob)
	for _, p := range release.Platforms {
		for _, blob := range p.Blobs {
			if blob.Role != "update" {
				continue
			}
			arch := "x86_64"
			if p.Architecture == "arm64" {
				arch = "aarch64"
			}
			platforms[p.OS+"-"+arch] = blob
		}
	}
	if len(platforms) == 0 || len(update.Platforms) != len(platforms) {
		return errors.New("distribution: updater platforms differ from its release")
	}
	for platform, blob := range platforms {
		entry, exists := update.Platforms[platform]
		if !exists || strings.TrimSpace(entry.Signature) == "" {
			return fmt.Errorf("distribution: updater signature is missing for %q", platform)
		}
		key, err := blob.Key()
		if err != nil {
			return err
		}
		u, err := url.Parse(entry.URL)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil ||
			!strings.HasSuffix(u.EscapedPath(), "/"+key) || strings.ContainsAny(entry.URL, "?#") {
			return fmt.Errorf("distribution: updater URL does not address the signed blob for %q", platform)
		}
	}
	return nil
}

func (i DistributionIndex) validateUpdaterOrigin(base *url.URL) error {
	prefix := base.JoinPath("blobs", "sha256").EscapedPath() + "/"
	for _, raw := range i.Updaters {
		var update distributionTauriManifest
		if err := decodeDistributionTarget(raw, &update); err != nil {
			return err
		}
		for _, entry := range update.Platforms {
			u, err := url.Parse(entry.URL)
			if err != nil || u.Scheme != base.Scheme || u.Host != base.Host || !strings.HasPrefix(u.EscapedPath(), prefix) ||
				!validDistributionSHA256(strings.TrimPrefix(u.EscapedPath(), prefix)) {
				return errors.New("distribution: updater installer is outside its blob origin")
			}
		}
	}
	return nil
}
