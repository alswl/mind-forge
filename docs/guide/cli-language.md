# Choose the CLI display language

Mind Forge uses English by default. To display the supported CLI messages in Simplified Chinese for one invocation, pass `--lang zh-CN`.

```sh
mf --lang zh-CN --help
mf mind show --lang=zh-CN --help
MF_LANG=zh-CN mf term list
MF_LANG=zh-CN mf --lang en mind list
```

`--lang` overrides `MF_LANG`. The supported values are `en` and `zh-CN`. An empty or unsupported environment value uses English. An invalid explicit flag is a usage error.

The first set of translations covers root, Mind and term help, common usage and selected business errors, Mind and term table headings, and term removal. Individual messages without a translation appear in English. Plain-text table pipelines retain their existing row layout. JSON retains its existing field values and English error messages.

Term removal still reads confirmation from the controlling terminal. Reply with `y` or `yes`, or pass `--yes` when authorizing a noninteractive deletion. JSON-mode confirmation prompts remain in English.
