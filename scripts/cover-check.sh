#!/bin/sh
# Fail when a domain package is below the statement coverage floor
# (software-testing skill: floor on domain/service packages, not a global number).
#
# Usage: scripts/cover-check.sh <coverprofile> <floor-percent> <package-dir>...
#   e.g. scripts/cover-check.sh .gotmp/coverage.out 80 internal/auth internal/devices
set -eu

profile=$1
floor=$2
shift 2
module=$(go list -m)

status=0
for pkg in "$@"; do
	# Profile lines: <module>/<dir>/<file>.go:<range> <statements> <hit-count>
	pct=$(awk -v prefix="$module/$pkg/" '
		index($1, prefix) == 1 {
			rest = substr($1, length(prefix) + 1)
			if (index(rest, "/") > 0) next   # sub-package, counted on its own
			total += $2
			if ($3 > 0) covered += $2
		}
		END { if (total == 0) print "none"; else printf "%.1f", covered * 100 / total }
	' "$profile")
	if [ "$pct" = "none" ]; then
		echo "cover-check: $pkg has no coverage data"
		status=1
	elif awk -v p="$pct" -v f="$floor" 'BEGIN { exit !(p < f) }'; then
		echo "cover-check: $pkg $pct% < $floor%"
		status=1
	else
		echo "cover-check: $pkg $pct%"
	fi
done
exit $status
