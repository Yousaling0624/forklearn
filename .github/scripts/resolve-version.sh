#!/usr/bin/env bash
# Resolve the release version for the current CI run.
#
# Inputs (environment, set by the workflow):
#   REF_TYPE, REF_NAME, REF   - triggering ref (tag / branch name / full ref)
#   DISPATCH_VERSION          - optional workflow_dispatch "version" input
#   GITHUB_OUTPUT             - file receiving step outputs
#
# Outputs written to $GITHUB_OUTPUT:
#   version   - X.Y.Z used for artifact names and runtime version injection
#   tag       - vX.Y.Z to tag and publish (empty when release=false)
#   prev_tag  - previous semver tag used for the changelog (may be empty)
#   release   - "true" when this run should publish a formal GitHub Release
#
# Rules:
#   - Push to main: increment the patch number of the highest existing vX.Y.Z
#     tag (v0.1.1 -> v0.1.2 -> v0.1.3 ...), unless the commit message contains
#     [skip release] or HEAD already carries a vX.Y.Z tag.
#   - Manual vX.Y.Z tag push: publish exactly that version.
#   - workflow_dispatch on main: the optional version input publishes that exact
#     version; when empty the push-to-main auto-increment rules apply.
#   - Any other branch / PR: build only (release=false), using mygo.json's
#     version as the development fallback.
set -euo pipefail

SEMVER_TAG_RE='^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
SEMVER_VERSION_RE='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'

die() {
  echo "::error::$*" >&2
  exit 1
}

notice() {
  echo "::notice::$*"
}

cfg_version="$(sed -n 's/^[[:space:]]*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' mygo.json | head -n1)"
cfg_version="${cfg_version:-0.1.0}"

# Tags must be fresh: a tag pushed by a concurrent run (or manually) decides
# whether HEAD is already released and what the next version is.
git fetch --tags --force --prune origin >/dev/null

# Highest existing strict semver tag first. This ignores non-semver tags such
# as the historical "latest" tag and any prerelease tags.
tags="$(git tag -l 'v*' --sort=-version:refname | grep -E "$SEMVER_TAG_RE" || true)"
latest="$(printf '%s\n' "$tags" | head -n1)"

version=""
tag=""
prev_tag=""
release="false"

if [ "${REF_TYPE:-}" = "tag" ]; then
  if printf '%s' "$REF_NAME" | grep -qE "$SEMVER_TAG_RE"; then
    tag="$REF_NAME"
    version="${tag#v}"
    release="true"
    notice "手动标签发布：$tag"
  else
    notice "标签 $REF_NAME 不符合 vX.Y.Z 语义化版本格式，跳过发布。"
  fi
elif [ "${REF:-}" = "refs/heads/main" ]; then
  commit_message="$(git log -1 --pretty=%B)"
  if [ -n "${DISPATCH_VERSION:-}" ]; then
    requested="${DISPATCH_VERSION#v}"
    if ! printf '%s' "$requested" | grep -qE "$SEMVER_VERSION_RE"; then
      die "workflow_dispatch 输入 version 必须为 X.Y.Z 或 vX.Y.Z 格式，实际为：$DISPATCH_VERSION"
    fi
    tag="v$requested"
    version="$requested"
    if git rev-parse -q --verify "refs/tags/$tag" >/dev/null 2>&1; then
      tag_commit="$(git rev-list -n1 "refs/tags/$tag")"
      head_commit="$(git rev-parse HEAD)"
      if [ "$tag_commit" != "$head_commit" ]; then
        die "标签 $tag 已存在于提交 $tag_commit，无法在当前提交 $head_commit 上重新发布。"
      fi
    fi
    release="true"
    notice "workflow_dispatch 指定版本发布：$tag"
  elif printf '%s' "$commit_message" | grep -qiF '[skip release]'; then
    notice "提交信息包含 [skip release]，跳过自动发布。"
  elif tagged="$(git tag -l 'v*' --points-at HEAD | grep -E "$SEMVER_TAG_RE" || true)" && [ -n "$tagged" ]; then
    notice "HEAD 已存在语义化标签（$(printf '%s' "$tagged" | tr '\n' ' ')），跳过自动发布。"
  elif [ -n "$latest" ]; then
    core="${latest#v}"
    IFS='.' read -r major minor patch <<< "$core"
    version="$major.$minor.$((10#$patch + 1))"
    tag="v$version"
    release="true"
    notice "根据最高标签 $latest 自动递增版本：$tag"
  else
    version="0.1.0"
    tag="v$version"
    release="true"
    notice "仓库尚无语义化标签，使用初始版本：$tag"
  fi
else
  notice "非 main 分支或标签（ref=${REF:-}），仅构建不发布。"
fi

if [ "$release" = "true" ]; then
  # The previous release tag is the highest existing semver tag other than
  # the version being published now.
  while IFS= read -r candidate; do
    [ -n "$candidate" ] || continue
    if [ "$candidate" != "$tag" ]; then
      prev_tag="$candidate"
      break
    fi
  done <<< "$tags"
else
  version="$cfg_version"
  tag=""
fi

if [ -z "$version" ] || ! printf '%s' "$version" | grep -qE "$SEMVER_VERSION_RE"; then
  die "解析得到的版本号无效：$version"
fi

{
  echo "version=$version"
  echo "tag=$tag"
  echo "prev_tag=$prev_tag"
  echo "release=$release"
} >> "${GITHUB_OUTPUT:?GITHUB_OUTPUT is required}"

echo "Resolved version=$version tag=${tag:-<none>} prev_tag=${prev_tag:-<none>} release=$release"
