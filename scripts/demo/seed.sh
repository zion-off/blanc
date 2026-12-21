#!/bin/sh
set -eu

blanc status add in-review --name "In review" --category active >/dev/null

for list in Backlog "Release 2.4" Docs Infra; do
  blanc list add "$list" >/dev/null
done

add() {
  blanc item add "$1" "$2" --status "$3" ${4:+--assignee "$4"} >/dev/null
}

add Backlog "Fix flaky login test" todo ""
add Backlog "Paginate the audit log" in-progress sam
add Backlog "Rate-limit resets" in-review priya
add Backlog "Drop the /v1/export route" blocked sam
add Backlog "Cache feature flag lookups" todo ""
add Backlog "Fix deleted-user 404" "done" priya

add "Release 2.4" "Bump the SDK to 3.1" "done" sam
add "Release 2.4" "Write the upgrade notes" in-progress priya
add "Release 2.4" "Test the Windows installer" todo ""
add "Release 2.4" "Tag the release candidate" todo sam
add "Release 2.4" "Announce in #releases" todo ""

add Docs "Document webhook retries" in-progress priya
add Docs "Add SSO troubleshooting" todo ""
add Docs "Fix API reference links" "done" sam
add Docs "Record onboarding video" cancelled ""

add Infra "Rotate staging credentials" in-review sam
add Infra "Move CI to larger runners" in-progress ""
add Infra "Alert on queue depth" todo ""
add Infra "Delete unused S3 buckets" "done" priya

blanc list edit Backlog --meta claude.cwd="~/acme-api" -q
blanc item edit 1 --notes "test_token_is_valid_right_after_login sleeps 0.9s against a 1.0s token lifetime, so it fails when CI is slow. Stop it depending on real time." -q
