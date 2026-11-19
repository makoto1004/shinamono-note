// 画面のつなぎ方（どの URL でどの画面を出すか）
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import Layout from './components/Layout';
import { StoreProvider } from './mock/store';
import BulkOutPage from './pages/BulkOutPage';
import HistoryPage from './pages/HistoryPage';
import LoginPage from './pages/LoginPage';
import ProductEditPage from './pages/ProductEditPage';
import ProductListPage from './pages/ProductListPage';
import ProductNewPage from './pages/ProductNewPage';
import StockMovePage from './pages/StockMovePage';

export default function App() {
  return (
    <StoreProvider>
      <BrowserRouter>
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route element={<Layout />}>
            <Route path="/" element={<ProductListPage />} />
            <Route path="/products/new" element={<ProductNewPage />} />
            <Route path="/products/:id/edit" element={<ProductEditPage />} />
            <Route path="/moves/new" element={<StockMovePage />} />
            <Route path="/moves/bulk" element={<BulkOutPage />} />
            <Route path="/history" element={<HistoryPage />} />
          </Route>
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </BrowserRouter>
    </StoreProvider>
  );
}
