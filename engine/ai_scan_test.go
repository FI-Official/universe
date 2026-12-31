package main

import "testing"

func TestScanWhy(t *testing.T) {
	for in, want := range map[string]string{
		`HTTP 429 — Rate limit reached. Please try again in 7.6s. Upgrade to Dev Tier at https://console.groq.com/settings/billing`:          "busy",
		`HTTP 429 — You exceeded your current quota, please check your plan and billing details. insufficient_quota`:                         "paid",
		`HTTP 400 — The model requires terms acceptance. Please have the org admin accept the terms`:                                         "terms",
		"HTTP 404 — The model `x` does not exist or you do not have access to it.":                                                           "gone",
		`HTTP 404 — models/x is not found for API version v1beta, or is not supported for generateContent`:                                   "unsupported",
		`HTTP 429 — You exceeded your current quota, please check your plan and billing details. limit: 5, model: g. Please retry in 29.5s.`: "busy",
		`HTTP 429 — You exceeded your current quota, please check your plan and billing details. limit: 0`:                                   "paid",
		`HTTP 400 — This model only supports real-time bidirectional streaming via WebSocket (bidiGenerateContent)`:                          "unsupported",
		`HTTP 400 — This model only supports Interactions API.`:                                                                              "unsupported",
		`HTTP 404 Not Found — 404 page not found`:                                                                                            "unsupported",
		`HTTP 422 — input rejected by content safety screening`:                                                                              "filtered",
		`HTTP 503 — content safety screening is temporarily unavailable`:                                                                     "filtered",
		`This operation was aborted`:                     "net",
		`HTTP 400 — DEGRADED function cannot be invoked`: "net",
		`HTTP 404 — voice not found`:                     "error",
		`HTTP 402 — Insufficient credits`:                "paid",
		`HTTP 403 — permission denied`:                   "access",
	} {
		if got := scanWhy(in); got != want {
			t.Errorf("%s: %s, mau %s", in, got, want)
		}
	}
	if _, ok := scanWait("Please try again in 26m4.8s", nil); ok {
		t.Error("jeda puluhan menit tidak boleh ditunggu")
	}
	if d, ok := scanWait("Please try again in 7.6s", nil); !ok || d.Seconds() < 7.6 {
		t.Error("jeda pendek harus ditunggu", d)
	}
	if !hit("The bubble says \"Halo AI\".", []string{"hallo ai", " halo ai "}) || hit("a stick figure", []string{"halo ai"}) {
		t.Error("kunci jawaban salah cocok")
	}
}
