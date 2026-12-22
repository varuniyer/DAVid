#!/bin/bash
# Syncs a calendar and an address book between a directory and the david binary that the first argument
# names, with vdirsyncer, and fails unless each side receives the other's changes.
set -euo pipefail
david=$(realpath "$1")
work=$(mktemp -d)
trap 'kill $server; rm -rf "$work"' EXIT
mkdir -p "$work"/{data,status,calendars/work,addressbooks/people}
# "david hash" reads the password from a terminal alone, so script runs it on a pseudoterminal.
script --quiet --return --command "'$david' hash > '$work/hash'" /dev/null <<< 'client-test-password' > /dev/null
"$david" -listen 127.0.0.1:5233 -data-directory "$work/data" -user tester -password-hash "$work/hash" &
server=$!

event() {
    printf 'BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//david//test//EN\r\nBEGIN:VEVENT\r\nUID:%s\r\nDTSTAMP:20260105T090000Z\r\nDTSTART:20260105T090000Z\r\nDTEND:20260105T100000Z\r\nSUMMARY:%s\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n' "$1" "$2"
}
event local 'from the client' > "$work/calendars/work/local.ics"
for number in 1 2; do
    printf 'BEGIN:VCARD\r\nVERSION:3.0\r\nUID:card-%s\r\nFN:Person %s\r\nN:Person;%s;;;\r\nEND:VCARD\r\n' $number $number $number > "$work/addressbooks/people/card-$number.vcf"
done
{
    printf '[general]\nstatus_path = "%s/status"\n' "$work"
    for pair in 'calendars caldav .ics' 'addressbooks carddav .vcf'; do
        read -r name type extension <<< "$pair"
        printf '[pair %s]\na = "%s_local"\nb = "%s_remote"\ncollections = ["from a", "from b"]\n' $name $name $name
        printf '[storage %s_local]\ntype = "filesystem"\npath = "%s/%s"\nfileext = "%s"\n' $name "$work" $name $extension
        printf '[storage %s_remote]\ntype = "%s"\nurl = "http://127.0.0.1:5233/"\nusername = "tester"\npassword = "client-test-password"\n' $name $type
    done
} > "$work/config"
sync() {
    vdirsyncer -c "$work/config" sync
}

# vdirsyncer asks before it creates each collection that the server lacks.
(yes || true) | vdirsyncer -c "$work/config" discover
sync
test -f "$work/data/calendars/work/local.ics"
test -f "$work/data/addressbooks/people/card-1.vcf"

event server 'from the server' > "$work/server.ics"
curl --fail --silent --config - --upload-file "$work/server.ics" http://127.0.0.1:5233/calendars/work/server.ics <<< 'user = "tester:client-test-password"'
event local 'edited by the client' > "$work/calendars/work/local.ics"
rm "$work/addressbooks/people/card-1.vcf"
sync
test -f "$work/calendars/work/server.ics"
grep -q 'edited by the client' "$work/data/calendars/work/local.ics"
test ! -e "$work/data/addressbooks/people/card-1.vcf"
test -f "$work/data/addressbooks/people/card-2.vcf"
echo "vdirsyncer synced both directions"
