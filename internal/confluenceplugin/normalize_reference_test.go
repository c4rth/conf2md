package confluenceplugin

import (
	stdhtml "html"
	"math/rand"
	"regexp"
	"strings"
	"testing"
)

// The regex-based implementation that NormalizeHTML replaced, kept as the reference.
var (
	refPlainTextBody  = regexp.MustCompile(`(?s)<ac:plain-text-body>\s*<!\[CDATA\[(.*?)\]\]>\s*</ac:plain-text-body>`)
	refEmptyParagraph = regexp.MustCompile(`(?i)<p(?:\s[^>]*)?(?:/>|>\s*</p\s*>)`)
	refSelfClosing    = regexp.MustCompile(`<((?:ac|ri):[\w-]+)((?:\s[^<>]*?)?)\s*/>`)
	refLinkBody       = regexp.MustCompile(`(?s)(<ac:plain-text-link-body>)\s*<!\[CDATA\[(.*?)\]\]>\s*(</ac:plain-text-link-body>)`)
)

func referenceNormalizeHTML(input string) string {
	input = refPlainTextBody.ReplaceAllStringFunc(input, func(match string) string {
		m := refPlainTextBody.FindStringSubmatch(match)
		return "<pre><code>" + stdhtml.EscapeString(m[1]) + "</code></pre>"
	})
	input = refLinkBody.ReplaceAllStringFunc(input, func(match string) string {
		parts := refLinkBody.FindStringSubmatch(match)
		return parts[1] + stdhtml.EscapeString(parts[2]) + parts[3]
	})
	input = refSelfClosing.ReplaceAllString(input, "<$1$2></$1>")
	return refEmptyParagraph.ReplaceAllString(input, "")
}

func TestNormalizeHTMLMatchesRegexReference(t *testing.T) {
	fragments := []string{
		"<p>", "</p>", "<P>", "</P >", "<p/>", "<p />", `<p class="a">`, `<p a="x/">`, "<pre>", "<param>",
		" ", "\n", "text", "&", "<", ">", "/>", "/", "<br/>",
		"<ac:plain-text-body>", "</ac:plain-text-body>", "<![CDATA[", "]]>", "<p></p>",
		"<ac:plain-text-link-body>", "</ac:plain-text-link-body>",
		"<ac:image/>", `<ri:attachment ri:filename="a b.png" />`, `<ac:link ac:anchor="x"/>`,
		"<ac:x-y_z/>", "<ac:/>", "<ac:a\t/>", `<ri:page a="1"/ >`, "<ac:a <b/>",
	}
	rng := rand.New(rand.NewSource(1))
	for range 20000 {
		var b strings.Builder
		for n := rng.Intn(10); n >= 0; n-- {
			b.WriteString(fragments[rng.Intn(len(fragments))])
		}
		input := b.String()
		if got, want := NormalizeHTML(input), referenceNormalizeHTML(input); got != want {
			t.Fatalf("NormalizeHTML(%q)\n got %q\nwant %q", input, got, want)
		}
	}
}

func TestNormalizeHTMLLargeCDATADoesNotBacktrack(t *testing.T) {
	input := "<ac:plain-text-body><![CDATA[" + strings.Repeat("]]>x", 20000) + "]]></ac:plain-text-body>"
	if got := NormalizeHTML(input); !strings.HasPrefix(got, "<pre><code>") {
		t.Fatalf("unexpected result prefix %q", got[:20])
	}
}
