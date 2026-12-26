#!/bin/sh

set -eu

cd "$(dirname "$0")/.."

: "${DATABASE_URL:?set DATABASE_URL to an empty database}"

run() {
    psql "$DATABASE_URL" -X -q -v ON_ERROR_STOP=1 -f "$1" >/dev/null
}

up() {
    for file in migrations/*.up.sql; do
        run "$file"
    done
}

down() {
    for file in $(ls migrations/*.down.sql | sort -r); do
        run "$file"
    done
}

up
down
up
run scripts/migration_checks.sql
down

echo "Migration checks passed."
