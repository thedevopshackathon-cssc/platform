package sim

import "testing"

func TestVocabWordsGetACapitalAtTheStartOfASentence(t *testing.T) {
	values := Values{"vocab.commissioner": "the Commissioner", "vocab.authority": "GCPD", "app_name": "front-page"}

	cases := map[string]string{
		"{{vocab.commissioner}} wants the page.":          "The Commissioner wants the page.",
		"Ask. {{vocab.commissioner}} wants it.":           "Ask. The Commissioner wants it.",
		"Before {{vocab.commissioner}} wants it.":         "Before the Commissioner wants it.",
		"{{vocab.authority}}-desk-01":                     "GCPD-desk-01",
		"file.{{app_name}}":                               "file.front-page",
		"{{app_name}} is up":                              "front-page is up",
		"Done! {{vocab.commissioner}} agrees":             "Done! The Commissioner agrees",
		"First line\n{{vocab.commissioner}} wants a word": "First line\nThe Commissioner wants a word",
	}
	for input, want := range cases {
		if got := values.Text(input); got != want {
			t.Errorf("Text(%q) = %q, want %q", input, got, want)
		}
	}
}
