#!/usr/bin/env bash
# Build a multi-platform Docker image and push it to GHCR.
#
# Usage:
#   ./scripts/push-image.sh [tag]
#
# tag defaults to "latest". Pass a version string to tag a specific release,
# e.g. ./scripts/push-image.sh 1.2.3
#
# Requires:
#   - docker buildx with a builder that supports linux/amd64 (and optionally
#     linux/arm64 if your NAS is ARM)
#   - `docker login ghcr.io` already done (or GITHUB_TOKEN set)

set -euo pipefail

REGISTRY="ghcr.io/chickey/prusa-connect"
TAG="${1:-latest}"

git pull

BUILD_VERSION="$(git rev-parse HEAD)"

echo "Building $REGISTRY:$TAG (commit $BUILD_VERSION)"

docker buildx build \
  --platform linux/amd64 \
  --push \
  --tag "$REGISTRY:$TAG" \
  --build-arg "BUILD_VERSION=$BUILD_VERSION" \
  --file docker/server/Dockerfile \
  .

echo "Done — pushed $REGISTRY:$TAG"
