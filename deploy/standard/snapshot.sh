#!/usr/bin/env bash
# Use a trusted offline PostgreSQL dump taken after all writers stopped.
set -euo pipefail
umask 077

checksum() {
  if command -v sha256sum >/dev/null; then
    sha256sum "$@"
  else
    shasum -a 256 "$@"
  fi
}

case "${1:-}" in
  pack)
    [[ $# == 4 ]] || exit 2
    src=$(cd "$2" && pwd -P)
    [[ -s "$3" && -s "$src/.env" && -s "$src/compose.yaml" && -s "$src/images.lock" && -d "$src/files" ]]
    mkdir -m 700 "$4"
    dest=$(cd "$4" && pwd -P)
    case "$dest/" in "$src/"*) echo "备份目录必须在实例目录之外" >&2; exit 1;; esac
    cat "$3" > "$dest/database.dump"
    tar -C "$src" -czf "$dest/instance.tar.gz" .env compose.yaml images.lock files
    (cd "$dest" && checksum database.dump instance.tar.gz > SHA256SUMS)
    ;;
  verify|unpack)
    [[ $# == 2 && "$1" == verify || $# == 3 && "$1" == unpack ]] || exit 2
    src=$(cd "$2" && pwd -P)
    (cd "$src" && checksum database.dump instance.tar.gz | cmp - SHA256SUMS)
    tar -tzf "$src/instance.tar.gz" >/dev/null
    if [[ "$1" == unpack ]]; then
      mkdir -m 700 "$3"
      tar -xzf "$src/instance.tar.gz" -C "$3"
      chmod 600 "$3/.env"
    fi
    ;;
  *)
    echo 'snapshot.sh pack INSTANCE DUMP NEW_BACKUP | verify BACKUP | unpack BACKUP NEW_INSTANCE' >&2
    exit 2
    ;;
esac
