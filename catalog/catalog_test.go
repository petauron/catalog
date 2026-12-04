package catalog

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func validCatalog() Catalog {
	return Catalog{
		SchemaVersion: SchemaVersion,
		GeneratedAt:   time.Date(2026, 8, 15, 0, 0, 0, 0, time.UTC),
		Apps: []AppManifest{{
			ID:              "cpa",
			Version:         "1.0.0",
			PackageRevision: 1,
			Runtime:         &RuntimeSpec{Kind: "docker", Version: 1, Docker: &DockerRuntime{Containers: []Container{{Name: "main", Image: "api"}}}},
			Name:            LocalizedText{English: "CPA", SimplifiedChinese: "CPA"},
			Description:     LocalizedText{English: "Proxy API", SimplifiedChinese: "代理 API"},
			License:         "Apache-2.0",
			Images:          []Image{{Name: "api", Reference: "example.invalid/cpa@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}},
			Config: []ConfigField{{
				Key:         "tunnel_token",
				Type:        "string",
				Label:       LocalizedText{English: "Tunnel token", SimplifiedChinese: "隧道令牌"},
				Description: LocalizedText{English: "Optional", SimplifiedChinese: "可选"},
				Secret:      true,
			}},
		}},
	}
}

func TestSignVerifyAndTamperDetection(t *testing.T) {
	t.Parallel()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := MarshalCatalog(validCatalog())
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := Sign("test-key", privateKey, payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Verify(envelope, publicKey); err != nil {
		t.Fatal(err)
	}
	tamperedPayload, err := base64.RawURLEncoding.DecodeString(envelope.Payload)
	if err != nil {
		t.Fatal(err)
	}
	tamperedPayload[len(tamperedPayload)-2] ^= 1
	envelope.Payload = base64.RawURLEncoding.EncodeToString(tamperedPayload)
	if _, _, err := Verify(envelope, publicKey); err == nil {
		t.Fatal("expected one changed payload byte to invalidate the signature")
	}
}

func TestPortableCatalogFixtures(t *testing.T) {
	t.Parallel()
	valid, err := os.ReadFile(filepath.Join("testdata", "v4", "valid-catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseCatalog(valid); err != nil {
		t.Fatalf("portable valid fixture was rejected: %v", err)
	}
	additionalValid, err := filepath.Glob(filepath.Join("testdata", "v4", "valid", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(additionalValid) == 0 {
		t.Fatal("additional portable valid fixtures are missing")
	}
	for _, path := range additionalValid {
		path := path
		t.Run("valid-"+filepath.Base(path), func(t *testing.T) {
			t.Parallel()
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ParseCatalog(raw); err != nil {
				t.Fatalf("valid portable fixture was rejected: %v", err)
			}
		})
	}
	invalid, err := filepath.Glob(filepath.Join("testdata", "v4", "invalid", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(invalid) == 0 {
		t.Fatal("portable invalid fixtures are missing")
	}
	for _, path := range invalid {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ParseCatalog(raw); err == nil {
				t.Fatal("invalid portable fixture was accepted")
			}
		})
	}
}

func TestPortableContractCaseMatrix(t *testing.T) {
	t.Parallel()
	type contractCase struct {
		Value string `json:"value"`
		Valid bool   `json:"valid"`
	}
	var cases struct {
		Versions        []contractCase `json:"versions"`
		ImageReferences []contractCase `json:"imageReferences"`
		GeneratedAt     []contractCase `json:"generatedAt"`
		KeyIDs          []contractCase `json:"keyIds"`
	}
	rawCases, err := os.ReadFile(filepath.Join("testdata", "v4", "contract-cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(rawCases, &cases); err != nil {
		t.Fatal(err)
	}
	baseCatalog, err := os.ReadFile(filepath.Join("testdata", "v4", "valid-catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	checkCatalogCases := func(name string, values []contractCase, mutate func(map[string]any, string)) {
		t.Helper()
		for index, test := range values {
			t.Run(fmt.Sprintf("%s-%02d", name, index), func(t *testing.T) {
				var value map[string]any
				if err := json.Unmarshal(baseCatalog, &value); err != nil {
					t.Fatal(err)
				}
				mutate(value, test.Value)
				raw, err := json.Marshal(value)
				if err != nil {
					t.Fatal(err)
				}
				_, parseErr := ParseCatalog(raw)
				if (parseErr == nil) != test.Valid {
					t.Fatalf("value %q valid=%t error=%v", test.Value, test.Valid, parseErr)
				}
			})
		}
	}
	checkCatalogCases("version", cases.Versions, func(value map[string]any, candidate string) {
		value["apps"].([]any)[0].(map[string]any)["version"] = candidate
	})
	checkCatalogCases("image-reference", cases.ImageReferences, func(value map[string]any, candidate string) {
		value["apps"].([]any)[0].(map[string]any)["images"].([]any)[0].(map[string]any)["reference"] = candidate
	})
	checkCatalogCases("generated-at", cases.GeneratedAt, func(value map[string]any, candidate string) {
		value["generatedAt"] = candidate
	})

	baseEnvelope, err := os.ReadFile(filepath.Join("testdata", "v4", "valid-envelope.json"))
	if err != nil {
		t.Fatal(err)
	}
	publicKeyValue, err := os.ReadFile(filepath.Join("testdata", "v4", "catalog-signing-public.key"))
	if err != nil {
		t.Fatal(err)
	}
	publicKey, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(string(publicKeyValue)))
	if err != nil {
		t.Fatal(err)
	}
	_, signingKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for index, test := range cases.KeyIDs {
		t.Run(fmt.Sprintf("key-id-%02d", index), func(t *testing.T) {
			var value map[string]any
			if err := json.Unmarshal(baseEnvelope, &value); err != nil {
				t.Fatal(err)
			}
			value["keyId"] = test.Value
			raw, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			parsed, parseErr := ParseEnvelope(raw)
			if (parseErr == nil) != test.Valid {
				t.Fatalf("ParseEnvelope keyId %q valid=%t error=%v", test.Value, test.Valid, parseErr)
			}
			var unchecked Envelope
			if err := json.Unmarshal(raw, &unchecked); err != nil {
				t.Fatal(err)
			}
			_, _, verifyErr := Verify(unchecked, ed25519.PublicKey(publicKey))
			if (verifyErr == nil) != test.Valid {
				t.Fatalf("Verify keyId %q valid=%t error=%v", test.Value, test.Valid, verifyErr)
			}
			if test.Valid {
				if _, err := MarshalEnvelope(parsed); err != nil {
					t.Fatalf("MarshalEnvelope rejected keyId %q: %v", test.Value, err)
				}
			} else if _, err := MarshalEnvelope(unchecked); err == nil {
				t.Fatalf("MarshalEnvelope accepted keyId %q", test.Value)
			}
			_, signErr := Sign(test.Value, signingKey, baseCatalog)
			if (signErr == nil) != test.Valid {
				t.Fatalf("Sign keyId %q valid=%t error=%v", test.Value, test.Valid, signErr)
			}
		})
	}
}

func TestOfficialCatalogMatchesCurrentContract(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("testdata", "v4", "valid-catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseCatalog(raw); err != nil {
		t.Fatalf("official catalog was rejected: %v", err)
	}
}

func TestSecretDefaultIsRejected(t *testing.T) {
	t.Parallel()
	catalog := validCatalog()
	value := json.RawMessage(`"not allowed"`)
	catalog.Apps[0].Config[0].Default = &value
	if err := ValidateCatalog(catalog); err == nil {
		t.Fatal("expected secret default validation failure")
	}
}

func TestConfigDefaultMustMatchDeclaredType(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		fieldType string
		value     string
	}{
		{fieldType: "string", value: `true`},
		{fieldType: "boolean", value: `"true"`},
		{fieldType: "integer", value: `1.5`},
		{fieldType: "integer", value: `"1"`},
		{fieldType: "string", value: `null`},
	} {
		test := test
		t.Run(test.fieldType+"-"+test.value, func(t *testing.T) {
			t.Parallel()
			c := validCatalog()
			c.Apps[0].Config[0].Secret = false
			c.Apps[0].Config[0].Type = test.fieldType
			value := json.RawMessage(test.value)
			c.Apps[0].Config[0].Default = &value
			if err := ValidateCatalog(c); err == nil {
				t.Fatal("mismatched config default was accepted")
			}
		})
	}
}

func TestPortableIntegerDefaults(t *testing.T) {
	t.Parallel()
	for _, value := range []string{`1`, `1.0`, `1e0`, `-9007199254740991`, `9007199254740991`} {
		value := value
		t.Run(value, func(t *testing.T) {
			t.Parallel()
			c := validCatalog()
			c.Apps[0].Config[0].Secret = false
			c.Apps[0].Config[0].Type = "integer"
			defaultValue := json.RawMessage(value)
			c.Apps[0].Config[0].Default = &defaultValue
			if err := ValidateCatalog(c); err != nil {
				t.Fatalf("portable integer default was rejected: %v", err)
			}
		})
	}
	for _, value := range []string{`1.5`, `9007199254740992`, `-9007199254740992`} {
		value := value
		t.Run("reject-"+value, func(t *testing.T) {
			t.Parallel()
			c := validCatalog()
			c.Apps[0].Config[0].Secret = false
			c.Apps[0].Config[0].Type = "integer"
			defaultValue := json.RawMessage(value)
			c.Apps[0].Config[0].Default = &defaultValue
			if err := ValidateCatalog(c); err == nil {
				t.Fatal("non-portable integer default was accepted")
			}
		})
	}
}

func TestCanonicalAppManifestNormalizesEquivalentDefaults(t *testing.T) {
	t.Parallel()
	value := validCatalog().Apps[0]
	value.Version = "1.0.0"
	value.Config[0].Secret = false
	value.Config[0].Type = "integer"
	integerDefault := json.RawMessage(`1e0`)
	value.Config[0].Default = &integerDefault

	canonical, err := CanonicalAppManifest(value)
	if err != nil {
		t.Fatal(err)
	}
	if canonical.Version != "1.0.0" || canonical.Config[0].Default == nil || string(*canonical.Config[0].Default) != "1" {
		t.Fatalf("canonical manifest version=%q default=%s", canonical.Version, canonical.Config[0].Default)
	}
	if value.Version != "1.0.0" || string(*value.Config[0].Default) != "1e0" {
		t.Fatalf("canonicalization mutated input: version=%q default=%s", value.Version, value.Config[0].Default)
	}

	value.Config[0].Type = "string"
	stringDefault := json.RawMessage(`"\u0061"`)
	value.Config[0].Default = &stringDefault
	canonical, err = CanonicalAppManifest(value)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(*canonical.Config[0].Default); got != `"a"` {
		t.Fatalf("canonical string default = %s", got)
	}
}

func TestAppAndImageIDsMayStartWithDigits(t *testing.T) {
	t.Parallel()
	catalog := validCatalog()
	catalog.Apps[0].ID = "3x-ui"
	catalog.Apps[0].Images[0].Name = "3x-ui"
	catalog.Apps[0].Runtime.Docker.Containers[0].Image = "3x-ui"
	if err := ValidateCatalog(catalog); err != nil {
		t.Fatalf("expected numeric-leading identifiers to be valid: %v", err)
	}
}

func TestNativeArtifactsArePlatformPinned(t *testing.T) {
	t.Parallel()
	c := validCatalog()
	c.Apps[0].Images = nil
	c.Apps[0].Runtime = &RuntimeSpec{Kind: "systemd", Version: 1, Systemd: &SystemdRuntime{Artifact: "komari-agent", Executable: "komari-agent", Files: []ArtifactFile{{Path: "komari-agent", Executable: true}}}}
	c.Apps[0].Artifacts = []Artifact{{
		Name: "komari-agent", OperatingSystem: "linux", Architecture: "arm64",
		URL:    "https://github.com/komari-monitor/komari-agent/releases/download/1.2.60/komari-agent-linux-arm64",
		SHA256: "8d98966365848435f756d00435b42654d56557f5f783c4b16ba83ed413038007",
	}}
	if err := ValidateCatalog(c); err != nil {
		t.Fatalf("expected a pinned native artifact to be valid: %v", err)
	}
	validURL := c.Apps[0].Artifacts[0].URL
	for _, invalidURL := range []string{validURL + "?latest=1", validURL + "#download", validURL + "?", validURL + "#", " " + validURL, validURL + " "} {
		c.Apps[0].Artifacts[0].URL = invalidURL
		if err := ValidateCatalog(c); err == nil {
			t.Fatalf("expected artifact URL %q to be rejected", invalidURL)
		}
	}
	c.Apps[0].Artifacts[0].URL = validURL
	c.Apps[0].Artifacts[0].OperatingSystem = " linux"
	if err := ValidateCatalog(c); err == nil {
		t.Fatal("expected a non-canonical artifact platform to be rejected")
	}
}

func TestHomepageMustReferenceADeclaredService(t *testing.T) {
	t.Parallel()
	catalog := validCatalog()
	catalog.Apps[0].Homepage = &Homepage{Service: "manager", Path: "/"}
	if err := ValidateCatalog(catalog); err == nil {
		t.Fatal("expected unknown homepage service validation failure")
	}
	catalog.Apps[0].Services = []Service{{Name: "manager", Protocol: "http", ContainerPort: 8080, DefaultHostPort: 8080}}
	if err := ValidateCatalog(catalog); err != nil {
		t.Fatalf("expected declared homepage service to be valid: %v", err)
	}
	catalog.Apps[0].Homepage.Path = "https://example.invalid/"
	if err := ValidateCatalog(catalog); err == nil {
		t.Fatal("expected absolute homepage URL validation failure")
	}
}

func TestHealthPathMustBeAPlainAbsolutePath(t *testing.T) {
	t.Parallel()
	catalog := validCatalog()
	catalog.Apps[0].Services = []Service{{Name: "manager", Protocol: "http", ContainerPort: 8080, DefaultHostPort: 8080, HealthPath: "/healthz"}}
	if err := ValidateCatalog(catalog); err != nil {
		t.Fatalf("expected plain health path to be valid: %v", err)
	}
	for _, path := range []string{"healthz", "//example.invalid/", "/healthz?token=secret", "/healthz#fragment"} {
		catalog.Apps[0].Services[0].HealthPath = path
		if err := ValidateCatalog(catalog); err == nil {
			t.Fatalf("expected health path %q to be rejected", path)
		}
	}
}

func TestServiceHasOneHostPortSource(t *testing.T) {
	t.Parallel()
	c := validCatalog()
	c.Apps[0].Config = append(c.Apps[0].Config, ConfigField{
		Key: "listen_port", Type: "integer",
		Label:       LocalizedText{English: "Listen port", SimplifiedChinese: "监听端口"},
		Description: LocalizedText{English: "Port", SimplifiedChinese: "端口"},
	})
	c.Apps[0].Services = []Service{{Name: "manager", Protocol: "http", ContainerPort: 8080, DefaultHostPort: 8080, HostPortField: "listen_port"}}
	if err := ValidateCatalog(c); err == nil {
		t.Fatal("service with two host port sources was accepted")
	}
}

func TestConfigFieldOptionsValidationAndV5RoundTrip(t *testing.T) {
	t.Parallel()
	rawDefault := json.RawMessage(`"sugar-glider"`)
	base := validCatalog()
	base.Apps[0].Config = append(base.Apps[0].Config, ConfigField{
		Key:         "site",
		Type:        "string",
		Label:       LocalizedText{English: "Site", SimplifiedChinese: "站点"},
		Description: LocalizedText{English: "Static site theme", SimplifiedChinese: "静态站点主题"},
		Default:     &rawDefault,
	})
	hashWithoutOptions, err := DeploymentIdentitySHA256(base.Apps[0])
	if err != nil {
		t.Fatalf("DeploymentIdentitySHA256 without options: %v", err)
	}

	withOptions := base
	withOptions.Apps = append([]AppManifest(nil), base.Apps...)
	withOptions.Apps[0].Config = append([]ConfigField(nil), base.Apps[0].Config...)
	withOptions.Apps[0].Config[1].Options = []ConfigOption{
		{Value: "sugar-glider", Label: LocalizedText{English: "Sugar Glider Club", SimplifiedChinese: "蜜袋鼯俱乐部"}},
		{Value: "botanical-press", Label: LocalizedText{English: "Botanical Press", SimplifiedChinese: "植物志馆"}},
	}
	if err := ValidateCatalog(withOptions); err != nil {
		t.Fatalf("valid config options rejected: %v", err)
	}
	hashWithOptions, err := DeploymentIdentitySHA256(withOptions.Apps[0])
	if err != nil {
		t.Fatalf("DeploymentIdentitySHA256 with options: %v", err)
	}
	if hashWithoutOptions != hashWithOptions {
		t.Fatalf("options changed deployment identity: %s != %s", hashWithoutOptions, hashWithOptions)
	}

	v5, err := CompileDirectoryV5(withOptions)
	if err != nil {
		t.Fatalf("CompileDirectoryV5 with options: %v", err)
	}
	v5Bytes, err := json.Marshal(v5)
	if err != nil {
		t.Fatalf("marshal v5: %v", err)
	}
	parsedV5, err := parseCatalogV5(v5Bytes)
	if err != nil {
		t.Fatalf("parseCatalogV5 with options: %v", err)
	}
	if len(parsedV5.Apps) != 1 || len(parsedV5.Apps[0].Config[1].Options) != 2 || parsedV5.Apps[0].Config[1].Options[1].Value != "botanical-press" {
		t.Fatalf("options did not round-trip through DirectoryV5: %+v", parsedV5.Apps[0].Config[1].Options)
	}

	// Empty options array in JSON must be rejected in both v4 and v5.
	emptyV4 := strings.Replace(string(mustMarshalCatalog(t, base)), `"default":"sugar-glider"`, `"default":"sugar-glider","options":[]`, 1)
	if _, err := ParseCatalog([]byte(emptyV4)); err == nil {
		t.Fatal("ParseCatalog accepted empty options array")
	}
	emptyV5 := strings.Replace(string(v5Bytes), `"options":[{"value":"sugar-glider","label":{"en":"Sugar Glider Club","zh-CN":"蜜袋鼯俱乐部"}},{"value":"botanical-press","label":{"en":"Botanical Press","zh-CN":"植物志馆"}}]`, `"options":[]`, 1)
	if _, err := parseCatalogV5([]byte(emptyV5)); err == nil {
		t.Fatal("parseCatalogV5 accepted empty options array")
	}

	// Negative validation cases.
	badCases := []struct {
		name  string
		field ConfigField
	}{
		{
			name: "non-string field",
			field: ConfigField{
				Key: "count", Type: "integer",
				Label:       LocalizedText{English: "Count", SimplifiedChinese: "数量"},
				Description: LocalizedText{English: "Count", SimplifiedChinese: "数量"},
				Options:     []ConfigOption{{Value: "1", Label: LocalizedText{English: "One", SimplifiedChinese: "一"}}},
			},
		},
		{
			name: "secret field",
			field: ConfigField{
				Key: "token", Type: "string", Secret: true,
				Label:       LocalizedText{English: "Token", SimplifiedChinese: "令牌"},
				Description: LocalizedText{English: "Token", SimplifiedChinese: "令牌"},
				Options:     []ConfigOption{{Value: "a", Label: LocalizedText{English: "A", SimplifiedChinese: "A"}}},
			},
		},
		{
			name: "duplicate values",
			field: ConfigField{
				Key: "theme", Type: "string",
				Label:       LocalizedText{English: "Theme", SimplifiedChinese: "主题"},
				Description: LocalizedText{English: "Theme", SimplifiedChinese: "主题"},
				Options: []ConfigOption{
					{Value: "a", Label: LocalizedText{English: "A", SimplifiedChinese: "A"}},
					{Value: "a", Label: LocalizedText{English: "B", SimplifiedChinese: "B"}},
				},
			},
		},
		{
			name: "default not in options",
			field: ConfigField{
				Key: "theme", Type: "string", Default: &rawDefault,
				Label:       LocalizedText{English: "Theme", SimplifiedChinese: "主题"},
				Description: LocalizedText{English: "Theme", SimplifiedChinese: "主题"},
				Options:     []ConfigOption{{Value: "other", Label: LocalizedText{English: "Other", SimplifiedChinese: "其他"}}},
			},
		},
		{
			name: "control character in value",
			field: ConfigField{
				Key: "theme", Type: "string",
				Label:       LocalizedText{English: "Theme", SimplifiedChinese: "主题"},
				Description: LocalizedText{English: "Theme", SimplifiedChinese: "主题"},
				Options:     []ConfigOption{{Value: "bad\nvalue", Label: LocalizedText{English: "Bad", SimplifiedChinese: "坏"}}},
			},
		},
		{
			name: "missing localized label",
			field: ConfigField{
				Key: "theme", Type: "string",
				Label:       LocalizedText{English: "Theme", SimplifiedChinese: "主题"},
				Description: LocalizedText{English: "Theme", SimplifiedChinese: "主题"},
				Options:     []ConfigOption{{Value: "good", Label: LocalizedText{English: "Good", SimplifiedChinese: ""}}},
			},
		},
	}
	for _, tc := range badCases {
		c := validCatalog()
		c.Apps[0].Config = append(c.Apps[0].Config, tc.field)
		if err := ValidateCatalog(c); err == nil {
			t.Fatalf("expected %s to be rejected", tc.name)
		}
	}

	// Distribution projection must clone options and reject empty options slices.
	distID := DistributionReleaseID{Component: "cpa", Version: "v1.0.0", Revision: 1}
	distIndex := DistributionIndex{
		Channel: DistributionChannel{
			Name:     "stable",
			Releases: []DistributionReleaseRef{{Release: distID}},
			Presentation: map[string]DistributionPresentation{
				"cpa": {
					Name:        LocalizedText{English: "CPA", SimplifiedChinese: "CPA"},
					Description: LocalizedText{English: "Proxy", SimplifiedChinese: "代理"},
					License:     "Apache-2.0",
					Settings: map[string]DistributionSettingText{
						"site": {
							Label:       LocalizedText{English: "Site", SimplifiedChinese: "站点"},
							Description: LocalizedText{English: "Theme", SimplifiedChinese: "主题"},
							Options: []ConfigOption{
								{Value: "sugar-glider", Label: LocalizedText{English: "Sugar Glider", SimplifiedChinese: "蜜袋鼯"}},
							},
						},
					},
				},
			},
		},
		Releases: map[DistributionReleaseID]DistributionRelease{
			distID: {
				ID:     distID,
				Kind:   DistributionContainer,
				Images: []Image{{Name: "api", Reference: "example.invalid/cpa@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}},
				Deployment: &DistributionDeployment{
					Runtime: &RuntimeSpec{Kind: "docker", Version: 1, Docker: &DockerRuntime{Containers: []Container{{Name: "main", Image: "api"}}}},
					Settings: []DistributionSetting{
						{Key: "site", Type: "string", Default: &rawDefault},
					},
				},
			},
		},
	}
	projected, err := distIndex.Applications("https://downloads.example.invalid")
	if err != nil {
		t.Fatalf("DistributionIndex.Applications with options: %v", err)
	}
	if len(projected) != 1 || len(projected[0].Config[0].Options) != 1 || projected[0].Config[0].Options[0].Value != "sugar-glider" {
		t.Fatalf("unexpected projected options: %+v", projected)
	}
	projected[0].Config[0].Options[0].Value = "mutated"
	if distIndex.Channel.Presentation["cpa"].Settings["site"].Options[0].Value != "sugar-glider" {
		t.Fatal("mutating projected AppManifest options aliased DistributionIndex presentation")
	}
	emptyPresentation := distIndex.Channel.Presentation["cpa"]
	emptyPresentation.Settings = map[string]DistributionSettingText{
		"site": {
			Label:       LocalizedText{English: "Site", SimplifiedChinese: "站点"},
			Description: LocalizedText{English: "Theme", SimplifiedChinese: "主题"},
			Options:     []ConfigOption{},
		},
	}
	distIndex.Channel.Presentation["cpa"] = emptyPresentation
	if _, err := distIndex.Applications("https://downloads.example.invalid"); err == nil {
		t.Fatal("DistributionIndex.Applications accepted empty options slice")
	}
}

func mustMarshalCatalog(t *testing.T, c Catalog) []byte {
	t.Helper()
	raw, err := MarshalCatalog(c)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
