#!/bin/sh
# default: GUI-subsystem build (no console). Pass "cli" to keep the console.
GOOS=windows GOARCH=amd64 go build -o vrcps-cli.exe .;
GOOS=windows GOARCH=amd64 go build -ldflags "-H windowsgui" -o vrcps.exe .;
