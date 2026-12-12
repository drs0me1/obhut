#!/bin/sh
# Builds Transmitter (DD-299) into ../../transmitter/: the hub and agent program for every target the hub
# hands to agents, SHA256SUMS, and kaynak.sha256, the digest of these sources. The version baked into the
# programs is the digest's first 12 characters, so it changes exactly when the sources do.
#   sh derle.sh           build
#   sh derle.sh --ozet    print the sources' digest only (the tests compare it with kaynak.sha256)
# The digest: for every regular file under this folder, in byte order of its relative path, the line
# "<sha256 of the file>  <path>"; the digest is the sha256 of those lines (as konsol-ui/kaynak-ozeti.sh).
set -eu
cd -- "$(dirname -- "$0")"

if command -v sha256sum >/dev/null 2>&1; then
	digest() { sha256sum; }
elif command -v shasum >/dev/null 2>&1; then
	digest() { shasum -a 256; }
else
	echo "derle.sh: sha256sum ya da shasum gerekli" >&2
	exit 1
fi

ozet() {
	files=$(find . -type f -print | LC_ALL=C sort)
	lines=""
	while IFS= read -r path; do
		path=${path#./}
		case $path in
		"" | *[!A-Za-z0-9._@+/-]*)
			echo "derle.sh: beklenmeyen dosya adı: $path" >&2
			exit 1
			;;
		esac
		sum=$(digest <"$path")
		lines="$lines${sum%% *}  $path
"
	done <<EOF
$files
EOF
	total=$(printf '%s' "$lines" | digest)
	echo "${total%% *}"
}

if [ "${1:-}" = --ozet ]; then
	ozet
	exit 0
fi

kaynak=$(ozet)
surum=$(printf '%s' "$kaynak" | cut -c1-12)
out=../../transmitter
rm -rf -- "$out"
mkdir -p -- "$out"
for target in linux/amd64 linux/arm64 darwin/arm64 windows/amd64; do
	os=${target%/*}
	arch=${target#*/}
	name="transmitter-$os-$arch"
	[ "$os" = windows ] && name="$name.exe"
	CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false \
		-ldflags "-s -w -X github.com/drs0me1/transmitter/internal/buildinfo.Version=$surum" \
		-o "$out/$name" ./cmd/transmitter
done
(cd -- "$out" && for f in transmitter-*; do printf '%s  %s\n' "$(digest <"$f" | cut -d' ' -f1)" "$f"; done) >"$out/SHA256SUMS"
echo "$kaynak" >"$out/kaynak.sha256"
# A program carries no path of the machine that built it.
if grep -l -a -e /Users/ -e /home/ "$out"/transmitter-* >/dev/null 2>&1; then
	echo "derle.sh: bir program derleyen makinenin yolunu taşıyor" >&2
	exit 1
fi
echo "Transmitter $surum → $out"
