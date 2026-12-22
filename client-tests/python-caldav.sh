#!/bin/bash
# Runs the server tests of python-caldav's latest release against the david binary that the first
# argument names, with python-caldav.yaml as the suite's entry for david.
set -euo pipefail
david=$(realpath "$1")
entry=$(dirname "$(realpath "$0")")/python-caldav.yaml
work=$(mktemp -d)
trap 'kill $server; rm -rf "$work"' EXIT
mkdir "$work/data"
# "david hash" reads the password from a terminal alone, so script runs it on a pseudoterminal.
script --quiet --return --command "'$david' hash > '$work/hash'" /dev/null <<< 'client-test-password' > /dev/null
"$david" -listen 127.0.0.1:5234 -data-directory "$work/data" -user tester -password-hash "$work/hash" &
server=$!

# GitHub redirects the page of the latest release to the page of its tag.
latest=$(curl --fail --silent --output /dev/null --write-out '%{redirect_url}' https://github.com/python-caldav/caldav/releases/latest)
git clone --quiet --depth 1 --branch "${latest##*/}" https://github.com/python-caldav/caldav "$work/caldav"
cp "$entry" "$work/caldav/tests/caldav_test_servers.yaml"
python3 -m venv "$work/venv"
# With caldav-server-tester, the suite also probes david and fails when a feature differs from the entry.
"$work/venv/bin/pip" install --quiet "$work/caldav[test]" caldav-server-tester
cd "$work/caldav"
PYTHON_CALDAV_TEST_EMBEDDED=0 PYTHON_CALDAV_TEST_DOCKER=0 "$work/venv/bin/python" -I -m pytest -p no:cacheprovider -rs -k david tests/test_caldav.py tests/test_async_integration.py
echo "david passed the server tests of python-caldav ${latest##*/}"
