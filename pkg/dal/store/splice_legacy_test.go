package store

import "testing"

func TestLegacyYAMLBlockExtraction(t *testing.T) {
	t.Run("extract_top_level_key_returns_the_key_s_own_block", func(t *testing.T) {
		raw := []byte("project: alpha\nsources:\n  - name: a\nterms:\n  - term: API\n")
		doc, err := ParseYAML(raw)
		if err != nil {
			t.Fatal(err)
		}
		start, end, ok := doc.topLevelSpan("sources")
		if !ok || string(raw[start:end]) != "sources:\n  - name: a\n" {
			t.Fatalf("source block = %d:%d, found=%v", start, end, ok)
		}
	})
	t.Run("extract_top_level_key_is_none_when_absent", func(t *testing.T) {
		doc, err := ParseYAML([]byte("project: alpha\nterms:\n  - term: API\n"))
		if err != nil {
			t.Fatal(err)
		}
		if _, _, ok := doc.topLevelSpan("sources"); ok {
			t.Fatal("absent source block found")
		}
	})
}
