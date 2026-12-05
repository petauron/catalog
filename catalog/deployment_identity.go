package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
)

// PackageHistoryKey binds the upstream version to an immutable recipe revision.
func PackageHistoryKey(version string, revision int) string {
	return version + "#" + strconv.Itoa(revision)
}

type deploymentIdentityRelease struct {
	PackageID       string                          `json:"packageId"`
	Version         string                          `json:"version"`
	PackageRevision int                             `json:"packageRevision"`
	Runtime         *RuntimeSpec                    `json:"runtime"`
	Images          []Image                         `json:"images,omitempty"`
	Artifacts       []Artifact                      `json:"artifacts,omitempty"`
	Services        []Service                       `json:"services,omitempty"`
	Homepage        *Homepage                       `json:"homepage,omitempty"`
	Config          []deploymentIdentityConfigInput `json:"config"`
	HostAccess      bool                            `json:"hostAccess,omitempty"`
}

type deploymentIdentityConfigInput struct {
	Key      string           `json:"key"`
	Type     string           `json:"type"`
	Required bool             `json:"required"`
	Secret   bool             `json:"secret"`
	Default  *json.RawMessage `json:"default,omitempty"`
}

// DeploymentIdentitySHA256 preserves the established installation identity
// across directory formats and excludes presentation-only changes.
func DeploymentIdentitySHA256(app AppManifest) (string, error) {
	canonical, err := CanonicalAppManifest(app)
	if err != nil {
		return "", err
	}
	config := make([]deploymentIdentityConfigInput, 0, len(canonical.Config))
	for _, field := range canonical.Config {
		config = append(config, deploymentIdentityConfigInput{
			Key:      field.Key,
			Type:     field.Type,
			Required: field.Required,
			Secret:   field.Secret,
			Default:  field.Default,
		})
	}
	raw, err := json.Marshal(deploymentIdentityRelease{
		PackageID:       canonical.ID,
		Version:         canonical.Version,
		PackageRevision: canonical.PackageRevision,
		Runtime:         canonical.Runtime,
		Images:          canonical.Images,
		Artifacts:       canonical.Artifacts,
		Services:        canonical.Services,
		Homepage:        canonical.Homepage,
		Config:          config,
		HostAccess:      canonical.HostAccess,
	})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:]), nil
}
