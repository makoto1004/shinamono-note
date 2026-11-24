import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  server: {
    // 開発中は、画面の /api への通信を Go の API サーバーに渡す（同じアドレスに見えるので CORS の設定が要らない）
    // 渡す先は API_TARGET で変えられる（e2e で確かめ用のサーバーにつなぐときなど）
    proxy: {
      '/api': process.env.API_TARGET ?? 'http://127.0.0.1:8080',
    },
  },
})
