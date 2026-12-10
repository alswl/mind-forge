package i18n

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/message/catalog"
)

//go:embed zh-CN.json
var chineseJSON []byte

type entry struct {
	Key  string
	Text string
}

func loadCatalog(raw []byte) (*catalog.Builder, error) {
	builder := catalog.NewBuilder(catalog.Fallback(language.English))
	var translations []entry
	if err := json.Unmarshal(raw, &translations); err != nil {
		return builder, err
	}
	seen := make(map[string]bool, len(translations))
	for _, item := range translations {
		if _, ok := english[item.Key]; !ok || seen[item.Key] || item.Text == "" {
			return builder, fmt.Errorf("invalid translation %q", item.Key)
		}
		if err := builder.SetString(language.SimplifiedChinese, item.Key, item.Text); err != nil {
			return builder, err
		}
		seen[item.Key] = true
	}
	return builder, nil
}

var translations = func() *catalog.Builder {
	builder, err := loadCatalog(chineseJSON)
	if err != nil {
		// Component checks reject invalid built-in catalogs. Keep the English
		// defaults available if invalid assets nevertheless reach a build.
		return catalog.NewBuilder(catalog.Fallback(language.English))
	}
	return builder
}()

type Printer struct {
	chinese bool
	printer *message.Printer
}

func New(locale string) *Printer {
	tag := language.English
	if locale == "zh-CN" {
		tag = language.SimplifiedChinese
	}
	return &Printer{
		chinese: locale == "zh-CN",
		printer: message.NewPrinter(tag, message.Catalog(translations)),
	}
}

func (p *Printer) Chinese() bool { return p != nil && p.chinese }

func (p *Printer) Text(key string, values ...string) string {
	args := make([]any, len(values))
	for i, value := range values {
		args[i] = value
	}
	if p == nil {
		return fmt.Sprintf(english[key], args...)
	}
	return p.printer.Sprintf(message.Key(key, english[key]), args...)
}
