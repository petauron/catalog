package catalog

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dlclark/regexp2"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

type ecmaRegexp struct{ *regexp2.Regexp }

func (r ecmaRegexp) MatchString(value string) bool {
	match, err := r.Regexp.MatchString(value)
	return err == nil && match
}

func TestPublishedSchemasCompileAndValidateV4Fixtures(t *testing.T) {
	compiler := jsonschema.NewCompiler()
	compiler.UseRegexpEngine(func(pattern string) (jsonschema.Regexp, error) {
		re, err := regexp2.Compile(pattern, regexp2.ECMAScript)
		if err != nil {
			return nil, err
		}
		re.MatchTimeout = 100 * time.Millisecond
		return ecmaRegexp{re}, nil
	})
	for _, name := range []string{"catalog.schema.json", "catalog-envelope.schema.json", "app-manifest.schema.json", "runtime.schema.json"} {
		raw, err := os.ReadFile(filepath.Join("..", "schemas", name))
		if err != nil {
			t.Fatal(err)
		}
		value, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if err := compiler.AddResource("https://petauron.com/contracts/catalog/v4/"+name, value); err != nil {
			t.Fatal(err)
		}
	}
	schema, err := compiler.Compile("https://petauron.com/contracts/catalog/v4/catalog.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	runtimeSchema, err := compiler.Compile("https://petauron.com/contracts/catalog/v4/runtime.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	nativeRaw, err := json.Marshal(nativeServicesFixture().Runtime)
	if err != nil {
		t.Fatal(err)
	}
	nativeValue, err := jsonschema.UnmarshalJSON(bytes.NewReader(nativeRaw))
	if err != nil {
		t.Fatal(err)
	}
	if err := runtimeSchema.Validate(nativeValue); err != nil {
		t.Fatal("native services schema rejected valid contract", err)
	}
	contentOnly := `{"kind":"native","version":3,"requiredCapabilities":["native-services","shared-caddy","shared-caddy-files","native-packages"],"nativeServices":{"namespace":"daylight","users":[],"services":[],"package":{"artifact":"daylight","bundle":"site"}}}`
	contentValue, err := jsonschema.UnmarshalJSON(strings.NewReader(contentOnly))
	if err != nil {
		t.Fatal(err)
	}
	if err := runtimeSchema.Validate(contentValue); err != nil {
		t.Fatal("runtime schema rejected valid zero-service content-only native v3 contract", err)
	}
	invalidEmpty := `{"kind":"native","version":3,"requiredCapabilities":["native-services","native-packages"],"nativeServices":{"users":[],"services":[],"package":{"artifact":"app","bundle":"bundle"}}}`
	invalidEmptyValue, err := jsonschema.UnmarshalJSON(strings.NewReader(invalidEmpty))
	if err != nil {
		t.Fatal(err)
	}
	if err := runtimeSchema.Validate(invalidEmptyValue); err == nil {
		t.Fatal("runtime schema accepted zero-service native v3 contract without shared-caddy-files")
	}
	for _, name := range []string{"catalog.json", "testdata/v4/valid-catalog.json", "testdata/v4/valid/integer-decimal.json", "testdata/v4/valid/integer-exponent.json"} {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		value, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate(value); err != nil {
			t.Fatalf("schema rejected %s: %v", name, err)
		}
	}
	for _, runtime := range []string{`{"kind":"future","version":1,"arbitraryFutureField":true}`, `{"kind":"docker","version":2,"futureRecipe":{}}`} {
		value := validCatalog()
		if err := value.Apps[0].Runtime.UnmarshalJSON([]byte(runtime)); err != nil {
			t.Fatal(err)
		}
		raw, err := MarshalCatalog(value)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate(decoded); err != nil {
			t.Fatal("future runtime broke whole catalog schema", err)
		}
	}
	for _, name := range []string{"default-type.json", "missing-config.json", "null-config.json", "secret-default.json", "unknown-field.json", "unpinned-image.json"} {
		raw, err := os.ReadFile(filepath.Join("testdata/v4/invalid", name))
		if err != nil {
			t.Fatal(err)
		}
		value, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate(value); err == nil {
			t.Fatal("schema accepted invalid fixture", name)
		}
	}

	rawDefault := json.RawMessage(`"sugar-glider"`)
	withOptions := validCatalog()
	withOptions.Apps[0].Config = append(withOptions.Apps[0].Config, ConfigField{
		Key:         "site",
		Type:        "string",
		Label:       LocalizedText{English: "Site", SimplifiedChinese: "站点"},
		Description: LocalizedText{English: "Site", SimplifiedChinese: "站点"},
		Default:     &rawDefault,
		Options: []ConfigOption{
			{Value: "sugar-glider", Label: LocalizedText{English: "Sugar Glider", SimplifiedChinese: "蜜袋鼯"}},
		},
	})
	optionsRaw, err := MarshalCatalog(withOptions)
	if err != nil {
		t.Fatal(err)
	}
	optionsVal, err := jsonschema.UnmarshalJSON(bytes.NewReader(optionsRaw))
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(optionsVal); err != nil {
		t.Fatalf("schema rejected valid configField.options: %v", err)
	}

	invalidOptions := strings.Replace(string(optionsRaw), `"key":"site","type":"string"`, `"key":"site","type":"integer"`, 1)
	invalidOptions = strings.Replace(invalidOptions, `"default":"sugar-glider",`, "", 1)
	invalidOptionsVal, err := jsonschema.UnmarshalJSON(strings.NewReader(invalidOptions))
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(invalidOptionsVal); err == nil {
		t.Fatal("schema accepted options on non-string field")
	}

	secretOptions := strings.Replace(string(optionsRaw), `"required":false,"secret":false,"default":"sugar-glider",`, `"required":false,"secret":true,`, 1)
	secretOptionsVal, err := jsonschema.UnmarshalJSON(strings.NewReader(secretOptions))
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(secretOptionsVal); err == nil {
		t.Fatal("schema accepted options on secret field")
	}

	emptyOptions := strings.Replace(string(optionsRaw), `"options":[{"value":"sugar-glider","label":{"en":"Sugar Glider","zh-CN":"蜜袋鼯"}}]`, `"options":[]`, 1)
	emptyOptionsVal, err := jsonschema.UnmarshalJSON(strings.NewReader(emptyOptions))
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(emptyOptionsVal); err == nil {
		t.Fatal("schema accepted empty options array")
	}
}
