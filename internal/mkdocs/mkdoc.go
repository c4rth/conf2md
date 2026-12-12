package mkdocs

import (
	"strings"

	"go.yaml.in/yaml/v3"
)

type mkDocsConfig struct {
	SiteName quotedString `yaml:"site_name"`
	RepoURL  string       `yaml:"repo_url"`
	EditURI  string       `yaml:"edit_uri"`
	Theme    struct {
		Name     string   `yaml:"name"`
		Features []string `yaml:"features"`
	} `yaml:"theme"`
	Nav     []navigationEntry `yaml:"nav"`
	Plugins []any             `yaml:"plugins"`
}

type quotedString string

type navigationEntry struct {
	title    string
	path     string
	children []navigationEntry
}

// MarshalYAML forces the string to be single-quoted.
func (s quotedString) MarshalYAML() (any, error) {
	return &yaml.Node{
		Kind:  yaml.ScalarNode,
		Tag:   "!!str",
		Value: string(s),
		Style: yaml.SingleQuotedStyle,
	}, nil
}

func (entry navigationEntry) MarshalYAML() (any, error) {
	return entry.yamlNode(), nil
}

func (entry navigationEntry) yamlNode() *yaml.Node {
	value := &yaml.Node{
		Kind:  yaml.ScalarNode,
		Tag:   "!!str",
		Value: entry.path,
	}
	if len(entry.children) > 0 {
		value = &yaml.Node{Kind: yaml.SequenceNode}
		value.Content = append(value.Content, &yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   "!!str",
			Value: entry.path,
		})
		for _, child := range entry.children {
			value.Content = append(value.Content, child.yamlNode())
		}
	}

	return &yaml.Node{
		Kind: yaml.MappingNode,
		Content: []*yaml.Node{
			{
				Kind:  yaml.ScalarNode,
				Tag:   "!!str",
				Value: entry.title,
				Style: yaml.SingleQuotedStyle,
			},
			value,
		},
	}
}

// Node is a node of the mkdocs navigation tree.
type Node struct {
	Path     string
	Title    string
	Children []*Node
}

// New returns a navigation node for the given title and path.
func New(title, path string) *Node {
	return &Node{
		Title:    title,
		Path:     strings.TrimPrefix(path, "docs/"),
		Children: []*Node{},
	}
}

// AddChild appends child to the node.
func (m *Node) AddChild(child *Node) {
	m.Children = append(m.Children, child)
}

func navigationFor(node *Node) navigationEntry {
	entry := navigationEntry{
		title: node.Title,
		path:  node.Path,
	}
	if len(node.Children) > 0 {
		entry.children = make([]navigationEntry, len(node.Children))
		for i, child := range node.Children {
			entry.children[i] = navigationFor(child)
		}
	}
	return entry
}

// Generate renders the tree as the content of mkdocs.yml.
func (m *Node) Generate() (string, error) {
	if len(m.Children) == 0 {
		return "", nil
	}

	root := m.Children[0]
	navigation := []navigationEntry{{title: root.Title, path: root.Path}}
	for _, child := range root.Children {
		navigation = append(navigation, navigationFor(child))
	}

	config := mkDocsConfig{
		SiteName: quotedString(root.Title),
		RepoURL:  "https://dev.azure.com/_organization_/_project_",
		EditURI:  "?path=/_docs_",
		Nav:      navigation,
		Plugins: []any{
			"techdocs-core",
			map[string]any{
				"git-revision-date-localized": map[string]any{
					"fallback_to_build_date": true,
				},
			},
		},
	}
	config.Theme.Name = "material"
	config.Theme.Features = []string{"navigation.indexes", "navigation.expand"}

	data, err := yaml.Marshal(config)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
