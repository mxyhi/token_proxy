#!/bin/sh
# leandeps.sh <dir>: copies Wails into <dir> with one change, writes
# <dir>/go.mod that builds magpie with that copy, and prints the -modfile
# flag for it. The desktop app's release builds use it.
#
# The linker drops an exported method nothing calls, unless a reachable
# function calls reflect's Method, or MethodByName with a name it can't
# know: then it keeps every exported method of every reachable type
# (TestNothingKeepsEveryMethod). One such call is in the desktop app:
# Wails binds each service's methods through reflect (getMethods in
# pkg/application/bindings.go), and App.Run reaches it. magpie binds no
# services (TestGUIBindsNoServices), so the copy's getMethods says so and
# the upstream one is getMethodsReflect, linked by nothing.
#
# (go-toast's text/template was another: third_party/go-toast leaves it out
# of every build.)
#
# It takes ~9MB from the Windows and macOS apps. The Linux app
# keeps every method anyway: godbus exports Wails' tray menu through
# reflect.
set -eu
# The modules go.mod names, not a go.work of the caller's.
export GOWORK=off
dir=$1
root=$(pwd)
mkdir -p "$dir"
dir=$(cd "$dir" && pwd)

copy() { # copy <module> <name>: a writable copy of the module go.mod uses
	src=$(go list -m -f '{{.Dir}}' "$1")
	if [ -z "$src" ] || [ ! -d "$src" ]; then
		# a fresh module cache may not hold it yet (#9823)
		go mod download "$1" >&2 || true
		src=$(go list -m -f '{{.Dir}}' "$1")
	fi
	if [ -z "$src" ] || [ ! -d "$src" ]; then
		echo "leandeps.sh: $1 is not downloaded (go mod download)" >&2
		exit 1
	fi
	rm -rf "${dir:?}/$2"
	cp -R "$src" "$dir/$2"
	chmod -R u+w "$dir/$2"
}

# patch <file> <awk program>: rewrites file, failing when the program
# didn't find what it changes (it exits 3).
patch() {
	awk "$2" "$1" > "$1.new" || {
		echo "leandeps.sh: $1 is not as this script expects; check the upstream change" >&2
		exit 1
	}
	mv "$1.new" "$1"
}

copy github.com/wailsapp/wails/v3 wails
patch "$dir/wails/pkg/application/bindings.go" '
/^func getMethods\(value any\) \(\[\]\*BoundMethod, error\) \{$/ {
	print "// magpie (build/leandeps.sh): magpie binds no services, and reflect"
	print "// here keeps every exported method of every type in the binary."
	print "func getMethods(value any) ([]*BoundMethod, error) {"
	print "\treturn nil, fmt.Errorf(\"this build of magpie binds no services: %T\", value)"
	print "}"
	print ""
	print "func getMethodsReflect(value any) ([]*BoundMethod, error) {"
	done = 1; next
}
{ print }
END { if (!done) exit 3 }'

# go.mod with the replace, beside a copy of go.sum: -modfile keeps
# the build in module mode, so it resolves every module as any other
# build does. A replace is relative to magpie's root when the copies
# are under it, which keeps the builder's folders out of the binary.
at=$dir
case $dir in "$root"/*) at=./${dir#"$root"/} ;; esac
cp "$root/go.mod" "$dir/go.mod"
cp "$root/go.sum" "$dir/go.sum"
{
	echo
	echo "replace github.com/wailsapp/wails/v3 => $at/wails"
} >> "$dir/go.mod"
echo "-modfile=$dir/go.mod"
