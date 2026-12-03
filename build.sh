#!/bin/sh
# default: builds both binaries (CLI keeps the console; GUI hides it).
# version is injected into main via -X main.version=... (see main.go).
VERSION=0.1.0
GOOS=windows GOARCH=amd64 go build -ldflags "-X main.version=$VERSION" -o vrcps-cli.exe .;
GOOS=windows GOARCH=amd64 go build -ldflags "-H windowsgui -X main.version=$VERSION" -o vrcps.exe .;
