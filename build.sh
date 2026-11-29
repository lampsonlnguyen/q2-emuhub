#!/bin/sh
set -eu
cd "$(dirname "$0")"
stage=dist/.ipodgames
mkdir -p "$stage"
CGO_ENABLED=0 GOOS=linux GOARCH=mipsle GOMIPS=softfloat go build -trimpath -ldflags="-s -w -buildid=" -o "$stage/q2-ipodgames" .
cp card/q2app card/run "$stage/"
cp "${Q2_CA_FILE:-/etc/ssl/certs/ca-certificates.crt}" "$stage/cacert.pem"
python3 tools/package.py "$stage" dist/q2-ipodgames.zip
