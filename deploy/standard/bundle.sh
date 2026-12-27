#!/usr/bin/env bash
# Run on the build host. Packages images only. No containers are started.
set -euo pipefail
umask 077
[[ $# == 1 ]] || { echo 'bundle.sh NEW_RELEASE_DIRECTORY' >&2; exit 2; }
mkdir -m 700 "$1"
dest=$(cd "$1" && pwd -P)
here=$(cd "$(dirname "$0")" && pwd -P)
cd "$here/../.."
ref=133ed0675a96815b5fad20c748b6f804c0b88c0c
tag=${ref:0:8}
stage=$(mktemp -d)
echo "构建临时目录 $stage"
git archive "$ref" | tar -x -C "$stage"
cp "$here"/{compose.yaml,config.py,snapshot.sh,permissions-import.sql,permissions-review.sql,check.sql,README.md,admin.md} "$dest/"
cp "$stage"/docs/solutions/返修受理规范*.docx "$dest/"
cd "$stage"
# Only modify the archived standard build. The default log includes the
# entire request target, including invitation tokens and search terms.
sed -E 's@^([[:space:]]*)access_log [^;]*;@\1access_log off;@' frontend/nginx.conf > frontend/nginx.standard
grep -Eq '^[[:space:]]*access_log off;' frontend/nginx.standard
mv frontend/nginx.standard frontend/nginx.conf
docker build -f docker/Dockerfile.app --build-arg "COMMIT_ID_ARG=$ref" --build-arg "VERSION_ARG=ek-$tag" -t "ek/standard-app:$tag" .
docker build -f docker/Dockerfile.docreader -t "ek/standard-reader:$tag" .
docker build --build-arg "VITE_FRONTEND_COMMIT=$ref" -t "ek/standard-ui:$tag" frontend
cd "$dest"
images=()
while read -r name; do
  case "$name" in
    ek/*) [[ "$name" == *":$tag" ]] || exit 1 ;;
    *) docker pull "$name" ;;
  esac
  images+=("$name")
  image_id=$(docker image inspect --format '{{.Id}}' "$name")
  [[ -n "$image_id" ]] || exit 1
  printf '%s %s\n' "$name" "$image_id" >> images.lock
done < <(awk '$1=="image:" {print $2}' compose.yaml)
[[ ${#images[@]} == 5 ]]
docker image save -o images.tar "${images[@]}"
sha256sum images.tar images.lock compose.yaml config.py snapshot.sh *.sql *.md *.docx > SHA256SUMS
