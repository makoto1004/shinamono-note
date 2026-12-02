package main

// CSV の書き出しの共通部分（2026-12-02 追加。設計書 docs/superpowers/specs/2026-12-02-csv-export-design.md）
// Excel で文字化けしないよう先頭に BOM を付け、改行は CRLF にする。
// 文字の欄が = + - @ などで始まるときは ' を付け、Excel で式として動かないようにする（数式の注入の対策）

import (
	"encoding/csv"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Excel が UTF-8 と分かるしるし
const utf8BOM = "\xEF\xBB\xBF"

// 日本時間は movement_correct.go の jst（+9 時間の固定。日本に夏時間はない）を使う

// CSV を返す。filename は日本語の名前（filename* で送り、古いブラウザー向けに export.csv も付ける）
func writeCSV(w http.ResponseWriter, filename string, header []string, rows [][]string) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="export.csv"; filename*=UTF-8''`+url.PathEscape(filename))
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte(utf8BOM)); err != nil {
		log.Printf("CSV を書けません：%v", err)
		return
	}
	cw := csv.NewWriter(w)
	cw.UseCRLF = true
	if err := cw.Write(header); err != nil {
		log.Printf("CSV を書けません：%v", err)
		return
	}
	if err := cw.WriteAll(rows); err != nil {
		// ヘッダーはもう送ったので、記録だけ残す
		log.Printf("CSV を書けません：%v", err)
	}
}

// 文字の欄の先頭が式の始まりに見えるときは ' を付ける
func safeText(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// 月の形（2026-11）と、年の範囲（2000〜2100 年）を確かめる
func validMonth(month string) bool {
	t, err := time.Parse("2006-01", month)
	return monthPattern.MatchString(month) && err == nil && t.Year() >= 2000 && t.Year() <= 2100
}

// "2026-03" → "2026年3月"
func monthLabel(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return strconv.Itoa(t.Year()) + "年" + strconv.Itoa(int(t.Month())) + "月"
}

// 値がなければ空の欄
func optInt[T int | int64](p *T) string {
	if p == nil {
		return ""
	}
	return strconv.FormatInt(int64(*p), 10)
}
