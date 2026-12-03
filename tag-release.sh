#!/bin/bash
set -euo pipefail

usage() {
	cat <<'EOF'
Usage: ./tag-release.sh [--dry-run]
       ./tag-release.sh --check [VERSION]

Releases the version in the VERSION file for every module of go.work:

  1. checks that the branch is master, the working tree is clean,
     HEAD equals origin/master, CHANGELOG.md has a heading for the version,
     cmd/gofs requires the version of the go-fs modules with the checksums
     of HEAD (./gofs-require.sh --check) and none of the release tags
     exists yet, so no existing tag is ever moved; that every module path
     is unger.software/go-fs[/<dir>] and the version is above
     v1.0.0-rc.8, the last version of the old module path
     github.com/ungerik/go-fs: a tag is a version of both paths, because
     unger.software sends the go command to this repository, and the
     go.mod of the tagged commit decides which path it belongs to;
  2. creates the annotated tags vX for the root module and <dir>/vX for
     every other module, except the tools module, which only pins
     development tools and is never tagged;
  3. pushes all tags in one atomic push and checks that they all point
     at HEAD on origin;
  4. creates the GitHub release vX with the CHANGELOG.md section of the
     version as notes, as a pre-release if the version has a -suffix;
  5. warms the Go module proxy, so the new versions are available at once.

--dry-run   runs all checks and prints the commands and release notes
            without tagging, pushing or publishing anything.
            It fails if a real run would fail.
--check     checks that the tags of all modules for VERSION (default: the
            VERSION file) exist and point at one commit.
EOF
}

die() {
	echo "error: $*" >&2
	exit 1
}

cd "$(dirname "$0")"

module_root=unger.software/go-fs
# The tags up to this version are versions of github.com/ungerik/go-fs,
# the later ones of unger.software/go-fs
last_github_version=v1.0.0-rc.8

dry_run=false
check=false
version=""
while [ $# -gt 0 ]; do
	case "$1" in
	--dry-run) dry_run=true ;;
	--check) check=true ;;
	-h | --help)
		usage
		exit 0
		;;
	-*)
		usage >&2
		die "unknown option $1"
		;;
	*)
		$check || die "a version argument is only accepted with --check, releases use the VERSION file"
		version=$1
		;;
	esac
	shift
done

if [ -z "$version" ]; then
	[ -f VERSION ] || die "VERSION file not found"
	version=$(tr -d '[:space:]' <VERSION)
fi
semver_re='^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$'
[[ $version =~ $semver_re ]] || die "invalid version \"$version\", expected vMAJOR.MINOR.PATCH with an optional -suffix"

