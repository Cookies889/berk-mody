#!/bin/sh
# Buduje aplikację na Windows i Linuksa. Użycie: ./buduj.sh 1.1.0
set -e
W=${1:-1.1.0}
cd "$(dirname "$0")/app"
mkdir -p ../dist
F="-s -w -X main.wersjaAplikacji=$W"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="$F" -o ../dist/Berk-Mody.exe .
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="$F" -o ../dist/berk-mody-linux .
echo "Zbudowano $W"
