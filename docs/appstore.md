# App Store 審査の準備（nanopaper 1.0.0、iPad）

## アプリの中で対応済み

| 項目 | ガイドライン | 対応 |
|---|---|---|
| Apple Pencil なしで使えるか | 2.1 App Completeness | 既定は指で描く。Pencil を使った時点で「Apple Pencil のみ」に切り替わる（設定に保存）。審査は Pencil なしの iPad でも行われる |
| 落ちる・固まる | 2.1 | ページを全部消すと落ちていたのを直した（ページ一覧が古いまま範囲外を消していた） |
| 写真に保存 | 5.1.1 / クラッシュ | 共有シートの「画像を保存」に要る `NSPhotoLibraryAddUsageDescription` を入れた。ないと保存した瞬間に落ちる |
| 暗号化の申告 | 輸出規制 | `ITSAppUsesNonExemptEncryption = false`（通信も暗号化もしない） |
| Privacy manifest | ITMS-91053 | MyGo がコードから作って入れる（`PrivacyInfo.xcprivacy`） |
| アイコン | 2.3 / アップロード | `resources/icon.png`（1024×1024、アルファなし）。紙に鉛筆で描いたロゴ。iPad のダークモードでは `design/icon-dark.png`（`mygo.json` の `ios.darkIcon`）。ロゴの素材は `design/` |
| 起動画面 | 4.0 | `UILaunchScreen`（紙の色） |
| iPad のマルチタスク | 4.0 Design | 4 方向に回る。Split View・Slide Over の狭い幅（320pt）で、アートボードのバー・設定・名前の変更が折り返すようにした |
| データが消えない | 2.1 | アプリが裏に回るとき・終わるときに、待っている書き込みをすぐ書く（以前は 300 ms 後） |
| デバッグ機能 | 2.3.1 隠し機能 | 4 本指のデバッグ表示は外した。性能計測は環境変数 `HASHPAPER_PERF` がないと動かない |
| 非公開 API | 2.5.1 | MyGo のビルドが Apple の非公開メソッド名を含むものを止める |
| 対応端末 | 2.3 | iPad だけ（`UIDeviceFamily = [2]`）。iPhone を含めると iPhone のスクリーンショットと狭い画面の UI が要る |
| 言語 | 2.3.7 | UI は英語と日本語（`locales/`、OS の優先言語で選ぶ。ほかの言語の人には英語）。`CFBundleDevelopmentRegion = en`、`CFBundleLocalizations = [en, ja]`。写真の許可の文言は `resources/ja.lproj/InfoPlist.strings` で日本語に。App Store Connect には英語の説明文とスクリーンショットも用意する |

`scripts/appstore.sh` がこれらをビルドのたびに検査する（Bundle ID・版・暗号化・端末・用途の説明・起動画面・向き・
Privacy manifest・アイコン・開発用のインスペクタ、署名し直したあとは配布用の証明書・get-task-allow・プロファイル）。

## App Store Connect で用意するもの（審査で落ちやすい順）

1. **アプリの登録**: Bundle ID `com.hashrock.nanopaper`、名前「nanopaper」（App Store 全体で一意。取られていたら別名）、
   プライマリ言語 日本語、SKU 任意。これがないと Transporter の送信が通らない。
2. **プライバシーポリシーの URL**（5.1.1、全アプリ必須）: https://hashrock.github.io/nanopaper/privacy.html
   （`website/`、GitHub Actions で Pages に出す）。サポート URL は https://hashrock.github.io/nanopaper/support.html 、
   マーケティング URL は https://hashrock.github.io/nanopaper/ 。
3. **App のプライバシー**: 「データの収集なし」。通信をしないので、それで正しい。
4. **スクリーンショット**: iPad 13 インチ（2064×2752 か 2048×2732）を最低 1 枚、できれば 3〜5 枚。
   実際の画面だけ（2.3.3）。Apple Pencil の写真を使うなら Apple のマーケティングガイドラインに従う。
5. **説明文・キーワード・サポート URL**: 説明に、ない機能（レイヤー、色など）を書かない（2.3.1）。
   サポート URL は必須。
6. **年齢制限**: 質問にすべて「いいえ」で 4+。
7. **価格・配信地域**。UI が英語にも対応したので、日本以外にも出せる。
8. **審査メモ**: 「ログイン不要。指で描けます。2 本指でパン・ズーム、2 本指タップで取り消し。
   右上の ▦ で絵の一覧、⬚ でページ（アートボード）を編集」と書いておくと、最小機能（4.2）の誤解を避けやすい。

## 気にしておくこと

- **4.2 Minimum Functionality**: 描く・消す・選ぶ・ページ・書き出し・絵の一覧・回転があるので、単なる
  お絵描きの見本とは見られにくい。スクリーンショットでページと書き出しを見せる。
- **名前**: 「nano」シリーズと同じ表記。商標の確認は自分で。
- **UIRequiresFullScreen は付けていない**（iPadOS 26 で非推奨）。そのぶん狭い幅で崩れないことを確かめた。
