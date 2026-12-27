---
title: Installation
description: Detailed installation instructions for NAEOS on all platforms.
---

## Go Install (Recommended)

Requires Go 1.26.11+:

```bash
go install github.com/NAEOS-foundation/naeos/cmd/naeos@latest
```

## Docker

```bash
IMAGE_REF='ghcr.io/naeos-foundation/naeos@sha256:<digest-from-release-summary>'
docker pull "$IMAGE_REF"
```

Obtain the immutable OCI digest reference from the successful release workflow summary; do not use the mutable `latest` tag for production deployments.

Verify the installation:

```bash
docker run --rm "$IMAGE_REF" naeos version
```

## Build from Source

```bash
git clone https://github.com/NAEOS-foundation/naeos.git
cd naeos
make build
```

The binary will be available at `./naeos`.

## Binary Releases

Download the latest binary for your platform from the [GitHub Releases page](https://github.com/NAEOS-foundation/naeos/releases).

Supported platforms:
- Linux (amd64, arm64)
- macOS (amd64, arm64)
- Windows (amd64)

## Verify Installation

```bash
naeos version
```

## Configuration

NAEOS uses a YAML configuration file. Create one with:

```bash
naeos init
```

This creates `naeos.yaml` in your current directory with sensible defaults.