# Collect the module paths and the release tags of all modules except tools.
# The tag prefix of a module is its directory relative to the repository root.
gowork=$(go env GOWORK)
[ -n "$gowork" ] && [ "$gowork" != off ] || die "no go.work workspace found"
root=$(dirname "$gowork")
module_list=$(go list -m -f '{{.Path}} {{.Dir}}')
module_paths=""
tags=""
while read -r path dir; do
	case "$dir" in
	"$root") prefix="" ;;
	"$root/tools") continue ;;
	"$root"/*) prefix="${dir#"$root"/}/" ;;
	*) die "module $path in $dir is not inside the repository $root" ;;
	esac
	module_paths="$module_paths $path"
	tags="$tags $prefix$version"
done <<<"$module_list"

if $check; then
	status=0
	first=""
	for tag in $tags; do
		if ! commit=$(git rev-parse -q --verify "refs/tags/$tag^{commit}"); then
			echo "error: tag $tag does not exist" >&2
			status=1
			continue
		fi
		echo "$tag -> $commit"
		if [ -z "$first" ]; then
			first=$commit
		elif [ "$commit" != "$first" ]; then
			echo "error: tag $tag points at $commit, not at $first like the tags before it" >&2
			status=1
		fi
	done
	if [ $status -eq 0 ]; then
		echo "All module tags of $version point at one commit"
	fi
	exit $status
fi

# problem fails a real run at once; a dry run reports every problem
# and fails at the end.
problems=0
problem() {
	echo "error: $*" >&2
	$dry_run || exit 1
	problems=$((problems + 1))
}

# run prints a command and runs it, unless this is a dry run
run() {
	echo "+ $*"
	$dry_run || "$@"
}

# changelog_section prints the CHANGELOG.md section of the version without
# its heading and the blank lines around it. Headings can be written as
# "## v1.2.3 - 2026-01-02", "## [1.2.3] - 2026-01-02" or "## [v1.2.3]".
changelog_section() {
	local v=${version#v}
	# Bracket expressions instead of backslashes, which awk implementations
	# treat differently in dynamic regular expressions
	HEADING_RE="^## [[]?v?${v//./[.]}[]]?( |\$)" awk '
		found && /^## / { exit }
		found { lines[++n] = $0 }
		!found && $0 ~ ENVIRON["HEADING_RE"] { found = 1 }
		END {
			if (!found) exit 1
			first = 1
			while (first <= n && lines[first] ~ /^[ \t]*$/) first++
			last = n
			while (last >= first && lines[last] ~ /^[ \t]*$/) last--
			for (i = first; i <= last; i++) print lines[i]
		}
	' CHANGELOG.md
}

# semver_cmp prints -1, 0 or 1 if the version $1 is lower than, equal to or
# higher than the version $2, by the precedence rules of Semantic Versioning
semver_cmp() {
	awk -v a="$1" -v b="$2" '
		function cmp_ident(x, y,  xn, yn) {
			xn = x ~ /^[0-9]+$/
			yn = y ~ /^[0-9]+$/
			if (xn && yn) return (x + 0 < y + 0) ? -1 : (x + 0 > y + 0)
			if (xn) return -1
			if (yn) return 1
			return (x < y) ? -1 : (x > y)
		}
		function split_version(v, core, pre,  i) {
			sub(/^v/, "", v)
			sub(/[+].*/, "", v)
			i = index(v, "-")
			pre[0] = i ? substr(v, i + 1) : ""
			split(i ? substr(v, 1, i - 1) : v, core, ".")
		}
		BEGIN {
			split_version(a, ca, pa)
			split_version(b, cb, pb)
			for (i = 1; i <= 3; i++) {
				if (ca[i] + 0 != cb[i] + 0) { print (ca[i] + 0 < cb[i] + 0) ? -1 : 1; exit }
			}
			# A version without pre-release is above its pre-releases
			if (pa[0] == "" || pb[0] == "") { print (pa[0] == pb[0]) ? 0 : (pa[0] == "") ? 1 : -1; exit }
			na = split(pa[0], ia, ".")
			nb = split(pb[0], ib, ".")
			for (i = 1; i <= na && i <= nb; i++) {
				r = cmp_ident(ia[i], ib[i])
				if (r) { print r; exit }
			}
			print (na < nb) ? -1 : (na > nb)
		}
	'
}

echo "Releasing $version"

