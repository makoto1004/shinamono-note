// Cognito のログイン画面から戻ってくるページ（/auth/callback?code=…&state=…）
// 通行証に取り替えて、成功なら商品一覧（ログインし直したときは元の画面）へ、失敗ならトップページへ（理由の文つき）
import { useEffect, useRef } from 'react';
import { useNavigate } from 'react-router-dom';
import { clearToken, finishLogin, takeReturnPath } from '../auth/auth.ts';
import { authConfig, useStore } from '../store';

export default function AuthCallbackPage() {
  const { signedIn } = useStore();
  const navigate = useNavigate();
  // 開発モードの React は effect を 2 回動かす。finishLogin は 1 回しか使えない（戻ったらすぐ消す）ので 1 回だけにする
  const started = useRef(false);

  useEffect(() => {
    if (started.current) return;
    started.current = true;
    void finishLogin(authConfig, globalThis.location.search).then((r) => {
      // replace で移るので、URL と履歴から ?code=&state= が消える
      if (r.ok) {
        signedIn();
        // ふだんは商品一覧へ。期限切れで［ログインし直す］を押したときは、その画面へ戻る（2026-12-24）
        navigate(takeReturnPath(), { replace: true });
      } else {
        clearToken();
        navigate('/', { replace: true, state: { loginError: r.message } });
      }
    });
  }, [navigate, signedIn]);

  return <p className="lead" role="status">ログインしています…</p>;
}
