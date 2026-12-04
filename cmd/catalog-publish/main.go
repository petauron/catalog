// catalog-publish builds a signed immutable distribution repository for separate publication.
package main

import (
	"crypto"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sigstore/sigstore/pkg/signature"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	f := flag.NewFlagSet("catalog-publish", flag.ContinueOnError)
	distributionInput := f.String("distribution-input", "", "reviewed content-addressed target directory")
	distributionSource := f.String("distribution-source", "", "reviewed content-addressed release source JSON")
	distributionRenew := f.String("distribution-renew", "", "previous published distribution repository to renew")
	distributionInspect := f.String("distribution-inspect", "", "published distribution repository directory to verify and inspect")
	rootPath := f.String("root", "", "independently approved root JSON")
	previousPath := f.String("previous", "", "previous accepted publication state JSON")
	bootstrap := f.Bool("bootstrap", false, "explicit first publication; incompatible with --previous")
	revision := f.Uint64("revision", 0, "strictly increasing publication revision")
	output := f.String("output", "", "new output directory; must not exist")
	keyFiles := map[string]*string{}
	for _, role := range []string{"targets", "snapshot", "timestamp"} {
		keyFiles[role] = f.String(role+"-keys", "", "comma-separated protected PKCS8 Ed25519 key files")
	}
	if err := f.Parse(args); err != nil {
		return err
	}
	if *distributionInspect != "" {
		if f.NArg() != 0 || *rootPath == "" || *output != "" || *bootstrap || *previousPath != "" ||
			*distributionInput != "" || *distributionSource != "" || *distributionRenew != "" || *revision != 0 {
			return errors.New("catalog-publish: distribution inspect requires only --distribution-inspect and --root")
		}
		for _, path := range keyFiles {
			if *path != "" {
				return errors.New("catalog-publish: distribution inspect does not accept signer keys")
			}
		}
		return inspectDistribution(*distributionInspect, *rootPath)
	}
	distributionModes := 0
	for _, mode := range []string{*distributionInput, *distributionSource, *distributionRenew} {
		if mode != "" {
			distributionModes++
		}
	}
	if distributionModes == 0 {
		return errors.New("catalog-publish: one of --distribution-input, --distribution-source, --distribution-renew, or --distribution-inspect is required")
	}
	if distributionModes != 1 {
		return errors.New("catalog-publish: choose exactly one of --distribution-input, --distribution-source, or --distribution-renew")
	}
	if f.NArg() != 0 || *output == "" || *rootPath == "" || *bootstrap == (*previousPath != "") {
		return errors.New("catalog-publish: root, new output, and exactly one of bootstrap/previous are required")
	}
	if *distributionRenew != "" && *previousPath == "" {
		return errors.New("catalog-publish: --distribution-renew requires --previous")
	}
	return stageDistribution(*distributionInput, *distributionSource, *distributionRenew, *rootPath, *previousPath, *output, *revision, keyFiles)
}

func writeStagedFiles(output string, files map[string][]byte) error {
	if err := os.Mkdir(output, 0700); err != nil {
		return err
	}
	for name, raw := range files {
		path := filepath.Join(output, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			return err
		}
	}
	return nil
}

func loadRoleSigners(keyFiles map[string]*string) (map[string][]signature.Signer, error) {
	signers := map[string][]signature.Signer{}
	for role, paths := range keyFiles {
		for _, path := range strings.Split(*paths, ",") {
			signer, err := loadSigner(path)
			if err != nil {
				return nil, fmt.Errorf("catalog-publish: could not load protected %s signer", role)
			}
			signers[role] = append(signers[role], signer)
		}
	}
	return signers, nil
}

func loadSigner(path string) (signature.Signer, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("invalid key file permissions")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	defer clear(raw)
	block, rest := pem.Decode(raw)
	if block == nil || block.Type != "PRIVATE KEY" || len(strings.TrimSpace(string(rest))) != 0 {
		return nil, errors.New("invalid PKCS8 PEM")
	}
	defer clear(block.Bytes)
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	private, ok := key.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("expected Ed25519 key")
	}
	return signature.LoadSigner(private, crypto.Hash(0))
}
