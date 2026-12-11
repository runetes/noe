#!/usr/bin/env bash
# Packages the chart with the given versions and default image, for publishing as an OCI artifact.
# Works on a copy: Chart.yaml and values.yaml in git stay as they are, deployments following git
# set the image themselves. Used by build.yaml.
set -euo pipefail

if [ $# -ne 4 ]; then
  echo "usage: $0 <chart version> <app version> <image> <output directory>" >&2
  exit 2
fi
version=$1 app_version=$2 image=$3 out=$4

# <registry>/<repository>:<tag>
if [[ ! $image =~ ^([^/]+)/(.+):([^:/]+)$ ]]; then
  echo "image ${image} is not <registry>/<repository>:<tag>" >&2
  exit 2
fi
registry=${BASH_REMATCH[1]} repository=${BASH_REMATCH[2]} tag=${BASH_REMATCH[3]}

chart=$(cd "$(dirname "$0")/.." && pwd)/charts/noe
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

cp -R "$chart" "$work/chart"

# Replaces the three keys of the top-level "image" block. The tag is quoted: a commit SHA can look
# like a number to YAML.
awk -v registry="$registry" -v repository="$repository" -v tag="\"$tag\"" '
  BEGIN { value["registry"] = registry; value["repository"] = repository; value["tag"] = tag }
  /^[^ #]/ { in_image = /^image:/ }
  in_image && /^  [a-z]+:/ {
    key = substr($1, 1, length($1) - 1)
    if (key in value) { $0 = "  " key ": " value[key]; found[key] = 1 }
  }
  { print }
  END {
    for (key in value) if (!(key in found)) { print "image." key " not found in values.yaml" > "/dev/stderr"; missing = 1 }
    exit missing
  }
' "$chart/values.yaml" >"$work/chart/values.yaml"

helm package "$work/chart" --version "$version" --app-version "$app_version" --destination "$out"
