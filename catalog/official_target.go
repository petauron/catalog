package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const OfficialSourceIdentity = "vastora-official"

// OfficialLongLivedExpiry is the reviewed publication policy. TUF metadata
// requires an expiry field, but routine releases do not require time-based
// re-signing. A fresh client cannot detect an indefinitely frozen mirror.
const OfficialLongLivedExpiry = "9999-12-31T23:59:59Z"

// Distribution location is not a trust anchor: independent TUF verification
// remains mandatory even when using the project's default download origin.
const OfficialOrigin = "https://downloads.petauron.com/catalog/vastora/stable/"

// OfficialTarget is a TUF target, not a self-authenticating signature envelope.
// Callers must verify its exact bytes against trusted TUF metadata first.
type OfficialTarget struct {
	Source      string          `json:"source"`
	Channel     string          `json:"channel"`
	Revision    uint64          `json:"revision"`
	GeneratedAt time.Time       `json:"generatedAt"`
	ExpiresAt   time.Time       `json:"expiresAt"`
	Catalog     json.RawMessage `json:"catalog"`
}

// OfficialAcceptance must live independently of the editable source record.
// A successful validation is only a proposal: persist it atomically with the
// verified catalog and TUF metadata, never before those writes succeed.
type OfficialAcceptance struct {
	Channel    string    `json:"channel"`
	Revision   uint64    `json:"revision"`
	SHA256     string    `json:"sha256"`
	ObservedAt time.Time `json:"observedAt"`
	ExpiresAt  time.Time `json:"expiresAt"`
}

func ValidateOfficialTarget(raw []byte, channel string, previous OfficialAcceptance, now time.Time) (Catalog, OfficialAcceptance, error) {
	return validateOfficialTargetWith(raw, channel, previous, now, func(payload []byte) (Catalog, error) {
		value, err := ParseOfficialCatalog(payload)
		if err == nil && value.SchemaVersion == SchemaVersionV5 && channel != "stable" {
			return Catalog{}, errors.New("catalog: official target and directory channels differ")
		}
		return value, err
	})
}

// ParseOfficialCatalog reads the payload of an already authenticated TUF
// target. Its result is a recipe view with the original wire schema number.
// Custom signed envelopes continue to use ParseCatalog.
func ParseOfficialCatalog(payload []byte) (Catalog, error) {
	var header struct {
		SchemaVersion int `json:"schemaVersion"`
	}
	if err := json.Unmarshal(payload, &header); err != nil {
		return Catalog{}, fmt.Errorf("catalog: decode official payload: %w", err)
	}
	if header.SchemaVersion == SchemaVersionV5 {
		return parseCatalogV5(payload)
	}
	return ParseCatalog(payload)
}

// ValidateLegacyOfficialTarget is used only by the schema 3 compatibility
// publisher; the current runtime never installs from this legacy value.
func ValidateLegacyOfficialTarget(raw []byte, channel string, previous OfficialAcceptance, now time.Time) (LegacyCatalog, OfficialAcceptance, error) {
	return validateOfficialTargetWith(raw, channel, previous, now, ParseLegacyCatalog)
}

func validateOfficialTargetWith[T any](raw []byte, channel string, previous OfficialAcceptance, now time.Time, parse func([]byte) (T, error)) (T, OfficialAcceptance, error) {
	reject := func(message string) (T, OfficialAcceptance, error) {
		var zero T
		return zero, OfficialAcceptance{}, errors.New("catalog: " + message)
	}
	if len(raw) == 0 || int64(len(raw)) > MaxEnvelopeBytes {
		return reject("official target exceeds size limits")
	}
	if channel == "" || now.IsZero() || now.Before(previous.ObservedAt) {
		return reject("official target channel or local clock is invalid")
	}
	var target OfficialTarget
	if err := decodeStrictJSON(raw, &target); err != nil {
		return reject("invalid official target")
	}
	if target.Source != OfficialSourceIdentity || target.Channel != channel || (previous.Channel != "" && previous.Channel != channel) {
		return reject("official target identity or channel mismatch")
	}
	if target.Revision == 0 || target.Revision > uint64(maxPortableInteger) || target.Revision < previous.Revision {
		return reject("official target revision rollback")
	}
	if target.GeneratedAt.IsZero() || target.GeneratedAt.After(now) || !target.ExpiresAt.After(target.GeneratedAt) || !target.ExpiresAt.After(now) {
		return reject("official target is expired or has invalid timestamps")
	}
	hash := sha256.Sum256(raw)
	digest := hex.EncodeToString(hash[:])
	if target.Revision == previous.Revision && digest != previous.SHA256 {
		return reject("official target revision content changed")
	}
	value, err := parse(target.Catalog)
	if err != nil {
		var zero T
		return zero, OfficialAcceptance{}, err
	}
	return value, OfficialAcceptance{Channel: channel, Revision: target.Revision, SHA256: digest, ObservedAt: now.UTC(), ExpiresAt: target.ExpiresAt.UTC()}, nil
}