# Every tag of this script is a version of unger.software/go-fs, both by the
# module paths of HEAD and above the versions of github.com/ungerik/go-fs
while read -r path dir; do
	case "$dir" in
	"$root/tools") continue ;;
	"$root") want=$module_root ;;
	*) want="$module_root/${dir#"$root"/}" ;;
	esac
	rel=${dir#"$root"}
	rel=${rel#/}
	[ "$path" = "$want" ] || problem "${rel:-.}/go.mod declares $path, not $want: the tags after $last_github_version are versions of $module_root"
done <<<"$module_list"
[ "$(semver_cmp "$version" "$last_github_version")" = 1 ] ||
	problem "$version is not above $last_github_version: the tags up to $last_github_version are versions of github.com/ungerik/go-fs"

branch=$(git symbolic-ref --quiet --short HEAD || true)
[ "$branch" = master ] || problem "on branch ${branch:-(detached HEAD)}, releases are tagged on master"
[ -z "$(git status --porcelain)" ] || problem "the working tree is not clean"
git fetch --quiet origin master
head=$(git rev-parse HEAD)
[ "$head" = "$(git rev-parse origin/master)" ] || problem "HEAD $head is not origin/master, pull or push first"

if notes=$(changelog_section); then
	[ -n "$notes" ] || problem "the CHANGELOG.md section of $version is empty"
else
	problem "CHANGELOG.md has no heading for $version"
fi

# cmd/gofs releases with the go-fs modules of the same release. Its go.sum
# has the checksums of their tags, which have to match HEAD: a change on
# master after the release PR invalidates them.
./gofs-require.sh --check "$version" || problem "cmd/gofs isn't ready for the release of $version"

refspecs=""
for tag in $tags; do
	refspecs="$refspecs refs/tags/$tag"
done

# remote_ref prints the object name of ref in the git ls-remote output $1
remote_ref() {
	echo "$1" | awk -v ref="$2" '$2 == ref { print $1 }'
}

# shellcheck disable=SC2086 # word splitting of the refspec list is intended
remote_tags=$(git ls-remote --tags origin $refspecs)
for tag in $tags; do
	if git rev-parse -q --verify "refs/tags/$tag" >/dev/null; then
		problem "tag $tag already exists locally"
	fi
	if [ -n "$(remote_ref "$remote_tags" "refs/tags/$tag")" ]; then
		problem "tag $tag already exists on origin"
	fi
done

if ! command -v gh >/dev/null; then
	problem "the GitHub CLI gh is not installed"
elif ! gh auth status >/dev/null 2>&1; then
	problem "the GitHub CLI gh is not logged in, run gh auth login"
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
notes_file="$tmp/notes.md"
printf '%s\n' "${notes:-}" >"$notes_file"
if $dry_run; then
	echo "Release notes:"
	sed 's/^/    /' "$notes_file"
fi

for tag in $tags; do
	run git tag -a "$tag" -m "$tag"
done
# shellcheck disable=SC2086 # word splitting of the refspec list is intended
run git push --atomic origin $refspecs

if ! $dry_run; then
	# ls-remote with ref patterns doesn't list the peeled refs/tags/<tag>^{}
	# commits, so compare the tag objects on origin with the local ones,
	# which this script just created for HEAD
	# shellcheck disable=SC2086 # word splitting of the refspec list is intended
	remote_tags=$(git ls-remote --tags origin $refspecs)
	for tag in $tags; do
		[ "$(git rev-parse "refs/tags/$tag^{commit}")" = "$head" ] || die "local tag $tag does not point at HEAD $head"
		local_tag=$(git rev-parse "refs/tags/$tag")
		remote_tag=$(remote_ref "$remote_tags" "refs/tags/$tag")
		[ "$remote_tag" = "$local_tag" ] || die "tag $tag on origin is ${remote_tag:-missing}, not the tag object $local_tag for HEAD $head"
	done
	echo "All module tags of $version point at $head on origin"
fi

prerelease=""
case "$version" in
*-*) prerelease=--prerelease ;;
esac
run gh release create "$version" --verify-tag --title "$version" --notes-file "$notes_file" ${prerelease:+"$prerelease"}

# Query every new module version through proxy.golang.org, which makes the
# proxy fetch it from GitHub. Runs in an empty directory, so no go.mod or
# go.work of the repository is involved.
warm_failed=""
for path in $module_paths; do
	echo "+ GOPROXY=https://proxy.golang.org go list -m $path@$version"
	if $dry_run; then
		continue
	fi
	ok=false
	for attempt in 1 2 3; do
		if GOWORK=off GOFLAGS='' GOPRIVATE='' GONOPROXY='' GOPROXY=https://proxy.golang.org go -C "$tmp" list -m "$path@$version"; then
			ok=true
			break
		fi
		if [ $attempt -lt 3 ]; then
			sleep 10
		fi
	done
	$ok || warm_failed="$warm_failed $path@$version"
done
if [ -n "$warm_failed" ]; then
	die "tags and release are published, but the Go proxy did not return:$warm_failed"
fi

if [ $problems -gt 0 ]; then
	die "dry run found $problems problem(s), a real run would fail"
fi
if $dry_run; then
	echo "Dry run finished, nothing was tagged, pushed or published"
else
	echo "Released $version"
fi
