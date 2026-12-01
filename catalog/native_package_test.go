package catalog

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/petauron/catalog/platform"
)

func TestNativePackageServiceCanUseExplicitDependency(t *testing.T) {
	var program bytes.Buffer
	header := elf.Header64{Machine: uint16(elf.EM_AARCH64), Type: uint16(elf.ET_EXEC), Version: 1, Ehsize: 64}
	copy(header.Ident[:], []byte{0x7f, 'E', 'L', 'F', byte(elf.ELFCLASS64), byte(elf.ELFDATA2LSB), 1})
	if err := binary.Write(&program, binary.LittleEndian, header); err != nil {
		t.Fatal(err)
	}
	archives := map[string][]byte{
		"app-package":   packageTestArchive(t, "app", program.Bytes(), true),
		"external-tool": packageTestArchive(t, "bin/tool", program.Bytes(), true),
	}
	target := platform.Target{OS: platform.Linux, Architecture: platform.ARM64}
	app := validCatalog().Apps[0]
	app.Images = nil
	for name, archive := range archives {
		digest := sha256.Sum256(archive)
		app.Artifacts = append(app.Artifacts, Artifact{
			Name: name, URL: "https://downloads.example.invalid/" + name,
			SHA256: hex.EncodeToString(digest[:]), Format: "tar.gz",
			OperatingSystem: target.OS, Architecture: target.Architecture,
		})
	}
	app.Runtime = &RuntimeSpec{
		Kind: "native", Version: NativePackageVersion,
		RequiredCapabilities: []string{"native-services", NativePackageCapability},
		NativeServices: &NativeServicesRuntime{
			Users: []string{"worker"},
			Package: &NativePackage{
				Artifact: "app-package", Bundle: "bundle",
				Dependencies: []NativeDependency{{
					Artifact: "external-tool", Version: "1.2.3",
					Files: []NativeDependencyFile{{Source: "bin/tool", Path: "tool", Executable: true}},
				}},
			},
			Services: []NativeService{
				{Name: "app", Start: "automatic", ManagedUser: "worker", Process: SystemdRuntime{Bundle: "bundle", Executable: "app"}},
				{Name: "tool", Start: "manual", ManagedUser: "worker", Process: SystemdRuntime{Bundle: "bundle", Executable: "tool"}},
			},
		},
	}
	load := func(a Artifact) ([]byte, error) { return archives[a.Name], nil }
	if got, err := AssembleNativePackage(app, target, load); err != nil || len(got) != 2 || got[1].Path != "tool" || !got[1].Executable {
		t.Fatalf("explicitly mapped dependency cannot be used as a service: %v", err)
	}
	for _, version := range []int{2, NativePackageVersion} {
		support := CheckRuntimeSupport(app, ExecutorSupport{Versions: map[string]int{"native": version}, Capabilities: app.Runtime.RequiredCapabilities})
		if support.Supported != (version == NativePackageVersion) {
			t.Fatalf("unexpected support for executor version %d: %v", version, support)
		}
	}
	app.Runtime.NativeServices.Services[1].Process.Executable = "bin/tool"
	if _, err := AssembleNativePackage(app, target, load); err == nil || !strings.Contains(err.Error(), "verified executable") {
		t.Fatalf("undeclared dependency destination allowed as service: %v", err)
	}
	app.Runtime.NativeServices.Services[1].Process.Executable = "tool"
	archives["external-tool"] = packageTestArchive(t, "bin/tool", []byte("changed archive"), false)
	if _, err := AssembleNativePackage(app, target, load); err == nil || !strings.Contains(err.Error(), "digest mismatch") {
		t.Fatalf("tampered dependency accepted: %v", err)
	}
}

func packageTestArchive(t *testing.T, name string, data []byte, executable bool) []byte {
	t.Helper()
	mode := int64(0644)
	if executable {
		mode = 0755
	}
	digest := sha256.Sum256(data)
	manifest, err := json.Marshal(nativeArchiveManifest{Files: []nativeArchiveMember{{
		Path: name, SHA256: hex.EncodeToString(digest[:]), Executable: executable,
	}}})
	if err != nil {
		t.Fatal(err)
	}
	var buffer bytes.Buffer
	zipped := gzip.NewWriter(&buffer)
	archive := tar.NewWriter(zipped)
	for _, file := range []struct {
		name string
		mode int64
		data []byte
	}{{nativeManifestPath, 0644, manifest}, {name, mode, data}} {
		if err := archive.WriteHeader(&tar.Header{Name: file.name, Mode: file.mode, Size: int64(len(file.data))}); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zipped.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
