package catalog

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	tufconfig "github.com/theupdateframework/go-tuf/v2/metadata/config"
	"github.com/theupdateframework/go-tuf/v2/metadata/updater"
)

type DistributionVerification struct {
	Index         DistributionIndex
	Revision      int64
	ChannelSHA256 string
	ExpiresAt     time.Time
	Targets       map[string][]byte
}

// VerifyDistributionRepository reads a staged repository from an independent
// root, using the same TUF path resolution and validation as a network reader.
func VerifyDistributionRepository(ctx context.Context, directory, channel string, root []byte) (DistributionVerification, error) {
	var result DistributionVerification
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return result, errors.New("distribution: invalid staged repository")
	}
	if len(root) == 0 {
		return result, errors.New("distribution: an independent trust root is required")
	}
	cfg, err := tufconfig.New("https://catalog.invalid/metadata/", root)
	if err != nil {
		return result, err
	}
	cfg.RemoteTargetsURL = "https://catalog.invalid/targets/"
	cfg.DisableLocalCache = true
	cfg.MaxDelegations = 1
	client := &http.Client{
		Transport: officialTransport{ctx, repositoryTransport{directory}},
		Timeout:   15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("distribution: metadata redirects are not permitted")
		},
	}
	if err := cfg.SetDefaultFetcherHTTPClient(client); err != nil {
		return result, err
	}
	tuf, err := updater.New(cfg)
	if err != nil {
		return result, err
	}
	if err := tuf.Refresh(); err != nil {
		return result, err
	}
	return verifyDistributionSnapshot(tuf, channel)
}

func verifyDistributionSnapshot(tuf *updater.Updater, channel string) (DistributionVerification, error) {
	var result DistributionVerification
	trusted := tuf.GetTrustedMetadataSet()
	if !trusted.Root.Signed.ConsistentSnapshot {
		return result, errors.New("distribution: a consistent-snapshot root is required")
	}
	channelTarget, err := DistributionChannelTarget(channel)
	if err != nil {
		return result, err
	}
	targets := tuf.GetTopLevelTargets()
	accepted := make(map[string][]byte)
	index, err := ReadDistribution(channel, func(name string) ([]byte, error) {
		target, ok := targets[name]
		if !ok || target.Path != name || target.Length <= 0 || target.Length > MaxEnvelopeBytes ||
			len(target.Hashes) != 1 || len(target.Hashes["sha256"]) != sha256.Size {
			return nil, fmt.Errorf("distribution: missing or invalid signed target %q", name)
		}
		_, raw, err := tuf.DownloadTarget(target, "", "")
		if err == nil {
			accepted[name] = raw
			if name == channelTarget {
				result.ChannelSHA256 = distributionSHA256(raw)
			}
		}
		return raw, err
	})
	if err != nil {
		return DistributionVerification{}, err
	}
	finished := time.Now().UTC()
	for _, expires := range []time.Time{trusted.Root.Signed.Expires, trusted.Timestamp.Signed.Expires,
		trusted.Snapshot.Signed.Expires, trusted.Targets["targets"].Signed.Expires} {
		if !expires.After(finished) {
			return DistributionVerification{}, errors.New("distribution: signed snapshot expired during verification")
		}
		if result.ExpiresAt.IsZero() || expires.Before(result.ExpiresAt) {
			result.ExpiresAt = expires
		}
	}
	result.Index = index
	result.Revision = trusted.Targets["targets"].Signed.Version
	result.Targets = accepted
	return result, nil
}

// ReadAcceptedDistribution reopens the exact verified target bytes retained by
// a client. The channel hash must come from its trusted acceptance record.
func ReadAcceptedDistribution(channel string, hash string, targets map[string][]byte) (DistributionIndex, error) {
	name, err := DistributionChannelTarget(channel)
	if err != nil {
		return DistributionIndex{}, err
	}
	if !validDistributionSHA256(hash) || distributionSHA256(targets[name]) != hash {
		return DistributionIndex{}, errors.New("distribution: accepted channel bytes differ from their trusted hash")
	}
	return ReadDistribution(channel, func(name string) ([]byte, error) {
		raw, exists := targets[name]
		if !exists {
			return nil, fmt.Errorf("distribution: accepted target %q is missing", name)
		}
		return raw, nil
	})
}
