package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alswl/mind-forge/internal/i18n"
	"github.com/alswl/mind-forge/internal/output"
	"github.com/stretchr/testify/require"
)

func TestInvocationLanguageUsesOptionShapes(t *testing.T) {
	tests := []struct {
		name, env, locale string
		args, ordinary    string
	}{
		{"before command", "en", "zh-CN", "--lang=zh-CN mind list", "mind list"},
		{"after command", "zh-CN", "en", "mind list --lang en", "mind list"},
		{"unknown first", "en", "zh-CN", "mind list --bogus --lang zh-CN", "mind list --bogus"},
		{"global value", "en", "en", "--root --lang=zh-CN mind list --help", "--root --lang=zh-CN mind list --help"},
		{"local value", "en", "en", "mind list -p --lang=zh-CN --help", "mind list -p --lang=zh-CN --help"},
		{"cluster value", "en", "en", "mind list -vp --lang=zh-CN", "mind list -vp --lang=zh-CN"},
		{"attached shorthand", "en", "zh-CN", "mind list -vplab --lang=zh-CN", "mind list -vplab"},
		{"bool with explicit value", "en", "zh-CN", "mind list --quiet=false --lang=zh-CN", "mind list --quiet=false"},
		{"after delimiter", "en", "en", "mind show -- --lang=zh-CN", "mind show -- --lang=zh-CN"},
		{"duplicate", "zh-CN", "zh-CN", "--lang=en mind list --lang=en", "mind list"},
		{"invalid", "zh-CN", "zh-CN", "mind list --lang=zz", "mind list"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root, err := NewCommand(nil)
			require.NoError(t, err)
			args := strings.Fields(test.args)
			locale, ordinary := invocationLanguage(root, args, test.env)
			require.Equal(t, test.locale, locale)
			require.Equal(t, test.ordinary, strings.Join(ordinary, " "))
			require.Equal(t, test.args, strings.Join(args, " "))
			require.False(t, root.PersistentFlags().Changed("lang"))
		})
	}
}

func TestLocaleHelpAndErrorContracts(t *testing.T) {
	t.Setenv("MF_LANG", "zh-CN")
	path := filepath.Join(t.TempDir(), "broken.toml")
	require.NoError(t, os.WriteFile(path, []byte("[bad"), 0o600))
	t.Setenv("MF_CONFIG", path)

	run := func(argv ...string) (int, string, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Run(context.Background(), argv, &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}
	code, out, errOut := run()
	require.Zero(t, code)
	require.Empty(t, errOut)
	require.Contains(t, out, "用法： mf ")
	require.Contains(t, out, "Manage data reports")
	require.Contains(t, out, "管理术语")

	code, out, errOut = run("mind", "--lang", "en", "--help")
	require.Zero(t, code)
	require.Empty(t, errOut)
	require.Contains(t, out, "Usage: mf mind")
	require.Contains(t, out, "--lang <LANG>")

	code, out, errOut = run("mind", "list", "--bogus", "--lang", "zh-CN")
	require.Equal(t, 2, code)
	require.Empty(t, out)
	require.Contains(t, errOut, "遇到意外参数 '--bogus'")

	code, out, errOut = run("mind", "list", "--bogus", "--json")
	require.Equal(t, 2, code)
	require.Empty(t, out)
	jsonError := errOut
	code, out, errOut = run("mind", "list", "--lang", "zh-CN", "--bogus", "--json")
	require.Equal(t, 2, code)
	require.Empty(t, out)
	require.Equal(t, jsonError, errOut)
	require.Contains(t, errOut, "unexpected argument '--bogus'")

	code, out, errOut = run("mind", "show", "--lang=bad", "--help")
	require.Equal(t, 2, code)
	require.Empty(t, out)
	require.Contains(t, errOut, "'--lang <LANG>' 的值 'bad' 无效")
}

func TestLocalizedListRetainsHiddenHeaderWidths(t *testing.T) {
	view := output.List{Headers: []string{"TERM", "DEFINITION"}, Plural: "terms", Rows: [][]output.ListCell{output.TextCells("装置", "fixture")}}
	printer := i18n.New("zh-CN")
	pipe := output.ListOptions{NoHeaders: true, NoTrunc: true}
	want := output.RenderList(view, pipe)
	localizeList(&view, pipe, false, printer, "list.term", "list.definition")
	require.Equal(t, want, output.RenderList(view, pipe))
	localizeList(&view, pipe, true, printer, "list.term", "list.definition")
	require.Equal(t, want, output.RenderList(view, pipe))
	localizeList(&view, output.ListOptions{}, true, printer, "list.term", "list.definition")
	require.Contains(t, output.RenderList(view, output.ListOptions{}), "术语  定义")
	view.Rows = nil
	require.Equal(t, "没有找到术语。\n", output.RenderList(view, output.ListOptions{}))
}
