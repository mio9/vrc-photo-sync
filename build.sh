#!/bin/sh
# default: builds both binaries (CLI keeps the console; GUI hides it).
# version is injected into main via -X main.version=... (see main.go):
# the vX.Y.Z tag on HEAD if present, otherwise the short commit hash.
TAG=$(git describe --tags --match 'v[0-9]*' --exact-match 2>/dev/null)
if [ -n "$TAG" ]; then
    VERSION=${TAG#v}
else
    VERSION=$(git rev-parse --short HEAD)
fi
GOOS=windows GOARCH=amd64 go build -ldflags "-X main.version=$VERSION" -o vrcps-cli.exe .;
GOOS=windows GOARCH=amd64 go build -ldflags "-H windowsgui -X main.version=$VERSION" -o vrcps.exe .;
