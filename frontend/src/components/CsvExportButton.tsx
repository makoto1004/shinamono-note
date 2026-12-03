// CSV の書き出しボタン（S2・S6・S9。2026-12-02 追加）
// 押している間は「書き出し中…」にして二度押しを防ぐ。失敗したらボタンの近くに理由の文を出す
import { useState } from 'react';
import { useStore } from '../store';

type Props = {
  label: string;
  path: string;
  // サーバーの名前（Content-Disposition）が読めなかったときの名前
  fallbackName: string;
  disabled?: boolean;
};

export default function CsvExportButton({ label, path, fallbackName, disabled }: Props) {
  const { exportCsv } = useStore();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  async function onClick() {
    setBusy(true);
    setError('');
    const err = await exportCsv(path, fallbackName);
    setBusy(false);
    if (err) setError(err);
  }

  return (
    <>
      <button type="button" className="button ghost" onClick={() => void onClick()} disabled={busy || disabled}>
        {busy ? '書き出し中…' : label}
      </button>
      {error && <p className="error" role="alert">{error}</p>}
    </>
  );
}
