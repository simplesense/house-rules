#!/bin/sh
# usage: ./build.sh https://your-dashboard-address
set -e
cd "$(dirname "$0")"; mkdir -p dist
(cd agent && GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui -X main.Server=$1" -o ../dist/HouseRules.exe .)
makensis -V2 -WX installer/setup.nsi
ls -la dist
