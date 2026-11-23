package main

// 返事（JSON）とエラーの返し方
// エラーの形は openapi.yaml の Error：{"error":{"code":..., "message":..., "fields":{...}}}
// サーバーの中で起きたエラーの詳しい内容（SQL の文・表の名前など）は画面に返さず、ログにだけ書く

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
)

type errorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
	// 在庫が足りないとき（INSUFFICIENT_STOCK）だけ、今の在庫を入れる
	CurrentStock *int `json:"current_stock,omitempty"`
}

type errorJSON struct {
	Error errorBody `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("返事を書けませんでした：%v", err)
	}
}

func writeError(w http.ResponseWriter, status int, code, message string, fields map[string]string) {
	writeJSON(w, status, errorJSON{Error: errorBody{Code: code, Message: message, Fields: fields}})
}

func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }

// 商品が見つからないとき（404）。となりのお店の商品も「見つからない」にする（あるかどうかも教えない）
func writeNotFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "NOT_FOUND", "商品が見つかりません", nil)
}

// 入力が決まりに合わないとき（422）
func writeValidation(w http.ResponseWriter, fields map[string]string) {
	writeError(w, http.StatusUnprocessableEntity, "VALIDATION", "入力を確かめてください", fields)
}

// 思わぬエラー（500）。中身はログにだけ書く
func writeInternal(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("%s %s：%v", r.Method, r.URL.Path, err)
	writeError(w, http.StatusInternalServerError, "INTERNAL", "サーバーでエラーが起きました。少し待ってからもう一度ためしてください", nil)
}
