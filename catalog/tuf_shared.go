package catalog

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
)

func publicationRoot(rootBytes []byte, now, expiresAt time.Time) (*metadata.Metadata[metadata.RootType], error) {
	root, err := metadata.Root().FromBytes(rootBytes)
	if err != nil {
		return nil, err
	}
	if err := root.VerifyDelegate("root", root); err != nil {
		return nil, err
	}
	if !root.Signed.ConsistentSnapshot || !root.Signed.Expires.After(now) {
		return nil, errors.New("catalog: publication requires an unexpired consistent-snapshot root")
	}
	if root.Signed.Expires.Before(expiresAt) {
		return nil, errors.New("catalog: root expires before published catalog metadata")
	}
	// An online publication role must not share a key with the offline root.
	// Otherwise compromise of the routine publisher also permits trust rotation.
	rootKeys := make(map[string]bool)
	for _, key := range root.Signed.Roles["root"].KeyIDs {
		rootKeys[key] = true
	}
	for _, role := range []string{"targets", "snapshot", "timestamp"} {
		entry, ok := root.Signed.Roles[role]
		if !ok {
			return nil, fmt.Errorf("catalog: root is missing %s authorization", role)
		}
		for _, key := range entry.KeyIDs {
			if rootKeys[key] {
				return nil, errors.New("catalog: publication keys must be separate from root keys")
			}
		}
	}
	return root, nil
}

func officialMetaFile(version int64, raw []byte) *metadata.MetaFiles {
	hash := sha256.Sum256(raw)
	return &metadata.MetaFiles{Version: version, Length: int64(len(raw)), Hashes: metadata.Hashes{"sha256": hash[:]}}
}

func signOfficialRole[T metadata.Roles](root *metadata.Metadata[metadata.RootType], role string, value *metadata.Metadata[T], signers []signature.Signer) ([]byte, error) {
	for _, signer := range signers {
		if _, err := value.Sign(signer); err != nil {
			return nil, err
		}
	}
	if err := root.VerifyDelegate(role, value); err != nil {
		return nil, fmt.Errorf("catalog: unauthorized %s signing keys: %w", role, err)
	}
	return json.Marshal(value)
}

type officialTransport struct {
	ctx  context.Context
	base http.RoundTripper
}

func (t officialTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return t.base.RoundTrip(r.Clone(t.ctx))
}

type repositoryTransport struct{ directory string }

func (t repositoryTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Method != http.MethodGet || request.URL.Host != "catalog.invalid" || request.URL.Scheme != "https" || request.URL.RawQuery != "" {
		return nil, errors.New("catalog: unexpected staged repository request")
	}
	relative := strings.TrimPrefix(request.URL.Path, "/")
	if !filepath.IsLocal(relative) || strings.Contains(relative, "\\") {
		return nil, errors.New("catalog: invalid staged repository path")
	}
	location := t.directory
	for _, part := range strings.Split(relative, "/") {
		location = filepath.Join(location, part)
		info, err := os.Lstat(location)
		if os.IsNotExist(err) {
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(bytes.NewReader(nil)), Header: make(http.Header), Request: request}, nil
		}
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("catalog: invalid staged repository entry")
		}
	}
	info, err := os.Stat(location)
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxEnvelopeBytes {
		return nil, errors.New("catalog: invalid staged repository file")
	}
	raw, err := os.ReadFile(location)
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(raw)), ContentLength: int64(len(raw)), Header: make(http.Header), Request: request}, nil
}
