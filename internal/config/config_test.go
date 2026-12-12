package config

import "testing"

func TestValidateMarkdownFlavor(t *testing.T) {
	for _, flavor := range []string{"", "pymdownx", "gfm"} {
		if _, err := (&Settings{URL: "p", Markdown: flavor, Concurrency: 1}).ResolveTarget(); err != nil {
			t.Errorf("ResolveTarget() with markdown %q error = %v", flavor, err)
		}
	}
	if _, err := (&Settings{URL: "p", Markdown: "html", Concurrency: 1}).ResolveTarget(); err == nil {
		t.Error("ResolveTarget() with unknown markdown flavor error = nil")
	}
	if _, err := (&Settings{URL: "p"}).ResolveTarget(); err == nil {
		t.Error("ResolveTarget() with concurrency 0 error = nil")
	}
}

func TestResolveTarget(t *testing.T) {
	tests := []struct {
		name, input string
		cloud       string
		want        ExportTarget
	}{
		{"page URL with port and title", "https://wiki.example.org:8443/spaces/00006331C/pages/212106751/How+to+s", "",
			ExportTarget{BaseURL: "https://wiki.example.org:8443", Space: "00006331C", Page: "212106751"}},
		{"context path, no title", "http://wiki.example.org/wiki/spaces/ABC/pages/123/?src=share#heading", "",
			ExportTarget{BaseURL: "http://wiki.example.org/wiki", Space: "ABC", Page: "123"}},
		{"Cloud API endpoint", "https://wiki.example.org/wiki/spaces/DOCS/pages/123/Title",
			"https://api.atlassian.com/ex/confluence/tenant-id",
			ExportTarget{BaseURL: "https://api.atlassian.com/ex/confluence/tenant-id/wiki", Space: "DOCS", Page: "123"}},
		{"local file", `C:\My exports\page.html`, "", ExportTarget{Page: `C:\My exports\page.html`, Local: true}},
		{"local relative path", "page.html", "", ExportTarget{Page: "page.html", Local: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := Settings{URL: tt.input, Cloud: tt.cloud, Concurrency: 1}
			if got, err := args.ResolveTarget(); err != nil || got != tt.want {
				t.Errorf("ResolveTarget() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestResolveTargetRejectsInvalidCloudEndpoints(t *testing.T) {
	for _, cloud := range []string{
		"/ex/confluence/tenant-id",
		"file:///ex/confluence/tenant-id",
		"https://user@example.org/ex/confluence/tenant-id",
		"https://api.example.org/ex/confluence/tenant-id?query=1",
	} {
		t.Run(cloud, func(t *testing.T) {
			settings := Settings{
				URL:         "https://wiki.example.org/spaces/DOCS/pages/123",
				Cloud:       cloud,
				Concurrency: 1,
			}
			if _, err := settings.ResolveTarget(); err == nil {
				t.Errorf("ResolveTarget() accepted Cloud endpoint %q", cloud)
			}
		})
	}
}

func TestResolveTargetRejectsInvalidPageURLs(t *testing.T) {
	for _, input := range []string{
		"https://wiki.example.org",
		"https://wiki.example.org/spaces//pages/123",
		"https://wiki.example.org/spaces/DOCS/pages/",
		"https://wiki.example.org/spaces/DOCS/pages/123abc/Title",
	} {
		args := Settings{URL: input, Concurrency: 1}
		if _, err := args.ResolveTarget(); err == nil {
			t.Errorf("ResolveTarget() accepted %q", input)
		}
	}
}
