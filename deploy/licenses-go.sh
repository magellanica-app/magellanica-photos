#!/bin/sh
# Writes the license texts of Go and of every module the given packages are built from, as their
# licenses ask of whoever hands out the binaries. Run in the module's folder with the
# environment of the build, which decides what is linked.
# Usage: licenses-go.sh OUT PACKAGE...
set -eu
out=$1
shift
packages=$(mktemp)
# The transcoder is built from no module but its own, and then only the license of Go goes in.
go list -deps -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}} {{.Module.Version}} {{.Module.Dir}} {{.Dir}}{{end}}{{end}}' "$@" > "$packages"

# A part of a module may carry a license of its own: look from each package up to the module's root.
files=$(mktemp)
while read -r module version root dir; do
    [ -n "$module" ] || continue
    while :; do
        find "$dir" -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'LICENCE*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) ! -name '*.go' |
            while read -r file; do echo "$module $version ${file#"$root"/} $file"; done
        [ "$dir" = "$root" ] && break
        dir=$(dirname "$dir")
    done
done < "$packages" | sort -u > "$files"

for module in $(awk 'NF {print $1}' "$packages" | sort -u); do
    awk -v m="$module" '$1 == m && toupper($3) !~ /(^|\/)NOTICE[^\/]*$/ {found = 1} END {exit !found}' "$files" ||
        { echo "no license file in $module" >&2; exit 1; }
done

mkdir -p "$(dirname "$out")"
{
    printf '==== Go %s ====\n\n' "$(go env GOVERSION)"
    cat "$(go env GOROOT)/LICENSE"
    while read -r module version name file; do
        printf '\n==== %s %s: %s ====\n\n' "$module" "$version" "$name"
        cat "$file"
    done < "$files"
} > "$out"
