#!/bin/zsh
# App Store に出す iPhone・iPad 版の .ipa を作る（アップロードはしない）。
#
#   scripts/appstore.sh               ビルド → 検査 → クラウド署名で dist/appstore/nanopaper-<版>-<ビルド>.ipa
#   scripts/appstore.sh --check-only  ビルドと検査だけ（Apple と通信しない）
#
# 手元に Apple Distribution の証明書はなく、署名は Xcode の Cloud Managed
# Apple Distribution に任せる（nanodot・nanopic と同じ）。MyGo の .ipa を開発用の
# プロファイルで作り、xcarchive に包んで xcodebuild -exportArchive -allowProvisioningUpdates
# で App Store 用に署名し直す。このとき App ID と App Store 用のプロファイルができる。
#
# 要るもの: Xcode の Settings > Accounts にチーム 5WLLZHK49R の Apple ID。
# 送るには App Store Connect に Bundle ID com.hashrock.nanopaper のアプリが要る。
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT=$PWD
TEAM=5WLLZHK49R
BUNDLE_ID=com.hashrock.nanopaper
NAME=nanopaper
CHECK_ONLY=
[ "${1:-}" = --check-only ] && CHECK_ONLY=1

fail() { echo "  ✗ $*" >&2; PROBLEMS=$((PROBLEMS + 1)); }
ok() { echo "  ✓ $*"; }
PROBLEMS=0

# ビルド番号はコミット数（戻らない）。未コミットの変更があると、同じ番号で
# 中身の違うものができるので止める。
if [ -z "$CHECK_ONLY" ] && [ -n "$(git status --porcelain)" ]; then
    echo "未コミットの変更があります。先にコミットしてください。" >&2
    exit 1
fi
BUILD=$(git rev-list --count HEAD)
VERSION=$(plutil -extract version raw -o - mygo.json)

OUT=build/appstore
DIST=dist/appstore
rm -rf "$OUT"
mkdir -p "$OUT" "$DIST"

