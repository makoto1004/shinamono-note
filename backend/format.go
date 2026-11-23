package main

import "strconv"

func itoa(n int) string { return strconv.Itoa(n) }

// 999999 → 999,999（エラーの文で読みやすくする）
func commas(n int) string {
	s := strconv.Itoa(n)
	out := ""
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out += ","
		}
		out += string(c)
	}
	return out
}
