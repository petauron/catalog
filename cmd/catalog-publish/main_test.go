package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/petauron/catalog/catalog"
	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
)

func TestSignerRequiresProtectedRegularPKCS8File(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	raw := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	path := filepath.Join(t.TempDir(), "signer.pem")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSigner(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSigner(path); err == nil {
		t.Fatal("world-readable signer accepted")
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	link := path + ".link"
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSigner(link); err == nil {
		t.Fatal("symlink signer accepted")
	}
	if err := os.WriteFile(path, append(raw, raw...), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSigner(path); err == nil {
		t.Fatal("multiple PEM blocks accepted")
	}
}

func TestPublicationRequiresExplicitBootstrapOrPreviousState(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"--root", "root.json", "--output", "out"},
		{"--root", "root.json", "--output", "out", "--bootstrap", "--previous", "previous.json"},
		{"--root", "root.json", "--output", "out", "--bootstrap", "--valid-for", "10000h"},
	} {
		if err := run(args); err == nil {
			t.Fatalf("invalid publication arguments accepted: %v", args)
		}
	}
}

func TestPublisherCLIProducesIndependentlyVerifiedUpgradeAndRetainsHistory(t *testing.T) {
	directory := t.TempDir()
	expires, err := time.Parse(time.RFC3339, catalog.OfficialLongLivedExpiry)
	if err != nil {
		t.Fatal(err)
	}
	root := metadata.Root(expires)
	root.Signed.ConsistentSnapshot = true
	var rootSigner signature.Signer
	args := []string{"--root", filepath.Join(directory, "root.json")}
	for _, role := range []string{"root", "targets", "snapshot", "timestamp"} {
		public, private, err := ed25519.GenerateKey(nil)
		if err != nil {
			t.Fatal(err)
		}
		key, err := metadata.KeyFromPublicKey(public)
		if err != nil {
			t.Fatal(err)
		}
		if err := root.Signed.AddKey(key, role); err != nil {
			t.Fatal(err)
		}
		if role == "root" {
			rootSigner, err = signature.LoadSigner(private, crypto.Hash(0))
			if err != nil {
				t.Fatal(err)
			}
			continue // The offline root private key never enters publisher files.
		}
		der, err := x509.MarshalPKCS8PrivateKey(private)
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(directory, role+".pem")
		if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0600); err != nil {
			t.Fatal(err)
		}
		args = append(args, "--"+role+"-keys", file)
	}
	if _, err := root.Sign(rootSigner); err != nil {
		t.Fatal(err)
	}
	rootBytes, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "root.json"), rootBytes, 0600); err != nil {
		t.Fatal(err)
	}
	payload, err := os.ReadFile("../../catalog/testdata/v4/valid-catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	value, err := catalog.ParseCatalog(payload)
	if err != nil {
		t.Fatal(err)
	}
	for _, app := range value.Apps {
		if app.ID != "glivela" {
			continue
		}
		scriptName, err := catalog.OfficialUITargetName(app.ID, app.Version)
		if err != nil {
			t.Fatal(err)
		}
		styleName, err := catalog.OfficialUIStylesheetTargetName(app.ID, app.Version)
		if err != nil {
			t.Fatal(err)
		}
		uiScript := filepath.Join(directory, scriptName)
		uiStyle := filepath.Join(directory, styleName)
		if err := os.WriteFile(uiScript, []byte("export const glivela = true;\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(uiStyle, []byte(".glivela{}\n"), 0600); err != nil {
			t.Fatal(err)
		}
		args = append(args, "--ui-bundle", uiScript, "--ui-style", uiStyle)
	}
	input := filepath.Join(directory, "catalog.json")
	writeCatalog := func() {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(input, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeCatalog()
	first := filepath.Join(directory, "r1")
	if err := run(append(append([]string{}, args...), "--catalog", input, "--revision", "1", "--bootstrap", "--output", first)); err != nil {
		t.Fatal(err)
	}
	initial, err := catalog.VerifyOfficialRepository(context.Background(), first, "stable", rootBytes)
	if err != nil || initial.State.Acceptance.Revision != 1 {
		t.Fatalf("first signed CLI publication failed independent verification: %v", err)
	}
	if got := initial.State.Acceptance.ExpiresAt.Format(time.RFC3339); got != catalog.OfficialLongLivedExpiry {
		t.Fatalf("signed catalog expires at %s", got)
	}
	appID, oldVersion, packageRevision := value.Apps[0].ID, value.Apps[0].Version, value.Apps[0].PackageRevision
	value.Apps[0].Version = "99.0.0"
	writeCatalog()
	second := filepath.Join(directory, "r2")
	if err := run(append(append([]string{}, args...), "--catalog", input, "--revision", "2", "--previous", filepath.Join(first, "publication-state.json"), "--history", filepath.Join(first, "manifest-history.json"), "--output", second)); err != nil {
		t.Fatal(err)
	}
	updated, err := catalog.VerifyOfficialRepository(context.Background(), second, "stable", rootBytes)
	if err != nil || updated.State.Acceptance.Revision != 2 || updated.Catalog.Apps[0].Version != "99.0.0" {
		t.Fatalf("independent app-version publication failed verification: %v", err)
	}
	var history catalog.OfficialManifestHistory
	raw, err := os.ReadFile(filepath.Join(second, "manifest-history.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &history); err != nil {
		t.Fatal(err)
	}
	if history[appID][catalog.PackageHistoryKey(oldVersion, packageRevision)] == "" || history[appID][catalog.PackageHistoryKey("99.0.0", packageRevision)] == "" {
		t.Fatal("publisher lost immutable history of an earlier app version")
	}
	value.Apps[0].Version = oldVersion
	value.Apps[0].Description.English += " changed under the old version"
	writeCatalog()
	if err := run(append(append([]string{}, args...), "--catalog", input, "--revision", "3", "--previous", filepath.Join(second, "publication-state.json"), "--history", filepath.Join(second, "manifest-history.json"), "--output", filepath.Join(directory, "rejected"))); err == nil {
		t.Fatal("publisher accepted replacement content for a historical app version")
	}
}

func makeDistributionTestKeys(t *testing.T, directory string) ([]byte, map[string][]signature.Signer, []string) {
	t.Helper()
	expires, err := time.Parse(time.RFC3339, catalog.OfficialLongLivedExpiry)
	if err != nil {
		t.Fatal(err)
	}
	root := metadata.Root(expires)
	root.Signed.Version = 2
	root.Signed.ConsistentSnapshot = true
	var rootSigner signature.Signer
	signers := map[string][]signature.Signer{}
	var keyArgs []string
	for _, role := range []string{"root", "targets", "snapshot", "timestamp"} {
		public, private, err := ed25519.GenerateKey(nil)
		if err != nil {
			t.Fatal(err)
		}
		key, err := metadata.KeyFromPublicKey(public)
		if err != nil {
			t.Fatal(err)
		}
		if err := root.Signed.AddKey(key, role); err != nil {
			t.Fatal(err)
		}
		signer, err := signature.LoadSigner(private, crypto.Hash(0))
		if err != nil {
			t.Fatal(err)
		}
		if role == "root" {
			rootSigner = signer
			continue
		}
		signers[role] = []signature.Signer{signer}
		der, err := x509.MarshalPKCS8PrivateKey(private)
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(directory, role+".pem")
		if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0600); err != nil {
			t.Fatal(err)
		}
		keyArgs = append(keyArgs, "--"+role+"-keys", file)
	}
	if _, err := root.Sign(rootSigner); err != nil {
		t.Fatal(err)
	}
	rootBytes, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "2.root.json"), rootBytes, 0600); err != nil {
		t.Fatal(err)
	}
	return rootBytes, signers, keyArgs
}

func captureStdoutRun(t *testing.T, args []string) ([]byte, error) {
	t.Helper()
	origStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	runErr := run(args)
	w.Close()
	os.Stdout = origStdout
	out, readErr := io.ReadAll(r)
	r.Close()
	if readErr != nil {
		t.Fatal(readErr)
	}
	return out, runErr
}

func TestDistributionInspectValidExpiredAndTampered(t *testing.T) {
	directory := t.TempDir()
	rootBytes, signers, keyArgs := makeDistributionTestKeys(t, directory)
	rootFile := filepath.Join(directory, "2.root.json")
	sourcePath := filepath.Join("..", "..", "catalog", "distribution.json")

	// 1. Stage revision 1 via CLI (--distribution-source) and inspect via --distribution-inspect.
	r1 := filepath.Join(directory, "r1")
	stageArgs := append([]string{"--distribution-source", sourcePath, "--root", rootFile, "--revision", "1", "--bootstrap", "--output", r1}, keyArgs...)
	if err := run(stageArgs); err != nil {
		t.Fatalf("stage r1: %v", err)
	}
	out, err := captureStdoutRun(t, []string{"--distribution-inspect", r1, "--root", rootFile})
	if err != nil {
		t.Fatalf("inspect r1 failed: %v", err)
	}
	var info catalog.DistributionSnapshotInfo
	if err := json.Unmarshal(out, &info); err != nil {
		t.Fatalf("decode inspect output: %v", err)
	}
	if info.TimestampVersion != 1 || info.SnapshotVersion != 1 || info.TargetRevision != 1 || info.State.Revision != 1 {
		t.Fatalf("unexpected inspect versions: %+v", info)
	}
	if _, err := time.Parse(time.RFC3339, info.TimestampExpires); err != nil {
		t.Fatalf("invalid timestampExpires %q: %v", info.TimestampExpires, err)
	}
	if info.State.ChannelDigests["stable"] == "" || len(info.State.ImmutableTargets) == 0 {
		t.Fatalf("incomplete inspected state: %+v", info.State)
	}

	// Reject incompatible inspect flags (e.g. signer keys or --output).
	if err := run([]string{"--distribution-inspect", r1, "--root", rootFile, "--output", filepath.Join(directory, "bad")}); err == nil {
		t.Fatal("expected inspect with --output to fail")
	}
	if err := run(append([]string{"--distribution-inspect", r1, "--root", rootFile}, keyArgs...)); err == nil {
		t.Fatal("expected inspect with signer keys to fail")
	}

	// 2. Stage timestamp-only renewal revision 2 and confirm TimestampVersion=2 while TargetRevision=1.
	r2 := filepath.Join(directory, "r2")
	prevPath := filepath.Join(directory, "previous.json")
	prevBytes, err := json.Marshal(info.State)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prevPath, prevBytes, 0600); err != nil {
		t.Fatal(err)
	}
	renewArgs := append([]string{"--distribution-renew", r1, "--root", rootFile, "--previous", prevPath, "--revision", "2", "--output", r2}, keyArgs...)
	if err := run(renewArgs); err != nil {
		t.Fatalf("renew r2: %v", err)
	}
	out2, err := captureStdoutRun(t, []string{"--distribution-inspect", r2, "--root", rootFile})
	if err != nil {
		t.Fatalf("inspect r2 failed: %v", err)
	}
	var info2 catalog.DistributionSnapshotInfo
	if err := json.Unmarshal(out2, &info2); err != nil {
		t.Fatalf("decode r2 inspect output: %v", err)
	}
	if info2.TimestampVersion != 2 || info2.SnapshotVersion != 1 || info2.TargetRevision != 1 || info2.State.Revision != 1 {
		t.Fatalf("unexpected renewed inspect versions: %+v", info2)
	}

	// 3. Expired-but-validly-signed snapshot is accepted for outage recovery.
	sourceRaw, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	docs, err := catalog.CompileDistribution(sourceRaw)
	if err != nil {
		t.Fatal(err)
	}
	pastNow := time.Now().UTC().Add(-72 * time.Hour).Truncate(time.Second)
	pastExpiry := catalog.DistributionExpiry{
		Timestamp: pastNow.Add(24 * time.Hour), // 48 hours ago (already expired!)
		Snapshot:  pastNow.Add(36 * time.Hour), // 36 hours ago (already expired!)
		Targets:   pastNow.Add(48 * time.Hour), // 24 hours ago (already expired!)
	}
	expiredPub, err := catalog.BuildDistributionRepository(rootBytes, docs, 5, catalog.DistributionPublicationState{}, pastNow, pastExpiry, signers)
	if err != nil {
		t.Fatalf("build expired repo: %v", err)
	}
	expiredDir := filepath.Join(directory, "expired")
	if err := writeStagedFiles(expiredDir, expiredPub.Files); err != nil {
		t.Fatal(err)
	}
	outExpired, err := captureStdoutRun(t, []string{"--distribution-inspect", expiredDir, "--root", rootFile})
	if err != nil {
		t.Fatalf("expired validly-signed snapshot should be accepted for recovery, got: %v", err)
	}
	var infoExpired catalog.DistributionSnapshotInfo
	if err := json.Unmarshal(outExpired, &infoExpired); err != nil {
		t.Fatal(err)
	}
	if infoExpired.TimestampVersion != 5 || infoExpired.TargetRevision != 5 || infoExpired.TimestampExpires != pastExpiry.Timestamp.Format(time.RFC3339) {
		t.Fatalf("unexpected expired inspect info: %+v", infoExpired)
	}

	// 4. Tampered signature is rejected.
	tamperedSigDir := filepath.Join(directory, "tampered-sig")
	tamperedSigFiles := make(map[string][]byte, len(expiredPub.Files))
	for k, v := range expiredPub.Files {
		tamperedSigFiles[k] = append([]byte(nil), v...)
	}
	var tsDoc map[string]any
	if err := json.Unmarshal(tamperedSigFiles["metadata/timestamp.json"], &tsDoc); err != nil {
		t.Fatal(err)
	}
	sigs := tsDoc["signatures"].([]any)
	firstSig := sigs[0].(map[string]any)
	sigHex := firstSig["sig"].(string)
	if sigHex[0] == 'a' {
		firstSig["sig"] = "b" + sigHex[1:]
	} else {
		firstSig["sig"] = "a" + sigHex[1:]
	}
	tamperedSigFiles["metadata/timestamp.json"], err = json.Marshal(tsDoc)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeStagedFiles(tamperedSigDir, tamperedSigFiles); err != nil {
		t.Fatal(err)
	}
	if _, err := captureStdoutRun(t, []string{"--distribution-inspect", tamperedSigDir, "--root", rootFile}); err == nil {
		t.Fatal("tampered timestamp signature was accepted")
	}

	// 5. Tampered target bytes are rejected.
	tamperedTargetDir := filepath.Join(directory, "tampered-target")
	tamperedTargetFiles := make(map[string][]byte, len(expiredPub.Files))
	tamperedOne := false
	for k, v := range expiredPub.Files {
		copyBytes := append([]byte(nil), v...)
		if !tamperedOne && bytes.HasPrefix([]byte(k), []byte("targets/channels/")) {
			copyBytes = append(copyBytes, ' ')
			tamperedOne = true
		}
		tamperedTargetFiles[k] = copyBytes
	}
	if !tamperedOne {
		t.Fatal("did not find channel target to tamper")
	}
	if err := writeStagedFiles(tamperedTargetDir, tamperedTargetFiles); err != nil {
		t.Fatal(err)
	}
	if _, err := captureStdoutRun(t, []string{"--distribution-inspect", tamperedTargetDir, "--root", rootFile}); err == nil {
		t.Fatal("tampered target bytes were accepted")
	}
}
