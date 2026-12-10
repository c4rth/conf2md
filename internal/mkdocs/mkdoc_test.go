package mkdocs

import (
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type decodedMkDocsConfig struct {
	SiteName string `yaml:"site_name"`
	RepoURL  string `yaml:"repo_url"`
	EditURI  string `yaml:"edit_uri"`
	Theme    struct {
		Name     string   `yaml:"name"`
		Features []string `yaml:"features"`
	} `yaml:"theme"`
	Nav     []any `yaml:"nav"`
	Plugins []any `yaml:"plugins"`
}

func TestNodeGenerate(t *testing.T) {
	root := New("Root's page", "docs/index.md")
	section := New("Section", "docs/section/index.md")
	section.AddChild(New("Leaf", "docs/section/leaf.md"))
	root.AddChild(section)
	root.AddChild(New("Sibling", "docs/sibling.md"))
	root.AddChild(New("Numeric path", "docs/123"))

	wrapper := New("root", "root")
	wrapper.AddChild(root)
	got, err := wrapper.Generate()
	if err != nil {
		t.Fatal(err)
	}

	var config decodedMkDocsConfig
	if err := yaml.Unmarshal([]byte(got), &config); err != nil {
		t.Fatalf("generated invalid YAML: %v\n%s", err, got)
	}
	if config.SiteName != "Root's page" {
		t.Errorf("site_name = %q, want %q", config.SiteName, "Root's page")
	}
	wantNavigation := []any{
		map[string]any{"Root's page": "index.md"},
		map[string]any{"Section": []any{
			"section/index.md",
			map[string]any{"Leaf": "section/leaf.md"},
		}},
		map[string]any{"Sibling": "sibling.md"},
		map[string]any{"Numeric path": "123"},
	}
	if !reflect.DeepEqual(config.Nav, wantNavigation) {
		t.Errorf("navigation = %#v, want %#v", config.Nav, wantNavigation)
	}
	if config.RepoURL != "https://dev.azure.com/_organization_/_project_" || config.EditURI != "?path=/_docs_" ||
		config.Theme.Name != "material" || len(config.Plugins) != 2 {
		t.Errorf("generated configuration lost static settings: %+v", config)
	}
}

func TestGenerateEscapesTitlesAndPaths(t *testing.T) {
	root := New("Root: '# page' \"quoted\"\nsecond line", "docs/root: # page.md")
	root.AddChild(New("Section: [details]\n# heading", "docs/section: [details]/# heading.md"))

	wrapper := New("root", "root")
	wrapper.AddChild(root)
	got, err := wrapper.Generate()
	if err != nil {
		t.Fatal(err)
	}

	var config decodedMkDocsConfig
	if err := yaml.Unmarshal([]byte(got), &config); err != nil {
		t.Fatalf("generated invalid YAML: %v\n%s", err, got)
	}
	if string(config.SiteName) != root.Title {
		t.Errorf("site_name = %q, want %q", config.SiteName, root.Title)
	}
	wantNavigation := []any{
		map[string]any{root.Title: root.Path},
		map[string]any{root.Children[0].Title: root.Children[0].Path},
	}
	if !reflect.DeepEqual(config.Nav, wantNavigation) {
		t.Errorf("navigation = %#v, want %#v", config.Nav, wantNavigation)
	}
}

func TestGenerateQuotesTitles(t *testing.T) {
	root := New("Root's page", "docs/index.md")
	root.AddChild(New("Plain title", "docs/plain.md"))
	root.AddChild(New("Child's title", "docs/child.md"))

	wrapper := New("root", "root")
	wrapper.AddChild(root)
	got, err := wrapper.Generate()
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		`site_name: 'Root''s page'`,
		`- 'Root''s page': index.md`,
		`- 'Plain title': plain.md`,
		`- 'Child''s title': child.md`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("generated MkDocs config does not contain %q:\n%s", want, got)
		}
	}
}

func TestGenerateEmpty(t *testing.T) {
	got, err := New("root", "root").Generate()
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Errorf("empty navigation generated %q", got)
	}
}
