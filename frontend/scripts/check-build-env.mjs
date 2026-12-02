// 本番用ビルドの前に、ログインの設定がそろっているか確かめる
// （dev のまま公開してしまう間違いを止める）。問題の文の配列を返す。空なら OK。

export function checkBuildEnv(env) {
  const problems = [];
  if (env.VITE_AUTH_MODE !== 'cognito') {
    problems.push('VITE_AUTH_MODE を cognito にしてください（公開用のビルドは dev では作れません）');
  }
  if (!env.VITE_COGNITO_DOMAIN || !env.VITE_COGNITO_DOMAIN.trim()) {
    problems.push('VITE_COGNITO_DOMAIN（Cognito のドメイン）が空です');
  }
  if (!env.VITE_COGNITO_CLIENT_ID || !env.VITE_COGNITO_CLIENT_ID.trim()) {
    problems.push('VITE_COGNITO_CLIENT_ID（アプリのクライアント ID）が空です');
  }
  return problems;
}

// 直接実行されたときだけ動かす（npm run build の最初に呼ぶ）
import { pathToFileURL } from 'node:url';
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const problems = checkBuildEnv(process.env);
  if (problems.length > 0) {
    console.error('ビルドを止めました。ログインの設定が足りません。');
    for (const p of problems) console.error(`- ${p}`);
    process.exit(1);
  }
}
