# Verify the self-upgrade candidate

Use the candidate binary from the exact commit under review. Record its
SHA-256, `version --json`, and `go version -m`. The Darwin ARM64 CI job uploads a
candidate from the PR head, with build identity files. The existing Linux
AMD64 quality job may build a PR merge commit. Check the embedded revision
before using any artifact for acceptance, and run the actual cases in the
external CLI acceptance repository.

## Fixed public assets on Darwin ARM64

| Release | Archive | SHA-256 |
| --- | --- | --- |
| v0.6.3 | `mf-v0.6.3-aarch64-apple-darwin.tar.gz` | `83e1fdf7221762d710fc30823f6c30d6a07c7a7c2586103b419733d9c7f1a9c7` |
| v0.7.0 | `mf-v0.7.0-aarch64-apple-darwin.tar.gz` | `a2c5523b6f79ae911d27195b2baa3e61d22ab282771b7b855504db4b3221c6c0` |

Get the archives and `checksums.txt` from their GitHub Releases pages. Verify the
archives against the table, the assets' API digests, and the checksums before
using them. Run each case in a fresh temporary working directory with a
temporary HOME and TMPDIR. Stream the named `mf-aarch64-apple-darwin` member of
v0.6.3 to a file named `mf` in a temporary install directory and set it
executable. With the candidate at an absolute path, run:

```sh
"$candidate" upgrade --installed-mf "$install_dir/mf" --json </dev/null
"$install_dir/mf" version --json
"$install_dir/mf-report" --version
```

Use this pair for a live network case while the published Latest release is
v0.7.0. Compare the installed member hashes against the verified v0.7.0 archive.
Record the before and after hashes of a separate v0.6.3 copy placed first on
PATH. Repeat the command against the updated directory for the same-version
case. Pre-create `.mf-install.lock` in a distinct case to check that the old
command and lock are preserved. Run with an unreachable local
`HTTPS_PROXY` in another fresh case to check the network failure path.

## Controlled releases

Freeze the release JSON, archive data and checksum file together. Use a
harness-controlled TLS proxy in an isolated Linux runner for cases that need a
fixed Latest response, a newer synthetic stable release, or asset corruption.
The candidate uses the ordinary HTTPS proxy environment and trusts the test CA
through Go's `SSL_CERT_FILE` on Linux. Route only the expected GitHub hosts to
the fixture and clear `NO_PROXY` within that process. Keep the original host,
HTTPS, release tag, platform asset names, sizes and digests in the fixture.
For failure cases change one input per run and retain the matching clean
fixture. Compare exit status, stdout/stderr, and the directory snapshot for
each run. Test release assets are distinct from published GitHub assets.
