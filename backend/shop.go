package main

// GET /api/shop：ログイン中のお店の名前を返す（発注書のメールの署名に使う。2026-12-13）

import "net/http"

func (h *productHandler) shop(w http.ResponseWriter, r *http.Request) {
	var name string
	err := h.db.QueryRowContext(r.Context(), `SELECT name FROM shops WHERE id = $1`, identityFrom(r).ShopID).Scan(&name)
	if isNoRows(err) {
		writeNotFound(w)
		return
	}
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"name": name})
}
