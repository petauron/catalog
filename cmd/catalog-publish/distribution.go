package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/petauron/catalog/catalog"
)

func inspectDistribution(directory, rootPath string) error {
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("catalog-publish: invalid distribution inspect directory")
	}
	dirRoot, err := os.OpenRoot(directory)
	if err != nil {
		return errors.New("catalog-publish: invalid distribution inspect directory")
	}
	defer dirRoot.Close()
	root, err := os.ReadFile(rootPath)
	if err != nil {
		return err
	}
	read := func(name string) ([]byte, error) {
		fileInfo, err := dirRoot.Lstat(name)
		if err != nil || !fileInfo.Mode().IsRegular() || fileInfo.Size() <= 0 || fileInfo.Size() > catalog.MaxEnvelopeBytes {
			return nil, fmt.Errorf("catalog-publish: invalid distribution file %q", name)
		}
		return dirRoot.ReadFile(name)
	}
	snapshot, err := catalog.InspectDistributionSnapshot(root, read)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(snapshot)
}

func stageDistribution(input, source, renew, rootPath, previousPath, output string, revision uint64, keyFiles map[string]*string) error {
	if revision == 0 || revision > (1<<53)-1 {
		return errors.New("catalog-publish: a positive portable distribution revision is required")
	}
	previous := catalog.DistributionPublicationState{}
	if previousPath != "" {
		raw, err := os.ReadFile(previousPath)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &previous); err != nil {
			return err
		}
		if previous.Revision <= 0 || len(previous.ImmutableTargets) == 0 {
			return errors.New("catalog-publish: protected distribution history is incomplete")
		}
	}
	root, err := os.ReadFile(rootPath)
	if err != nil {
		return err
	}
	signers, err := loadRoleSigners(keyFiles)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Truncate(time.Second)
	expiry := catalog.DistributionExpiry{
		Targets:   now.Add(30 * 24 * time.Hour),
		Snapshot:  now.Add(7 * 24 * time.Hour),
		Timestamp: now.Add(24 * time.Hour),
	}
	var repository catalog.DistributionPublication
	switch {
	case renew != "":
		read := func(name string) ([]byte, error) {
			location := filepath.Join(renew, filepath.FromSlash(name))
			info, err := os.Lstat(location)
			if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > catalog.MaxEnvelopeBytes {
				return nil, fmt.Errorf("catalog-publish: invalid renewal file %q", name)
			}
			return os.ReadFile(location)
		}
		repository, err = catalog.BuildDistributionRenewal(root, read, int64(revision), previous, now, expiry, signers)
	default:
		var docs map[string][]byte
		if source == "" {
			docs, err = readDistributionDocuments(input)
		} else {
			var raw []byte
			raw, err = os.ReadFile(source)
			if err == nil {
				docs, err = catalog.CompileDistribution(raw)
			}
		}
		if err == nil {
			repository, err = catalog.BuildDistributionRepository(root, docs, int64(revision), previous, now, expiry, signers)
		}
	}
	if err != nil {
		return err
	}
	repository.Files["publication-state.json"], err = json.Marshal(repository.State)
	if err != nil {
		return err
	}
	if err := writeStagedFiles(output, repository.Files); err != nil {
		return err
	}
	fmt.Printf("Prepared distribution revision %d. Activate metadata/timestamp.json after verifying all immutable objects.\n", revision)
	return nil
}

func readDistributionDocuments(directory string) (map[string][]byte, error) {
	const maxDocuments = 4096
	const maxBytes = 32 << 20
	documents := make(map[string][]byte)
	var totalBytes int64
	err := filepath.WalkDir(directory, func(location string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || filepath.Ext(location) != ".json" || info.Size() <= 0 ||
			info.Size() > catalog.MaxEnvelopeBytes || totalBytes+info.Size() > maxBytes || len(documents) >= maxDocuments {
			return fmt.Errorf("catalog-publish: invalid distribution document %q", location)
		}
		name, err := filepath.Rel(directory, location)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(location)
		if err != nil {
			return err
		}
		totalBytes += int64(len(raw))
		if totalBytes > maxBytes {
			return errors.New("catalog-publish: distribution documents exceed total size limit")
		}
		documents[filepath.ToSlash(name)] = raw
		return nil
	})
	return documents, err
}
