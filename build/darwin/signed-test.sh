#!/bin/sh
# Go signs arm64 test binaries, not Intel ones. These two tests ask macOS
# for their own CDHash. Sign the finished binary, after Go writes its build ID.
set -eu
case "$1" in
  */farend.test|*/live.test)
    /usr/bin/codesign --sign - "$1"
    /usr/bin/codesign --verify --strict "$1"
    ;;
esac
exec "$@"
