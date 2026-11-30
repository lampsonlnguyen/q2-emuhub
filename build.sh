#!/bin/sh
set -eu
cd "$(dirname "$0")"
stage=dist/.emuhub
mkdir -p "$stage"
CGO_ENABLED=0 GOOS=linux GOARCH=mipsle GOMIPS=softfloat go build -trimpath -ldflags="-s -w -buildid=" -o "$stage/q2-emuhub" .
cp card/q2app "$stage/"
rm -rf "$stage/artwork" && mkdir -p "$stage/artwork"
cp assets/sprites/*.png assets/sprites/*.gif "$stage/artwork/" # shipped as files: users can look and change
cp "${Q2_CA_FILE:-/etc/ssl/certs/ca-certificates.crt}" "$stage/cacert.pem"
python3 tools/icons.py "$stage"
python3 tools/package.py "$stage" dist/q2-emuhub.zip
