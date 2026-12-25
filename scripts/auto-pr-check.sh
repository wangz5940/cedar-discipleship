#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
STRICT="false"
if [ "${1:-}" = "--strict" ]; then
  STRICT="true"
fi

log() {
  printf '[auto-pr-check] %s\n' "$*"
}

warn_or_fail() {
  if [ "$STRICT" = "true" ]; then
    printf '[auto-pr-check] ERROR: %s\n' "$*" >&2
    exit 1
  fi
  printf '[auto-pr-check] SKIP: %s\n' "$*" >&2
}

cd "$ROOT_DIR"

log "1/5 检查 CHANGELOG.md 占位符"
if grep -Eq '本次提交|待回填' CHANGELOG.md; then
  printf '[auto-pr-check] ERROR: CHANGELOG.md 包含未替换的占位符（本次提交 / 待回填）\n' >&2
  exit 1
fi

log "2/5 扫描前端业务代码 iOS 15 兼容红线（禁止 .at()）"
if grep -rnE --include='*.js' --include='*.ts' --include='*.vue' --exclude='*.test.*' '\.at\s*\(' frontend/src; then
  printf '[auto-pr-check] ERROR: 前端业务代码检测到 .at() 调用，请改用索引访问以兼容 iOS 15.0-15.3 Safari\n' >&2
  exit 1
fi

log "3/5 检查所有 Shell 脚本语法"
while IFS= read -r -d '' file; do
  bash -n "$file"
done < <(find scripts -type f -name '*.sh' -print0)

log "4/5 运行 Python 运维与自动化配置单测"
if command -v python3 >/dev/null 2>&1; then
  python3 -m unittest discover -s scripts -p 'test_*.py'
else
  warn_or_fail "未找到 python3，跳过 Python 单测"
fi

log "5/5 检查前端与 Go 工具链（如本机已安装）"
if command -v npm >/dev/null 2>&1; then
  (cd frontend && npm run lint && npm test && npm run typecheck && npm run build)
else
  warn_or_fail "本机未安装 npm，前端检查将由 GitHub Actions CI 执行"
fi

if command -v go >/dev/null 2>&1; then
  (cd backend && go vet ./... && go test ./...)
else
  warn_or_fail "本机未安装 go，后端检查将由 GitHub Actions CI 执行"
fi

log "全部可用自检项通过"
