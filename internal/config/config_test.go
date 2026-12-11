package config

import "testing"

func TestValidateMarkdownFlavor(t *testing.T) {
	for _, flavor := range []string{"", "pymdownx", "gfm"} {
		if err := (&CmdLineArgs{Page: "p", Local: true, Markdown: flavor, Concurrency: 1}).Validate(); err != nil {
			t.Errorf("Validate() with markdown %q error = %v", flavor, err)
		}
	}
	if err := (&CmdLineArgs{Page: "p", Local: true, Markdown: "html", Concurrency: 1}).Validate(); err == nil {
		t.Error("Validate() with unknown markdown flavor error = nil")
	}
	if err := (&CmdLineArgs{Page: "p", Local: true}).Validate(); err == nil {
		t.Error("Validate() with concurrency 0 error = nil")
	}
}
