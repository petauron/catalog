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

func TestNativePackageStaticContentOnlyAndStandaloneRead(t *testing.T) {
	siteArchive := packageTestArchive(t, "site/index.html", []byte("<!doctype html>"), false)
	siteDigest := sha256.Sum256(siteArchive)
	target := platform.Target{OS: platform.Linux, Architecture: platform.ARM64}
	app := validCatalog().Apps[0]
	app.Images = nil
	app.Artifacts = []Artifact{{
		Name: "daylight", URL: "https://downloads.example.invalid/daylight-v1.0.0.tar.gz",
		SHA256: hex.EncodeToString(siteDigest[:]), Format: "tar.gz",
		OperatingSystem: target.OS, Architecture: target.Architecture,
	}}
	app.Runtime = &RuntimeSpec{
		Kind: "native", Version: NativePackageVersion,
		RequiredCapabilities: []string{"native-services", "shared-caddy", "shared-caddy-files", NativePackageCapability},
		NativeServices: &NativeServicesRuntime{
			Namespace: "daylight",
			Users:     []string{},
			Services:  []NativeService{},
			Package:   &NativePackage{Artifact: "daylight", Bundle: "site"},
		},
	}
	if err := ValidateRuntime(app); err != nil {
		t.Fatalf("content-only static native package rejected: %v", err)
	}
	files, err := AssembleNativePackage(app, target, func(Artifact) ([]byte, error) { return siteArchive, nil })
	if err != nil || len(files) != 1 || files[0].Path != "site/index.html" || files[0].Executable {
		t.Fatalf("unexpected static assembly result: %v, %v", files, err)
	}

	var program bytes.Buffer
	header := elf.Header64{Machine: uint16(elf.EM_AARCH64), Type: uint16(elf.ET_EXEC), Version: 1, Ehsize: 64}
	copy(header.Ident[:], []byte{0x7f, 'E', 'L', 'F', byte(elf.ELFCLASS64), byte(elf.ELFDATA2LSB), 1})
	if err := binary.Write(&program, binary.LittleEndian, header); err != nil {
		t.Fatal(err)
	}
	execArchive := packageTestArchive(t, "caddy", program.Bytes(), true)
	execDigest := sha256.Sum256(execArchive)
	appWithExec := app
	appWithExec.Artifacts = []Artifact{{
		Name: "daylight", URL: "https://downloads.example.invalid/daylight-v1.0.0.tar.gz",
		SHA256: hex.EncodeToString(execDigest[:]), Format: "tar.gz",
		OperatingSystem: target.OS, Architecture: target.Architecture,
	}}
	if _, err := AssembleNativePackage(appWithExec, target, func(Artifact) ([]byte, error) { return execArchive, nil }); err == nil || !strings.Contains(err.Error(), "cannot contain executable") {
		t.Fatalf("executable member in content-only package was accepted: %v", err)
	}

	app.Runtime.RequiredCapabilities = []string{"native-services", NativePackageCapability}
	if err := ValidateRuntime(app); err == nil {
		t.Fatal("zero-service package accepted without shared-caddy-files capability")
	}

	caddyArchive := execArchive
	caddyDigest := execDigest
	caddyArtifact := Artifact{
		Name: "caddy", URL: "https://downloads.example.invalid/caddy.tar.gz",
		SHA256: hex.EncodeToString(caddyDigest[:]), Format: "tar.gz",
		OperatingSystem: platform.Linux, Architecture: platform.ARM64,
	}
	got, err := ReadNativePackage(caddyArtifact, func(Artifact) ([]byte, error) { return caddyArchive, nil })
	if err != nil || len(got) != 1 || got[0].Path != "caddy" || !got[0].Executable {
		t.Fatalf("standalone ReadNativePackage failed: %v, %v", got, err)
	}
	caddyArtifact.Architecture = platform.AMD64
	if _, err := ReadNativePackage(caddyArtifact, func(Artifact) ([]byte, error) { return caddyArchive, nil }); err == nil {
		t.Fatal("wrong-architecture standalone archive accepted")
	}
	loaded := false
	failLoad := func(Artifact) ([]byte, error) { loaded = true; return caddyArchive, nil }
	for _, bad := range []Artifact{
		{Name: "caddy", OperatingSystem: "darwin", Architecture: "arm64", Format: "tar.gz", SHA256: hex.EncodeToString(caddyDigest[:])},
		{Name: "caddy", OperatingSystem: "linux", Architecture: "arm64", Format: "raw", SHA256: hex.EncodeToString(caddyDigest[:])},
		{Name: "caddy", OperatingSystem: "linux", Architecture: "arm64", Format: "tar.gz", StripComponents: 1, SHA256: hex.EncodeToString(caddyDigest[:])},
		{Name: "caddy", OperatingSystem: "linux", Architecture: "arm64", Format: "tar.gz", SHA256: "not-a-digest"},
	} {
		loaded = false
		if _, err := ReadNativePackage(bad, failLoad); err == nil || loaded {
			t.Fatalf("invalid metadata %+v was not rejected before load (err=%v, loaded=%v)", bad, err, loaded)
		}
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
