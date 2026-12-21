package controllers

import (
	"net/http"
	"testing"
)

func TestHealthUp(t *testing.T) {
	newMock(t).ExpectPing()
	var body healthResponse
	assertJSON(t, do(Health, http.MethodGet, "", ""), http.StatusOK, &body)
	if body.Status != "ok" || body.Checks["postgres"].Status != "up" {
		t.Fatalf("body = %+v", body)
	}
}

func TestHealthDown(t *testing.T) {
	newMock(t).ExpectPing().WillReturnError(errBoom)
	var body healthResponse
	assertJSON(t, do(Health, http.MethodGet, "", ""), http.StatusServiceUnavailable, &body)
	if body.Status != "down" || body.Checks["postgres"].Status != "down" {
		t.Fatalf("body = %+v", body)
	}
}
