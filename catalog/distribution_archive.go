package catalog

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
)

const VastPackageCapability = "vast-packages"

// VerifyNativePackageSource checks a compressed native input and its complete
// member inventory without changing its bytes.
func VerifyNativePackageSource(architecture, digest string, source []byte) error {
	if !validDistributionArchitecture(architecture) || !validDistributionSHA256(digest) {
		return errors.New("distribution: invalid native archive verification input")
	}
	_, err := readNativePackageArtifact(Artifact{Architecture: architecture, SHA256: digest}, func(Artifact) ([]byte, error) {
		return source, nil
	})
	return err
}

type distributionArchiveIdentity struct {
	Release      DistributionReleaseID `json:"release"`
	OS           string                `json:"os"`
	Architecture string                `json:"architecture"`
}

// PackageVast creates a deterministic .vast archive from a verified native
// package. It embeds the release identity and preserves each member's bytes,
// path and execution mode.
func PackageVast(output io.Writer, release DistributionReleaseID, architecture, sourceDigest string, source []byte) (resultErr error) {
	if _, err := release.Target(); err != nil || release.Revision == 0 || !validDistributionArchitecture(architecture) || !validDistributionSHA256(sourceDigest) {
		return errors.New("distribution: invalid Vastora package input")
	}
	members, err := readNativePackageArtifact(Artifact{SHA256: sourceDigest, Architecture: architecture}, func(Artifact) ([]byte, error) {
		return source, nil
	})
	if err != nil {
		return err
	}
	paths := make([]string, 0, len(members))
	for pathname := range members {
		paths = append(paths, pathname)
	}
	sort.Strings(paths)
	manifest := nativeArchiveManifest{
		Package: &distributionArchiveIdentity{Release: release, OS: "linux", Architecture: architecture},
		Files:   make([]nativeArchiveMember, 0, len(members)),
	}
	for _, pathname := range paths {
		m := members[pathname]
		manifest.Files = append(manifest.Files, nativeArchiveMember{
			Path: pathname, SHA256: distributionSHA256(m.Data), Executable: m.Executable,
		})
	}
	content, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	if len(content) > 1<<20 {
		return errors.New("distribution: Vastora package manifest exceeds size limit")
	}
	compressed := gzip.NewWriter(output)
	archive := tar.NewWriter(compressed)
	defer func() {
		resultErr = errors.Join(resultErr, archive.Close(), compressed.Close())
	}()
	if err := writeDistributionMember(archive, nativeManifestPath, content, false); err != nil {
		return err
	}
	for _, pathname := range paths {
		member := members[pathname]
		if err := writeDistributionMember(archive, pathname, member.Data, member.Executable); err != nil {
			return fmt.Errorf("distribution: archive member %q: %w", pathname, err)
		}
	}
	return nil
}

func writeDistributionMember(archive *tar.Writer, name string, data []byte, executable bool) error {
	mode := int64(0644)
	if executable {
		mode = 0755
	}
	if err := archive.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	_, err := archive.Write(data)
	return err
}
