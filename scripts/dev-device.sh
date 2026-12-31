#!/bin/zsh
# 「nanopaper Dev」を作り、iCloud の使える署名で実機に上書きで入れて起動する。
#
#   scripts/dev-device.sh <端末の名前か UDID>
#   scripts/dev-device.sh --build-only
#
# mygo dev の署名では iCloud が使えない（scripts/sign-icloud.sh）。上書きなので、入っている絵と設定は残る。
set -euo pipefail
cd "$(dirname "$0")/.."
DEVICE=${1:?端末の名前か UDID、または --build-only}
OUT=$PWD/build/dev-device
rm -rf "$OUT"
mkdir -p "$OUT"
# mygo dev と同じ名前と Bundle ID にする。mygo.json は終わったら戻す。
cp mygo.json "$OUT/mygo.json.orig"
trap 'cp "$OUT/mygo.json.orig" mygo.json' EXIT
plutil -replace name -string "nanopaper Dev" mygo.json
plutil -replace identifier -string com.hashrock.nanopaper.dev mygo.json
plutil -replace ios.distribution -string development mygo.json
go tool mygo build -platform ios -o "$OUT" > "$OUT/build.log" 2>&1 || { tail -20 "$OUT/build.log"; exit 1; }
cp "$OUT/mygo.json.orig" mygo.json
trap - EXIT
ditto -x -k "$(find "$OUT" -name '*.ipa' | head -1)" "$OUT/unzipped"
APP=$(ls -d "$OUT"/unzipped/Payload/*.app)
scripts/sign-icloud.sh "$APP"
echo "できました: $APP"
[ "$DEVICE" = --build-only ] && exit 0
xcrun devicectl device install app --device "$DEVICE" "$APP"
xcrun devicectl device process launch --terminate-existing --device "$DEVICE" com.hashrock.nanopaper.dev
