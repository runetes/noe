# Releases and versions

Releases are git tags `vX.Y.Z` with a GitHub release.

## How to release

There are no automatic releases. Push a tag on a `main` commit that `build images` has already
built:

```bash
git tag vX.Y.Z <commit> && git push origin vX.Y.Z
```

The workflow tags the commit's image `:X.Y.Z`, publishes the chart, then creates the GitHub release
with notes from the merged PRs. Tag a commit that has `hack/package-chart.sh`: the workflow of an
older one publishes no chart. `v0.1.0` has no chart.

## Chart

Every release publishes the chart to `oci://ghcr.io/runetes/charts/noe` as version `X.Y.Z` (no
`v`), running image `:X.Y.Z`.

```bash
helm pull oci://ghcr.io/runetes/charts/noe --version X.Y.Z
```

Every `main` build also publishes version `0.0.0-latest`, overwritten each time, running the image
of its commit (its `appVersion`). Without `--version`, Helm picks the highest release and never
`0.0.0-latest`, which is a pre-release.

`version` in `charts/noe/Chart.yaml` and the image in `values.yaml` are not changed by releases.

## Images

`ghcr.io/runetes/noe` has, for every built commit, `:<commit sha>`; a released commit also has
`:X.Y.Z`. `:latest` is the last `main` build.
