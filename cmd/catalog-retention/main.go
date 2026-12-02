// catalog-retention previews digest-object review candidates from verified data.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/petauron/catalog/catalog"
	"github.com/theupdateframework/go-tuf/v2/metadata"
)

const (
	timestamp = "metadata/timestamp.json"
	stateFile = "publication-state.json"
)

var publicDocument = regexp.MustCompile(`^(metadata/(timestamp|[1-9][0-9]*\.(root|snapshot|targets))\.json|targets/[a-zA-Z0-9._+/-]+\.json)$`)

type publishedLedger struct {
	Revision int64             `json:"revision"`
	Files    map[string][]byte `json:"files"`
}

type referenceInventory struct {
	Installed          *catalog.DistributionRetentionReferenceSet `json:"installed"`
	InFlight           *catalog.DistributionRetentionReferenceSet `json:"inFlight"`
	Recovery           *catalog.DistributionRetentionReferenceSet `json:"recovery"`
	PendingPublication *catalog.DistributionRetentionReferenceSet `json:"pendingPublication"`
	BuildInputs        *catalog.DistributionRetentionReferenceSet `json:"buildInputs"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("catalog-retention", flag.ContinueOnError)
	ledgerPath := flags.String("ledger", "", "authenticated GitHub distribution-publication.json")
	ledgerHash := flags.String("ledger-sha256", "", "digest of the exact authenticated ledger asset")
	activeHash := flags.String("timestamp-sha256", "", "digest of the timestamp read from active R2")
	rootPath := flags.String("root", "", "independently reviewed TUF root")
	historyPath := flags.String("history", "", "local mirror of historical targets/releases/")
	inventoryPath := flags.String("inventory", "", "complete R2 ListObjectsV2 JSON")
	referencePath := flags.String("references", "", "reviewed installed, in-flight, backup, pending-publication and build input references")
	recent := flags.Int("keep", 10, "recent version count per product")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *ledgerPath == "" || *ledgerHash == "" || *activeHash == "" ||
		*rootPath == "" || *historyPath == "" || *inventoryPath == "" || *referencePath == "" || *recent < 1 {
		return errors.New("catalog-retention: ledger and digest, live timestamp digest, root, history, inventory and references are required")
	}
	raw, err := readRegular(*ledgerPath, 45<<20)
	if err != nil {
		return err
	}
	var ledger publishedLedger
	if sum(raw) != *ledgerHash || json.Unmarshal(raw, &ledger) != nil || ledger.Revision <= 0 || len(ledger.Files) == 0 ||
		sum(ledger.Files[timestamp]) != *activeHash {
		return errors.New("catalog-retention: ledger asset or live timestamp does not match its approved digest")
	}
	var state catalog.DistributionPublicationState
	if err := json.Unmarshal(ledger.Files[stateFile], &state); err != nil || state.Revision <= 0 {
		return errors.New("catalog-retention: invalid protected distribution state")
	}
	root, err := readRegular(*rootPath, catalog.MaxEnvelopeBytes)
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "catalog-retention-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if err := materializeLedger(work, ledger.Files); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	refs, err := verifyChannels(ctx, work, root, ledger, state)
	if err != nil {
		return err
	}
	assetHistory, err := catalog.ReadDistributionReleaseHistory(state, func(name string) ([]byte, error) {
		if entry, exists := ledger.Files[name]; exists {
			return entry, nil
		}
		return readRegular(filepath.Join(*historyPath, filepath.FromSlash(name)), catalog.MaxEnvelopeBytes)
	})
	if err != nil {
		return err
	}
	if err := appendReferences(*referencePath, &refs); err != nil {
		return err
	}
	objects, err := readInventory(*inventoryPath)
	if err != nil {
		return err
	}
	preview, err := catalog.PreviewDistributionRetention(assetHistory, refs, objects, *recent)
	if err != nil {
		return err
	}
	out := struct {
		TimestampSHA256   string `json:"timestampSHA256"`
		TimestampRevision int64  `json:"timestampRevision"`
		TotalObjects      int    `json:"totalObjects"`
		catalog.DistributionRetentionPreview
	}{*activeHash, ledger.Revision, len(objects), preview}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(out)
}

func sum(raw []byte) string {
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}

func readRegular(location string, maximum int64) ([]byte, error) {
	info, err := os.Lstat(location)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maximum {
		return nil, errors.New("catalog-retention: invalid input file bounds")
	}
	return os.ReadFile(location)
}

func materializeLedger(dir string, files map[string][]byte) error {
	for name, raw := range files {
		if name == stateFile {
			continue
		}
		if name != path.Clean(name) || !publicDocument.MatchString(name) || len(raw) == 0 || int64(len(raw)) > catalog.MaxEnvelopeBytes {
			return errors.New("catalog-retention: invalid signed ledger file")
		}
		location := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(location), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(location, raw, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func verifyChannels(ctx context.Context, dir string, root []byte, ledger publishedLedger, state catalog.DistributionPublicationState) (catalog.DistributionRetentionReferenceSet, error) {
	var refs catalog.DistributionRetentionReferenceSet
	stamp, err := metadata.Timestamp().FromBytes(ledger.Files[timestamp])
	if err != nil || stamp.Signed.Version != ledger.Revision {
		return refs, errors.New("catalog-retention: ledger timestamp version differs")
	}
	targetBytes := ledger.Files[fmt.Sprintf("metadata/%d.targets.json", state.Revision)]
	targets, err := metadata.Targets().FromBytes(targetBytes)
	if err != nil {
		return refs, err
	}
	channels := 0
	for name, entry := range targets.Signed.Targets {
		if entry == nil || len(entry.Hashes["sha256"]) != sha256.Size {
			return refs, errors.New("catalog-retention: signed target digest is invalid")
		}
		digest := hex.EncodeToString(entry.Hashes["sha256"])
		channelTarget, isChannel := strings.CutPrefix(name, "channels/")
		if !isChannel {
			if state.ImmutableTargets[name] != digest {
				return refs, errors.New("catalog-retention: the protected history omits a live target")
			}
			continue
		}
		channel := strings.TrimSuffix(channelTarget, ".json")
		if state.ChannelDigests[channel] != digest {
			return refs, errors.New("catalog-retention: approved and signed channel digests differ")
		}
		index, err := catalog.VerifyDistributionRepository(ctx, dir, channel, root)
		if err != nil {
			return refs, err
		}
		if index.Revision != state.Revision || index.ChannelSHA256 != digest {
			return refs, errors.New("catalog-retention: signed active channel does not match the protected ledger")
		}
		for _, ref := range index.Index.Channel.Releases {
			refs.Releases = append(refs.Releases, ref.Release)
		}
		channels++
	}
	if channels == 0 || channels != len(state.ChannelDigests) {
		return refs, errors.New("catalog-retention: the active channel inventory is incomplete")
	}
	return refs, nil
}

func appendReferences(location string, refs *catalog.DistributionRetentionReferenceSet) error {
	raw, err := readRegular(location, catalog.MaxEnvelopeBytes)
	if err != nil {
		return err
	}
	var inventory referenceInventory
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&inventory) != nil || !errors.Is(decoder.Decode(new(json.RawMessage)), io.EOF) {
		return errors.New("catalog-retention: invalid reference inventory")
	}
	for _, group := range []*catalog.DistributionRetentionReferenceSet{
		inventory.Installed, inventory.InFlight, inventory.Recovery, inventory.PendingPublication, inventory.BuildInputs,
	} {
		if group == nil || group.Releases == nil || group.BlobSHA256 == nil {
			return errors.New("catalog-retention: each reference group must supply both release and blob lists, even if checked empty")
		}
		refs.Releases = append(refs.Releases, group.Releases...)
		refs.BlobSHA256 = append(refs.BlobSHA256, group.BlobSHA256...)
	}
	return nil
}

func readInventory(location string) ([]catalog.DistributionStoredObject, error) {
	raw, err := readRegular(location, 45<<20)
	if err != nil {
		return nil, err
	}
	var inventory struct {
		Contents              []catalog.DistributionStoredObject
		IsTruncated           bool
		NextToken             string
		NextContinuationToken string
	}
	if err := json.Unmarshal(raw, &inventory); err != nil || inventory.IsTruncated || inventory.NextToken != "" ||
		inventory.NextContinuationToken != "" || inventory.Contents == nil {
		return nil, errors.New("catalog-retention: a combined complete R2 inventory is required")
	}
	return inventory.Contents, nil
}
