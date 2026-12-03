#!/bin/sh
# default: GUI-subsystem build (no console). Pass "cli" to keep the console.
# if [ "$1" = "cli" ]; then
    GOOS=windows GOARCH=amd64 go build -o vrcps-cli.exe .
# else
    GOOS=windows GOARCH=amd64 go build -ldflags "-H windowsgui" -o vrcps.exe .
# fi
