#!/usr/bin/env bash
# Copyright 2026 NAEOS contributors
# SPDX-License-Identifier: Apache-2.0

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

if [[ ! -f VERSION ]]; then
  echo "VERSION file is missing" >&2
  exit 1
fi

version="$(tr -d '[:space:]' < VERSION)"
if [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "VERSION must contain a plain semantic version (x.y.z); got: '$version'" >&2
  exit 1
fi

check_contains() {
  local file="$1"
  local expected="$2"
  if ! grep -Fq -- "$expected" "$file"; then
    printf 'Version consistency check failed: %s must contain:\n  %s\n' "$file" "$expected" >&2
    exit 1
  fi
}

go_version="$(awk '$1 == "go" { print $2; exit }' go.mod)"
if [[ ! "$go_version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "go.mod must declare a semantic Go version; got: '$go_version'" >&2
  exit 1
fi

check_contains README.md "NAEOS ${version}** is the current documented software release."
check_contains README.md "Active development · NAEOS ${version}**"
check_contains ROADMAP.md "- **Current documented release:** NAEOS ${version} (VERSION)"
check_contains WHITEPAPER.md "| **Software Release Baseline** | v${version}"
check_contains WHITEPAPER.md "software release v${version} and engineering milestone P1.11."
check_contains WHITEPAPER-EN.md "| **Software Release Baseline** | v${version}"
check_contains WHITEPAPER-EN.md "software release v${version} and engineering milestone P1.11."
check_contains site/content/whitepaper.md "| **Software Release Baseline** | v${version} |"
check_contains site/content/whitepaper.md "| **Engineering Milestone Baseline** | P1.11 — Independent Verifier CLI (DONE) |"
check_contains site/content/whitepaper.md "software release v${version} and engineering milestone P1.11."
check_contains site/content/id/whitepaper.md "| **Versi Platform** | v${version} (versi rilis saat ini) |"
check_contains site/content/id/whitepaper.md "software release v${version} dan engineering milestone P1.11."
check_contains site/lib/site.ts "version: \"${version}\","
check_contains site/data/status.json "\"version\": \"${version}\","
check_contains site/content/blog/ecommerce-end-to-end-tutorial.md "naeos version   # should print ${version}"
check_contains site/content/id/blog/ecommerce-end-to-end-tutorial.md "naeos version   # seharusnya mencetak ${version}"

check_contains README.md "NAEOS targets Go **${go_version} or later**"
check_contains site/content/id/whitepaper.md "Mewujudkan **kedaulatan teknologi**:"
check_contains site/data/status.json "\"source\": \"static\""

check_contains WHITEPAPER.md "| **Status** | Public Draft |"
check_contains WHITEPAPER.md "### Current public proof scope"
check_contains WHITEPAPER.md "- **v${version}**"
check_contains WHITEPAPER-EN.md "| **Status** | Public Draft |"
check_contains site/content/whitepaper.md "| **Status** | Public Draft |"
check_contains site/content/whitepaper.md "### Current public proof scope"
check_contains site/content/whitepaper.md "- **v${version}**"
check_contains site/content/id/whitepaper.md "| **Status** | Public Draft |"
check_contains site/content/id/whitepaper.md "| **Milestone Engineering** | P1.11 — Independent Verifier CLI (DONE) |"
check_contains site/content/id/whitepaper.md "### Cakupan proof publik saat ini"
check_contains site/content/id/whitepaper.md "- **v${version}**"
check_contains site/content/about.md "it does not execute a production side effect."
check_contains site/content/id/about.md "tidak menjalankan side effect produksi."
check_contains site/content/faq.md "Does the public Control Plane execute real actions?"
check_contains site/content/id/faq.md "Apakah Public Control Plane menjalankan aksi nyata?"
check_contains site/content/status.md "The page requests fresh HTTP/WebSocket and GitHub telemetry when loaded."
check_contains site/content/id/status.md "Halaman ini meminta telemetry HTTP/WebSocket dan GitHub terbaru saat dibuka."
check_contains site/components/views/StatusView.tsx "This page checks services and GitHub when loaded."
check_contains "site/app/[lang]/page.tsx" "The public demo evaluates an authorization request and records the decision;"
check_contains site/content/id/_index.md "Engineering Control Plane untuk AI Coding Agents"
check_contains site/content/comparison.md "repository-level features; it does not imply"
check_contains site/content/id/comparison.md "Perbandingan berikut mencakup fitur pada level repository"
check_contains site/content/terms.md "engineering control plane for AI coding agents"
check_contains site/content/id/terms.md "engineering control plane open-source untuk AI coding agents"
check_contains site/lib/i18n/en.json "Windsurf"
check_contains site/lib/i18n/id.json "Windsurf"
check_contains site/lib/i18n/en.json "7 supported targets"
check_contains site/lib/i18n/id.json "7 target yang didukung"
if grep -Eq "production-grade|production-ready" site/lib/i18n/en.json ||
   grep -Eq "siap produksi|kode produksi" site/lib/i18n/id.json; then
  echo "Generated artifacts must not be described as production-ready by default." >&2
  exit 1
fi
check_contains WHITEPAPER.md "for 7 target tools:"
check_contains site/content/whitepaper.md "Windsurf"
check_contains site/content/id/whitepaper.md "Windsurf"
if [[ "$(grep -c "C --> WIND" site/content/whitepaper.md)" -ne 1 || "$(grep -c "C --> WIND" site/content/id/whitepaper.md)" -ne 1 ]]; then
  echo "Each website whitepaper must list the Windsurf compiler target exactly once." >&2
  exit 1
fi

if ! cmp -s WHITEPAPER.md WHITEPAPER-EN.md; then
  echo "WHITEPAPER.md and WHITEPAPER-EN.md must remain identical." >&2
  exit 1
fi

if grep -Fq "Platform health metrics (current)" WHITEPAPER.md site/content/whitepaper.md ||
   grep -Fq "Metrik kesehatan platform (saat ini)" site/content/id/whitepaper.md; then
  echo "Undated platform health metrics must not be published as current." >&2
  exit 1
fi

echo "Public release references are consistent with VERSION=$version."
