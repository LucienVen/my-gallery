#!/bin/sh
# 只发布已推送的 main，默认离线预演。不会提交或推送。
set -eu
cd "$(dirname "$0")/.."
repo=LucienVen/my-gallery
test "$#" -le 1 || exit 2
case ${1:---dry-run} in --dry-run|--publish) ;; *) exit 2 ;; esac
sha=$(git rev-parse HEAD)
echo "目标 $repo main $sha"
if test "${1:-}" != --publish; then
  echo '仅预演，未触发工作流。发布时使用 --publish。'
  exit 0
fi
test "$(git branch --show-current)" = main && test -z "$(git status --porcelain)" || {
  echo '请先确认 main 工作区干净' >&2; exit 1
}
command -v gh >/dev/null || { echo '需要已登录 github.com 的 GitHub CLI' >&2; exit 1; }
export GH_HOST=github.com
remote=$(gh api "repos/$repo/commits/main" --jq .sha)
test "$sha" = "$remote" || { echo '本地与远端 main 不一致，未发布' >&2; exit 1; }
gh workflow run visitor.yml --repo "$repo" --ref main -f "commit=$sha"
echo "已请求生成预发布版本，等待工作流和站点验收。"
