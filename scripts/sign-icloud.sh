#!/bin/zsh
# MyGo が署名した .app を、iCloud（iCloud Documents）の使える形に署名し直す。
#
#   scripts/sign-icloud.sh <アプリ.app>
#
# MyGo はプロファイルの entitlements をそのまま使うので、icloud-services が "*" のままになる。
# Xcode と同じ形（CloudDocuments の配列と、このアプリのコンテナ）に直す。証明書とプロファイルは変えない。
set -euo pipefail
APP=$1
CONTAINER=iCloud.com.hashrock.nanopaper
IDENTITY=$(codesign -dvv "$APP" 2>&1 | sed -n 's/^Authority=//p' | head -1)
[ -n "$IDENTITY" ] || { echo "署名がない: $APP" >&2; exit 1; }
ENT=$(mktemp -t nanopaper-ent)
trap 'rm -f "$ENT"' EXIT
codesign -d --entitlements - --xml "$APP" 2>/dev/null > "$ENT"
/usr/bin/python3 - "$ENT" $CONTAINER <<'PY'
import plistlib, sys
path, container = sys.argv[1:]
with open(path, "rb") as f:
    ent = plistlib.load(f)
p = "com.apple.developer."
for k in ("icloud-container-identifiers", "ubiquity-container-identifiers"):
    if container not in ent.get(p + k, []):
        sys.exit(f"プロファイルに {container} がない（{k}）。Xcode の自動署名で、この Bundle ID の iCloud 入りの開発プロファイルを作る")
    ent[p + k] = [container]
ent[p + "icloud-services"] = ["CloudDocuments"]
for k in ("icloud-container-environment", "icloud-container-development-container-identifiers", "ubiquity-kvstore-identifier"):
    ent.pop(p + k, None)
with open(path, "wb") as f:
    plistlib.dump(ent, f)
PY
codesign --force --sign "$IDENTITY" --entitlements "$ENT" --generate-entitlement-der "$APP"
codesign --verify --deep --strict "$APP"
