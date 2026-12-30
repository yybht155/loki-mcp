#!/usr/bin/env bash
set -euo pipefail

repo=yybht155/loki-mcp
image=ghcr.io/$repo
api=users/yybht155/packages/container/loki-mcp/versions
digest=${1:?expected index digest}
[[ "$GITHUB_REPOSITORY" == "$repo" && "$digest" =~ ^sha256:[0-9a-f]{64}$ ]]

# Protect the index and both of its untagged image manifests. Fail closed
# if the publisher ever starts emitting nested indexes or attestations.
index=$(docker buildx imagetools inspect "$image@$digest" --raw)
keep=$(jq -ce --arg root "$digest" '
  select(([.manifests[].platform | .os + "/" + .architecture] | sort)
          == ["linux/amd64","linux/arm64"])
  | select(all(.manifests[]; .mediaType == "application/vnd.oci.image.manifest.v1+json"
          or .mediaType == "application/vnd.docker.distribution.manifest.v2+json"))
  | [$root, .manifests[].digest] | unique
  | select(length == 3 and all(.[]; test("^sha256:[0-9a-f]{64}$")))
' <<< "$index")
for child in $(jq -r --arg root "$digest" '.[] | select(. != $root)' <<< "$keep"); do
  docker buildx imagetools inspect "$image@$child" --raw | jq -e '.config.digest and (.layers | length > 0)' >/dev/null
done

# Snapshot every page before deleting. Never prune if GHCR still shows
# the previous latest, or if another publisher added an unrelated tag.
versions=$(gh api --paginate --slurp "$api?per_page=100" | jq -ce 'add')
plan=$(jq -ce --arg root "$digest" --argjson keep "$keep" '
  select([.[] | select(.metadata.container.tags | index("latest")) | .name] == [$root])
  | select(($keep - map(.name)) == [])
  | select(all(.[].metadata.container.tags[]; . == "latest" or test("^sha-[a-f0-9]{40}(-amd64|-arm64)?$")))
  | map(select(.name as $name | $keep | index($name) == null) | {id,name})
' <<< "$versions")
echo "Protected: $keep"
echo "Obsolete: $plan"
[[ "${2:-}" == --apply ]] || exit 0

for id in $(jq -r '.[].id' <<< "$plan"); do
  [[ "$id" =~ ^[0-9]+$ ]]
  gh api "$api/$id" | jq -e --argjson keep "$keep" '
    (.name as $name | $keep | index($name) == null) and
    all(.metadata.container.tags[]; test("^sha-[a-f0-9]{40}(-amd64|-arm64)?$"))
  ' >/dev/null
  gh api --method DELETE "$api/$id"
done
