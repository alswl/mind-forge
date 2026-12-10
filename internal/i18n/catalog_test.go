package i18n

import (
	"encoding/json"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCatalogTranslations(t *testing.T) {
	_, err := loadCatalog(chineseJSON)
	require.NoError(t, err)

	indexedString := regexp.MustCompile(`%\[([1-9][0-9]*)\]s`)
	var entries []entry
	require.NoError(t, json.Unmarshal(chineseJSON, &entries))
	translated := map[string]bool{}
	for _, item := range entries {
		translated[item.Key] = true
		source := english[item.Key]
		indices := func(format string) map[string]bool {
			require.NotContains(t, indexedString.ReplaceAllString(format, ""), "%", item.Key)
			positions := map[string]bool{}
			for _, match := range indexedString.FindAllStringSubmatch(format, -1) {
				positions[match[1]] = true
			}
			return positions
		}
		require.Equal(t, indices(source), indices(item.Text), item.Key)
	}
	for key := range english {
		require.Equal(t, key != "help.report.about", translated[key], key)
	}
}

func TestCatalogFallbackAndStringArguments(t *testing.T) {
	zh, en := New("zh-CN"), New("en")
	require.Equal(t, "Manage data reports", zh.Text("help.report.about"))
	require.Equal(t, "错误：'--lang <LANG>' 的值 '99,999%/装置' 无效", zh.Text("parse.invalid", "99,999%/装置", "--lang <LANG>"))
	require.Equal(t, "error: invalid value '99,999%/装置' for '--lang <LANG>'", en.Text("parse.invalid", "99,999%/装置", "--lang <LANG>"))
}
