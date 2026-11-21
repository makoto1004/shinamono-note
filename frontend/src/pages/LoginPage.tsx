// ログイン画面（S1）：「ログイン」ボタンだけの入口。
// 本物では、押すと AWS Cognito のログイン画面に移る（業務ルール 7 章）。試作品では、押すとそのまま入れる
import { Navigate, useNavigate } from 'react-router-dom';
import Logo from '../components/Logo';
import { useStore } from '../mock/store';

export default function LoginPage() {
  const { loggedIn, login } = useStore();
  const navigate = useNavigate();

  if (loggedIn) return <Navigate to="/" replace />;

  function handleLogin() {
    login();
    navigate('/');
  }

  return (
    <div className="login">
      <div className="login-card form">
        <img className="login-illust" src="/illust/login.webp" alt="" width={480} height={270} />
        <h1><Logo large /></h1>
        <p className="login-sub">お店の在庫と商品を、毎日かんたんに。</p>
        <p className="lead">店主のアカウントでログインしてください。ほかの自作アプリと同じアカウントです。</p>
        <div className="form-actions">
          <button type="button" className="button primary wide" onClick={handleLogin}>ログイン</button>
        </div>
        <p className="hint">試作品：押すとそのまま入れます（本物では Cognito のログイン画面に移ります）。</p>
      </div>
    </div>
  );
}
