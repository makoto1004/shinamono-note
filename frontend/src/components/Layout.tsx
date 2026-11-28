// ログイン後の画面に共通の枠（ヘッダー・メニュー・お知らせ）
import { NavLink, Navigate, Outlet, useLocation, useNavigate } from 'react-router-dom';
import { useStore } from '../store';
import Logo from './Logo';
import { Flash } from './Illust';

export default function Layout() {
  const { loggedIn, logout, loading, loadError, reload, products } = useStore();
  const location = useLocation();
  const navigate = useNavigate();
  const message = (location.state as { message?: string } | null)?.message;

  // ログインしていなければトップページへ（2026-11-28）
  if (!loggedIn) return <Navigate to="/" replace />;

  return (
    <div className="app">
      <header className="app-header">
        <div className="app-header-inner">
          <span className="app-name"><Logo /></span>
          <nav className="app-nav" aria-label="メニュー">
            <NavLink to="/products" end>商品一覧</NavLink>
            <NavLink to="/moves/new">入出荷</NavLink>
            <NavLink to="/moves/bulk">まとめて出荷</NavLink>
            <NavLink to="/history">履歴</NavLink>
            <NavLink to="/sales">売上・粗利</NavLink>
          </nav>
          {/* 店舗 IT 管理アプリへのリンク（ログインは Cognito で共通）。試作品では行き先がまだないので押せない */}
          <a className="link-button" aria-disabled="true" title="試作品では移れません" onClick={(e) => e.preventDefault()} href="#">
            機器・障害へ
          </a>
          <button type="button" className="link-button" onClick={() => { logout(); navigate('/'); }}>
            ログアウト
          </button>
        </div>
      </header>
      <main className="app-main">
        {loadError && (
          <p className="error-summary" role="alert">
            {loadError}{' '}
            <button type="button" className="button small ghost" onClick={() => void reload()}>読み直す</button>
          </p>
        )}
        {message && <Flash>{message}</Flash>}
        {/* 一度も読み込めていないときは中身を出さない（「まだ商品がありません」と見まちがえないように） */}
        {loading ? (
          <p className="lead" role="status">読み込んでいます…</p>
        ) : loadError && products.length === 0 ? null : (
          <Outlet />
        )}
      </main>
      <footer className="app-footer">データはこのパソコンのデータベースに保存されます（ログインは仮。AWS Cognito はこれから）。</footer>
    </div>
  );
}
