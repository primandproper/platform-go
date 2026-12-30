#!/usr/bin/env bash
set -euo pipefail

# Fail if the code tours in .tours/ have fallen behind the code
# Usage: lint_tours.sh
#
# Linux runners get the pinned release. Anywhere else uses the installed app,
# whose command line is the same binary.

DOCENT_VERSION="v0.8.0"
DOCENT_LINUX_SHA256="b625afc4d51d941966f8a6fc7de87e35f1945d7601ea2a495cc3a20854963396"

PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

if command -v docent &> /dev/null; then
  DOCENT="docent"
elif [ "$(uname -s)-$(uname -m)" = "Linux-x86_64" ]; then
  DOCENT="${PROJECT_ROOT}/artifacts/docent-${DOCENT_VERSION}"

  if [ ! -x "${DOCENT}" ]; then
    mkdir -p "$(dirname "${DOCENT}")"
    curl --fail --silent --show-error --location --retry 3 --output "${DOCENT}.download" \
      "https://github.com/primandproper/docent/releases/download/${DOCENT_VERSION}/docent-linux-amd64"
    echo "${DOCENT_LINUX_SHA256}  ${DOCENT}.download" | sha256sum --check --quiet
    chmod +x "${DOCENT}.download"
    mv "${DOCENT}.download" "${DOCENT}"
  fi
else
  echo "docent isn't installed: brew install --cask primandproper/tap/docent" >&2
  exit 1
fi

"${DOCENT}" check "${PROJECT_ROOT}"
