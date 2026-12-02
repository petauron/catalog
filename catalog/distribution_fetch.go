package catalog

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	tufconfig "github.com/theupdateframework/go-tuf/v2/metadata/config"
	"github.com/theupdateframework/go-tuf/v2/metadata/updater"
)

const DistributionOrigin = "https://downloads.petauron.com/"

// DistributionFetchState is local trusted state. Persist an authenticated
// checkpoint even if the application graph later fails validation.
type DistributionFetchState struct {
	Origin        string
	Channel       string
	Revision      int64
	ChannelSHA256 string
	ObservedAt    time.Time
	Metadata      map[string][]byte
}

type DistributionFetchResult struct {
	DistributionVerification
	State DistributionFetchState
}

// FetchDistribution refreshes one channel from a distribution origin. It
// returns a checkpoint independently of graph acceptance so a failed release
// change cannot undo an authenticated signing-key revocation.
func FetchDistribution(ctx context.Context, origin, channel string, root []byte, previous DistributionFetchState) (result DistributionFetchResult, checkpoint *DistributionFetchState, resultErr error) {
	var empty DistributionFetchResult
	base, err := url.Parse(origin)
	if err != nil || base.Scheme != "https" || base.Host == "" || base.User != nil || strings.ContainsAny(origin, "?#") {
		return empty, nil, errors.New("distribution: invalid repository origin")
	}
	if _, err := DistributionChannelTarget(channel); err != nil {
		return empty, nil, err
	}
	origin = strings.TrimRight(base.String(), "/") + "/"
	now := time.Now().UTC()
	if now.Before(previous.ObservedAt) {
		return empty, nil, errors.New("distribution: clock is behind the last verified update")
	}
	if len(previous.Metadata) != 0 || previous.Revision != 0 {
		if previous.Origin != origin || previous.Channel != channel {
			return empty, nil, errors.New("distribution: trusted repository identity differs")
		}
		root = previous.Metadata["root"]
		if previous.Revision > 0 && (!validDistributionSHA256(previous.ChannelSHA256) ||
			len(previous.Metadata["timestamp"]) == 0 || len(previous.Metadata["snapshot"]) == 0 || len(previous.Metadata["targets"]) == 0) {
			return empty, nil, errors.New("distribution: trusted snapshot state is incomplete")
		}
	}
	if len(root) == 0 {
		return empty, nil, errors.New("distribution: an independent trust root is required")
	}
	cache, err := os.MkdirTemp("", "vastora-distribution-tuf-")
	if err != nil {
		return empty, nil, err
	}
	defer os.RemoveAll(cache)
	roles := []string{"root", "timestamp", "snapshot", "targets"}
	for _, role := range roles[1:] {
		if raw := previous.Metadata[role]; len(raw) > 0 {
			if err := os.WriteFile(filepath.Join(cache, role+".json"), raw, 0600); err != nil {
				return empty, nil, err
			}
		}
	}
	cfg, err := tufconfig.New(base.JoinPath("metadata").String(), root)
	if err != nil {
		return empty, nil, err
	}
	cfg.LocalMetadataDir, cfg.LocalTargetsDir = cache, cache
	cfg.RemoteTargetsURL = base.JoinPath("targets").String()
	cfg.MaxDelegations = 1
	client := &http.Client{
		Transport: officialTransport{ctx, http.DefaultTransport},
		Timeout:   15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("distribution: metadata redirects are not permitted")
		},
	}
	if err := cfg.SetDefaultFetcherHTTPClient(client); err != nil {
		return empty, nil, err
	}
	tuf, err := updater.New(cfg)
	if err != nil {
		return empty, nil, err
	}
	defer func() {
		state := previous
		state.Origin, state.Channel = origin, channel
		state.ObservedAt = time.Now().UTC()
		if state.ObservedAt.Before(now) {
			state.ObservedAt = now
		}
		state.Metadata = make(map[string][]byte)
		for _, role := range roles {
			raw, err := os.ReadFile(filepath.Join(cache, role+".json"))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				result = empty
				resultErr = errors.Join(resultErr, errors.New("distribution: could not preserve trusted metadata"))
				return
			}
			state.Metadata[role] = raw
		}
		if len(state.Metadata["root"]) != 0 {
			checkpoint = &state
		}
		if resultErr == nil {
			if checkpoint == nil {
				result = empty
				resultErr = errors.New("distribution: missing verified metadata checkpoint")
				return
			}
			result.State = state
			result.State.Revision = result.Revision
			result.State.ChannelSHA256 = result.ChannelSHA256
		}
	}()
	if err := tuf.Refresh(); err != nil {
		return empty, nil, err
	}
	verification, err := verifyDistributionSnapshot(tuf, channel)
	if err != nil {
		return empty, nil, err
	}
	if err := verification.Index.validateUpdaterOrigin(base); err != nil {
		return empty, nil, err
	}
	if time.Now().UTC().Before(now) || verification.Revision < previous.Revision ||
		verification.Revision == previous.Revision && verification.ChannelSHA256 != previous.ChannelSHA256 {
		return empty, nil, errors.New("distribution: repository rolled back or changed at the accepted revision")
	}
	return DistributionFetchResult{DistributionVerification: verification}, nil, nil
}
