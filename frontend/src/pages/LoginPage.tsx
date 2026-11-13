// ログイン画面（試作品では空でなければどの値でも入れる）
import { useState, type FormEvent } from 'react';
import { Navigate, useNavigate } from 'react-router-dom';
import { useStore } from '../mock/store';

export default function LoginPage() {
  const { loggedIn, login } = useStore();
  const navigate = useNavigate();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);

  if (loggedIn) return <Navigate to="/" replace />;

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const err = login(email, password);
    if (err) setError(err);
    else navigate('/');
  }

  return (
    <div className="login">
      <form className="login-card form" onSubmit={handleSubmit} noValidate>
        <h1>sorosoro</h1>
        <p className="lead">店主のアカウントでログインしてください。</p>
        {error && <p className="error-summary" role="alert">{error}</p>}
        <div className="field">
          <label htmlFor="email">メールアドレス</label>
          <input id="email" type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} />
        </div>
        <div className="field">
          <label htmlFor="password">パスワード</label>
          <input id="password" type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
        </div>
        <div className="form-actions">
          <button type="submit" className="button primary wide">ログイン</button>
        </div>
        <p className="hint">試作品：どのメールアドレスとパスワードでも入れます。</p>
      </form>
    </div>
  );
}
