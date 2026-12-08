# climenole

## Pull requests

- タイトルは英語で、prefix をつける: `<type>: <summary>`（例: `feat: add a speech channel`）
  - 必要なら scope をつける: `fix(app): keep the banner on the primary screen`
  - summary は小文字で始め、命令形で、末尾に句点をつけない。70 文字以内
- type は次のどれか

  | type | 使うとき |
  |---|---|
  | `feat` | 機能の追加・変更 |
  | `fix` | バグの修正 |
  | `docs` | README などの文書だけの変更 |
  | `refactor` | 振る舞いを変えないコードの整理 |
  | `test` | テストだけの追加・変更 |
  | `perf` | 性能の改善 |
  | `build` | ビルド、依存関係（go.mod、build.sh、Info.plist） |
  | `ci` | CI の設定 |
  | `chore` | そのほか（生成コードだけの更新など） |

- 互換性を壊す変更は `!` をつける（例: `feat!: rename the notify tool`）
- 本文は日本語でよい
