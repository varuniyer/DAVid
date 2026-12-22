#!/bin/bash
# Syncs a directory with the files tree of the david binary that the first argument names, once as plain files and once through
# a crypt remote, with rclone, and fails unless each sync reproduces the directory.
set -euo pipefail
david=$(realpath "$1")
work=$(mktemp -d)
trap 'kill $server; rm -rf "$work"' EXIT
mkdir -p "$work"/{data,source,restored,restored-crypt}
# "david hash" reads the password from a terminal alone, so script runs it on a pseudoterminal.
script --quiet --return --command "'$david' hash > '$work/hash'" /dev/null <<< 'client-test-password' > /dev/null
"$david" -listen 127.0.0.1:5234 -data-directory "$work/data" -user tester -password-hash "$work/hash" &
server=$!
mkdir -p "$work/source/nested/deeper" "$work/source/empty"
echo 'first' > "$work/source/a.txt"
echo 'second' > "$work/source/nested/b.txt"
head -c 5000000 /dev/urandom > "$work/source/nested/deeper/random.bin"
export RCLONE_CONFIG="$work/rclone.conf"
password=$(rclone obscure client-test-password)
{
    printf '[files]\ntype = webdav\nurl = http://127.0.0.1:5234/files\nvendor = other\nuser = tester\npass = %s\n' "$password"
    printf '[crypt]\ntype = crypt\nremote = files:crypt\npassword = %s\n' "$password"
} > "$RCLONE_CONFIG"
# david stores each upload with the time of its arrival, so a size comparison decides what rclone changes.
for remote in files:plain crypt:; do
    rclone mkdir "$remote"
    rclone sync --create-empty-src-dirs --size-only "$work/source" "$remote"
    rclone check --download "$work/source" "$remote"
done
test "$(ls "$work/data/files/plain")" = "$(ls "$work/source")"
echo 'edited and longer' > "$work/source/a.txt"
rm "$work/source/nested/b.txt"
for remote in files:plain crypt:; do
    rclone sync --create-empty-src-dirs --size-only "$work/source" "$remote"
    rclone check --download "$work/source" "$remote"
done
rclone copy --create-empty-src-dirs files:plain "$work/restored"
rclone copy --create-empty-src-dirs crypt: "$work/restored-crypt"
diff --recursive "$work/source" "$work/restored"
diff --recursive "$work/source" "$work/restored-crypt"
test ! -e "$work/data/files/plain/nested/b.txt"
! grep --recursive --quiet 'edited and longer' "$work/data/files/crypt"
echo "rclone synced the files tree in both forms"
