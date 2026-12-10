# Maintain CLI translations

The CLI embeds its catalog in the executable. Create a stable semantic key in [messages.go](../../internal/i18n/messages.go) with its English default. Add the Chinese entry to [zh-CN.json](../../internal/i18n/zh-CN.json). Edit wording under the same key when the meaning and argument contract stay the same. An entry intentionally left in English, such as the root help description for `report`, must be covered by the fallback assertion in [catalog_test.go](../../internal/i18n/catalog_test.go).

Use positional string placeholders such as `%[1]s` and `%[2]s`. Match the English argument set in every translation. The calling site controls the argument order and passes the original string representation of command names, flags, paths, selectors, and user content. For example, `parse.invalid` receives the invalid value first and the flag label second. Its Chinese entry prints `%[2]s` before `%[1]s`. Keep placeholders attached to the corresponding meaning when reordering a sentence.

An invocation gets its own Printer using the shared read-only catalog. Help uses stable section and command identifiers with the existing help layout. Add user-facing error translations at the text boundary. Keep the canonical error and JSON fields in their existing English form.

Run `go test ./internal/i18n ./cmd/mf` to check keys, required coverage, argument positions, fallback, and command rendering. For changes to English help metadata, build the binary and run `MF_BIN="$PWD/bin/mf" make generate-manual`, then inspect the generated diff.
