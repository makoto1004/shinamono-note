// 画面のつなぎ方（どの URL でどの画面を出すか）
// 2026-11-28：/ はトップページ（ヘッダーに［ログイン］）、商品一覧は /products に変えた（講師の指摘 1）
// 2026-12-03：棚卸しの「離れるときの確認」（useBlocker）のため、data router（createBrowserRouter）に変えた
import { createBrowserRouter, createRoutesFromElements, Navigate, Route, RouterProvider } from 'react-router-dom';
import AuthCallbackPage from './pages/AuthCallbackPage';
import Layout from './components/Layout';
import { StoreProvider } from './store';
import BulkMovePage from './pages/BulkMovePage';
import CorrectPage from './pages/CorrectPage';
import HistoryPage from './pages/HistoryPage';
import ProductEditPage from './pages/ProductEditPage';
import ProductListPage from './pages/ProductListPage';
import ProductNewPage from './pages/ProductNewPage';
import PurchaseOrderPage from './pages/PurchaseOrderPage';
import SalesPage from './pages/SalesPage';
import StockMovePage from './pages/StockMovePage';
import StocktakeDetailPage from './pages/StocktakeDetailPage';
import StocktakeListPage from './pages/StocktakeListPage';
import StocktakePage from './pages/StocktakePage';
import TopPage from './pages/TopPage';

const router = createBrowserRouter(
  createRoutesFromElements(
    <>
          <Route path="/" element={<TopPage />} />
          {/* 前のログイン画面の URL は、トップページに移す */}
          <Route path="/login" element={<Navigate to="/" replace />} />
          {/* Cognito のログイン画面から戻ってくるところ */}
          <Route path="/auth/callback" element={<AuthCallbackPage />} />
          <Route element={<Layout />}>
            <Route path="/products" element={<ProductListPage />} />
            <Route path="/products/new" element={<ProductNewPage />} />
            <Route path="/products/:id/edit" element={<ProductEditPage />} />
            <Route path="/moves/new" element={<StockMovePage />} />
            <Route path="/moves/bulk" element={<BulkMovePage />} />
            <Route path="/history" element={<HistoryPage />} />
            <Route path="/history/:id/correct" element={<CorrectPage />} />
            <Route path="/sales" element={<SalesPage />} />
            <Route path="/orders" element={<PurchaseOrderPage />} />
            <Route path="/stocktake" element={<StocktakePage />} />
            <Route path="/stocktakes" element={<StocktakeListPage />} />
            <Route path="/stocktakes/:id" element={<StocktakeDetailPage />} />
          </Route>
          <Route path="*" element={<Navigate to="/" replace />} />
    </>,
  ),
);

export default function App() {
  return (
    <StoreProvider>
      <RouterProvider router={router} />
    </StoreProvider>
  );
}
