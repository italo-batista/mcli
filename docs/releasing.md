# Releasing mcli

## One-time setup (external dependencies)

These steps happen outside this repository. A maintainer with admin rights on
`italo-batista` must do them before the first release.

1. **Plugin registry release.** Create a GitHub release with the tag `registry` in
   `italo-batista/mcli`. The `registry` workflow does this automatically on its first run
   and then uploads `index.json` and the package files. The default `registry.url`
   points to
   `https://github.com/italo-batista/mcli/releases/download/registry/index.json`.
2. **Homebrew tap.** Create the public repository `italo-batista/homebrew-tap` with an
   empty `Casks/` directory (GoReleaser publishes a Homebrew Cask; its `brews` formulas are deprecated).
3. **Tap token.** Create a fine-grained token with *Contents: read & write* on
   `homebrew-tap` only. Store it as the `HOMEBREW_TAP_GITHUB_TOKEN` secret of
   `italo-batista/mcli`.

## Cutting a release

1. Update `VERSION` (semver) and move the `[Unreleased]` entries in `CHANGELOG.md` under
   the new version.
2. Make sure `main` is green: run `make lint test`. CI also runs govulncheck, the
   cross-build and `goreleaser check`.
3. Tag and push: `git tag v$(cat VERSION) && git push origin v$(cat VERSION)`.
4. The `release` workflow checks that the tag matches `VERSION`, then runs GoReleaser. It
   builds static binaries for darwin/linux × amd64/arm64 (CGO disabled), creates archives
   and `checksums.txt`, publishes the GitHub release, and pushes `Casks/mcli.rb` to the
   tap.
5. Verify the install:
   `brew install italo-batista/tap/mcli && mcli version && mcli doctor`.

`packaging/homebrew/mcli.rb.tmpl` is a formula equivalent to the cask, in case it ever has to be
published by hand.

## Publishing plugin updates

1. Edit `registry-seed/plugins/<name>/plugin.json` and bump its `version`.
2. If the workflow data changed, regenerate the priors:
   `make priors`, which runs `python -m mcli_training build`.
3. Run `make registry` to validate locally, then merge to `main`. The `registry`
   workflow rebuilds `index.json` with SHA-256 checksums and uploads it.
4. Users get the new version with `mcli update plugins`.

## Registry fallbacks

- **Offline or air-gapped install:** copy a package file and its SHA-256 (from
  `index.json`) through a trusted channel, then run
  `mcli add plugin --file <pkg.json> --sha256 <hex>`.
- **Local or mirrored registry:** build one with
  `go run ./tools/registry-build -in registry-seed/plugins -out /srv/mcli-registry`, then
  point mcli at it:
  - `mcli config set registry.url file:///srv/mcli-registry/index.json` (absolute
    `file://` URLs are accepted for local indexes), or
  - an internal HTTPS URL.

  A remote index may not reference `file://` packages.
