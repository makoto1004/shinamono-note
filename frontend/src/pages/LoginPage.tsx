// ログイン画面（S1）。並びは mise & ひとこと のログイン画面とそろえる（2026-11-22 運営者が OK）：
// 読みがな → ロゴ → 一言 → キャッチ → 人物の線画 → できること → たとえば → ［ログイン］
// 本物では、押すと AWS Cognito のログイン画面に移る（業務ルール 7 章）。試作品では、押すとそのまま入れる
import { Navigate, useNavigate } from 'react-router-dom';
import Logo from '../components/Logo';
import { useStore } from '../mock/store';

type FeatureId = 'bar' | 'move' | 'low' | 'history';

const FEATURES: { id: FeatureId; title: string; hint: string }[] = [
  { id: 'bar', title: '在庫がひと目でわかる', hint: '数と棒で、残りの量が見える' },
  { id: 'move', title: '入荷・出荷を記録', hint: '数を入れるだけで在庫が変わる' },
  { id: 'low', title: '残り少ない商品を知らせる', hint: '発注点を下回ると赤で出る' },
  { id: 'history', title: '記録を見返す', hint: 'いつ・何個動いたかがわかる' },
];

// できることのカードの小さな絵（線だけの単純な形。ひとことと同じ描き方）
function FeatureIcon({ id }: { id: FeatureId }) {
  const common = {
    width: 28,
    height: 28,
    viewBox: '0 0 24 24',
    fill: 'none',
    stroke: 'currentColor',
    strokeWidth: 1.8,
    strokeLinecap: 'round' as const,
    strokeLinejoin: 'round' as const,
    'aria-hidden': true,
  };
  switch (id) {
    case 'bar': // 在庫の棒
      return (
        <svg {...common}>
          <rect x="3" y="9" width="18" height="6" rx="3" />
          <path d="M3 12h10M15 6.5v11" />
        </svg>
      );
    case 'move': // 段ボール箱
      return (
        <svg {...common}>
          <path d="M3.5 8 12 4l8.5 4v8.5L12 20.5 3.5 16.5z" />
          <path d="M3.5 8 12 12l8.5-4M12 12v8.5" />
        </svg>
      );
    case 'low': // お知らせのベル
      return (
        <svg {...common}>
          <path d="M6 16V11a6 6 0 0 1 12 0v5l1.5 2h-15z" />
          <path d="M10 20.5a2 2 0 0 0 4 0" />
        </svg>
      );
    case 'history': // 時計
      return (
        <svg {...common}>
          <circle cx="12" cy="12" r="8.5" />
          <path d="M12 7.5V12l3 2" />
        </svg>
      );
  }
}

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
      <section className="login-card form login-intro" aria-labelledby="login-logo">
        {/* 「mise」の読みがな（ひとことと同じ） */}
        <span className="login-reading" aria-hidden="true">ミーズ</span>
        <h1 id="login-logo"><Logo large /></h1>
        <p className="login-sub">お店の在庫と商品を、毎日かんたんに。</p>

        <p className="login-catch">
          <span className="login-catch-em">「あれ、まだあったっけ？」</span>はもう不要。
          <br />
          入荷と出荷を記録するだけで、残り少ない商品がすぐわかります。
        </p>

        {/* 人物の絵は手描きの線画（mise & シリーズの絵のルール）。在庫を管理している場面（2026-11-22 運営者が指定） */}
        <img
          className="login-illust"
          src="/illust/login.webp"
          width={880}
          height={660}
          alt="エプロンの店主が倉庫の棚の前で、片手で段ボール箱にふれ、もう片方の手のスマホで在庫を確かめている絵。段ボール・チェック・棒グラフの大きな吹き出しが浮かんでいる"
        />

        <h2 className="login-heading">できること</h2>
        <ul className="feature-cards">
          {FEATURES.map((f) => (
            <li key={f.id} className="feature-card">
              <span className="feature-card-icon"><FeatureIcon id={f.id} /></span>
              <span className="feature-card-title">{f.title}</span>
              <span className="feature-card-hint">{f.hint}</span>
            </li>
          ))}
        </ul>

        <h2 className="login-heading">たとえば</h2>
        <div className="sample">
          <p className="sample-label">記録したこと</p>
          <p className="sample-input">コーヒー豆（深煎り）を 3 袋 出荷</p>
          <p className="sample-arrow" aria-hidden="true">↓</p>
          <p className="sample-label">商品一覧の表示</p>
          <p className="sample-output">在庫 4 個（発注点 5 個）<span className="badge low">残り少ない</span></p>
          <p className="sample-note">※ 見本です。商品と数はお店で登録したものが出ます。</p>
        </div>

        <p className="lead">店主のアカウントでログインしてください。ほかの自作アプリと同じアカウントです。</p>
        <div className="form-actions">
          <button type="button" className="button primary wide" onClick={handleLogin}>ログイン</button>
        </div>
        <p className="hint">試作品：押すとそのまま入れます（本物では Cognito のログイン画面に移ります）。</p>
      </section>
    </div>
  );
}
