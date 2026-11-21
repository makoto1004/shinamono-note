// ログイン後の画面に共通の枠（ヘッダー・メニュー・お知らせ）
import { NavLink, Navigate, Outlet, useLocation, useNavigate } from 'react-router-dom';
import { useStore } from '../mock/store';
import Logo from './Logo';
import { Flash } from './Illust';

export default function Layout() {
  const { loggedIn, logout } = useStore();
  const location = useLocation();
  const navigate = useNavigate();
  const message = (location.state as { message?: string } | null)?.message;

  // ログインしていなければログイン画面へ
  if (!loggedIn) return <Navigate to="/login" replace />;

  return (
    <div className="app">
      <header className="app-header">
        <div className="app-header-inner">
          <span className="app-name"><Logo /></span>
          <nav className="app-nav" aria-label="メニュー">
            <NavLink to="/" end>商品一覧</NavLink>
            <NavLink to="/moves/new">入出荷</NavLink>
            <NavLink to="/moves/bulk">まとめて出荷</NavLink>
            <NavLink to="/history">履歴</NavLink>
          </nav>
          {/* 店舗 IT 管理アプリへのリンク（ログインは Cognito で共通）。試作品では行き先がまだないので押せない */}
          <a className="link-button" aria-disabled="true" title="試作品では移れません" onClick={(e) => e.preventDefault()} href="#">
            機器・障害へ
          </a>
          <button type="button" className="link-button" onClick={() => { logout(); navigate('/login'); }}>
            ログアウト
          </button>
        </div>
      </header>
      <main className="app-main">
        {message && <Flash>{message}</Flash>}
        <Outlet />
      </main>
      <footer className="app-footer">試作品：データは架空で、再読み込みすると最初に戻ります。</footer>
    </div>
  );
}