# 1. MyGo で .ipa を作る。手元に App Store 用のプロファイルはないので、開発用
#    （com.hashrock.nanopaper の iCloud 入り）で署名させる: mygo.json を一時的に書き換えて戻す。
cp mygo.json "$OUT/mygo.json.orig"
trap 'cp "$ROOT/$OUT/mygo.json.orig" "$ROOT/mygo.json"' EXIT
plutil -replace ios.distribution -string development mygo.json
plutil -replace ios.buildNumber -string "$BUILD" mygo.json
# plutil は JSON を 1 行に詰めるが、ビルドが終われば元に戻す。
echo "ビルド中: $VERSION ($BUILD)…"
go tool mygo build -platform ios > "$OUT/build.log" 2>&1 || { tail -20 "$OUT/build.log"; exit 1; }
cp "$OUT/mygo.json.orig" mygo.json
trap - EXIT
IPA=$(ls -t build/ios-arm64/*.ipa | head -1)

ditto -x -k "$IPA" "$OUT/unzipped"
APP=$(ls -d "$OUT"/unzipped/Payload/*.app)
# iCloud の entitlements を Xcode と同じ形にする。書き出しの署名はこれを引き継ぐ。
scripts/sign-icloud.sh "$APP"

# 2. 審査で落ちる・アップロードで弾かれるものを見る。
check_app() {
    local app=$1 info="$1/Info.plist"
    p() { /usr/libexec/PlistBuddy -c "Print :$1" "$info" 2>/dev/null; }
    [ "$(p CFBundleIdentifier)" = $BUNDLE_ID ] && ok "Bundle ID $BUNDLE_ID" || fail "Bundle ID が $(p CFBundleIdentifier)"
    [ "$(p CFBundleDisplayName)" = $NAME ] && ok "名前 $NAME" || fail "名前が $(p CFBundleDisplayName)"
    [ "$(p CFBundleShortVersionString)" = "$VERSION" ] && [ "$(p CFBundleVersion)" = "$BUILD" ] \
        && ok "版 $VERSION / ビルド $BUILD" || fail "版かビルド番号が違う: $(p CFBundleShortVersionString) ($(p CFBundleVersion))"
    [ "$(p ITSAppUsesNonExemptEncryption)" = false ] && ok "暗号化の申告（使っていない）" || fail "ITSAppUsesNonExemptEncryption が false でない"
    [ "$(p UIDeviceFamily:0)" = 1 ] && [ "$(p UIDeviceFamily:1)" = 2 ] && ok "iPhone と iPad" || fail "UIDeviceFamily が [1, 2] でない"
    [ "$(p UISupportedInterfaceOrientations:0)" = UIInterfaceOrientationPortrait ] && ! p UISupportedInterfaceOrientations:1 >/dev/null \
        && ok "iPhone は縦だけ" || fail "iPhone の向きが縦だけでない"
    p NSPhotoLibraryAddUsageDescription >/dev/null && ok "写真に保存する用途の説明" || fail "NSPhotoLibraryAddUsageDescription がない（共有シートの「画像を保存」で落ちる）"
    p UILaunchScreen >/dev/null && ok "起動画面" || fail "UILaunchScreen がない"
    [ "$(p UISupportedInterfaceOrientations~ipad:3)" != "" ] && ok "iPad の 4 方向（Split View に要る）" || fail "iPad の向きが 4 つない"
    [ -f "$app/PrivacyInfo.xcprivacy" ] && ok "Privacy manifest" || fail "PrivacyInfo.xcprivacy がない（ITMS-91053）"
    [ -f "$app/Assets.car" ] && p CFBundleIcons~ipad:CFBundlePrimaryIcon:CFBundleIconName >/dev/null \
        && p CFBundleIcons:CFBundlePrimaryIcon:CFBundleIconName >/dev/null \
        && ok "アイコン" || fail "アイコン（Assets.car と CFBundleIcons、CFBundleIcons~ipad）がない"
    local exe="$app/$(p CFBundleExecutable)"
    # iCloud と同期（sync.go）に要る 3 つ。
    local ent key; ent=$(mktemp -t nanopaper-ent)
    codesign -d --entitlements - --xml "$app" 2>/dev/null > "$ent" || true
    for key in icloud-container-identifiers ubiquity-container-identifiers; do
        [ "$(/usr/libexec/PlistBuddy -c "Print :com.apple.developer.$key:0" "$ent" 2>/dev/null)" = iCloud.$BUNDLE_ID ] \
            && ok "$key" || fail "$key に iCloud.$BUNDLE_ID がない"
    done
    [ "$(/usr/libexec/PlistBuddy -c "Print :com.apple.developer.icloud-services:0" "$ent" 2>/dev/null)" = CloudDocuments ] \
        && ok "icloud-services（CloudDocuments）" || fail "icloud-services に CloudDocuments がない"
    rm -f "$ent"
    # 開発中だけのもの（MyGo のインスペクタ）と、Apple の非公開 API の名前。
    strings "$exe" > "$OUT/strings.txt"
    grep -qE "mygo-inspector|MYGO_INSPECTOR=1" "$OUT/strings.txt" && fail "インスペクタが入っている" || ok "インスペクタなし"
}

echo
echo "検査（ビルドしたもの）:"
check_app "$APP"
if [ "$PROBLEMS" -gt 0 ]; then echo "$PROBLEMS 件の問題があります。" >&2; exit 1; fi
if [ -n "$CHECK_ONLY" ]; then echo; echo "検査だけ: $IPA"; exit 0; fi

# 3. xcarchive に包む。
ARCHIVE="$OUT/$NAME.xcarchive"
mkdir -p "$ARCHIVE/Products/Applications"
ditto "$APP" "$ARCHIVE/Products/Applications/$(basename "$APP")"
cat > "$ARCHIVE/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>ApplicationProperties</key>
    <dict>
        <key>ApplicationPath</key><string>Applications/$(basename "$APP")</string>
        <key>Architectures</key><array><string>arm64</string></array>
        <key>CFBundleIdentifier</key><string>$BUNDLE_ID</string>
        <key>CFBundleShortVersionString</key><string>$VERSION</string>
        <key>CFBundleVersion</key><string>$BUILD</string>
        <key>Team</key><string>$TEAM</string>
    </dict>
    <key>ArchiveVersion</key><integer>2</integer>
    <key>CreationDate</key><date>$(date -u +%Y-%m-%dT%H:%M:%SZ)</date>
    <key>Name</key><string>$NAME</string>
    <key>SchemeName</key><string>$NAME</string>
</dict>
</plist>
PLIST

# 4. クラウド署名で書き出す（destination = export: アップロードはしない）。
OPTIONS="$OUT/ExportOptions.plist"
cat > "$OPTIONS" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>method</key><string>app-store-connect</string>
    <key>destination</key><string>export</string>
    <key>signingStyle</key><string>automatic</string>
    <key>teamID</key><string>$TEAM</string>
    <key>uploadSymbols</key><false/>
    <key>manageAppVersionAndBuildNumber</key><false/>
</dict>
</plist>
PLIST
echo
echo "App Store 向けに署名中（Apple と通信します）…"
xcodebuild -exportArchive -archivePath "$ARCHIVE" -exportPath "$OUT/export" \
    -exportOptionsPlist "$OPTIONS" -allowProvisioningUpdates > "$OUT/export.log" 2>&1 \
    || { grep -E "error|Error" "$OUT/export.log" | head -20 >&2; echo "書き出しに失敗しました（$OUT/export.log）" >&2; exit 1; }
SIGNED_IPA=$(ls "$OUT"/export/*.ipa)

# 5. 署名し直したものを見る。
rm -rf "$OUT/signed"
ditto -x -k "$SIGNED_IPA" "$OUT/signed"
SAPP=$(ls -d "$OUT"/signed/Payload/*.app)
echo
echo "検査（署名し直したもの）:"
check_app "$SAPP"
codesign --verify --strict --deep "$SAPP" && ok "署名が正しい" || fail "署名の検証に失敗"
# grep -q で先に閉じると pipefail で codesign が失敗に見えるので、出力を取ってから見る。
SIGNER=$(codesign -dvv "$SAPP" 2>&1 | sed -n 's/^Authority=//p' | head -1)
[[ "$SIGNER" == "Apple Distribution"* || "$SIGNER" == "iPhone Distribution"* ]] \
    && ok "配布用の証明書（$SIGNER）" || fail "配布用の証明書で署名されていない（$SIGNER）"
ENT=$(codesign -d --entitlements - --xml "$SAPP" 2>/dev/null | plutil -convert xml1 -o - - 2>/dev/null || true)
echo "$ENT" | grep -q "get-task-allow</key>[[:space:]]*<true/>" && fail "get-task-allow が true（開発用）" || ok "get-task-allow なし"
security cms -D -i "$SAPP/embedded.mobileprovision" 2>/dev/null | grep -q "ProvisionedDevices" \
    && fail "埋め込んだプロファイルが開発用" || ok "App Store 用のプロファイル"
if [ "$PROBLEMS" -gt 0 ]; then echo "$PROBLEMS 件の問題があります。" >&2; exit 1; fi

FINAL="$DIST/$NAME-$VERSION-$BUILD.ipa"
cp "$SIGNED_IPA" "$FINAL"
echo
echo "できました: $FINAL"
echo "送り方: Transporter.app に $FINAL をドラッグして「配信」"
