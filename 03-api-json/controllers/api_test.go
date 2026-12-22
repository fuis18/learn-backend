package controllers

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"api-json/models"
)

func TestMain(m *testing.M) {
	log.SetOutput(io.Discard)
	if err := LoadTemplates("../views/index.html"); err != nil {
		log.Fatal(err)
	}
	os.Exit(m.Run())
}

// resetStore gives the test a brand-new empty store and restores a fresh
// one afterwards so tests never share products.
func resetStore(t *testing.T) {
	t.Helper()
	store = models.NewStore()
	t.Cleanup(func() { store = models.NewStore() })
}

// seed fills the store with one product and returns it.
func seed(t *testing.T) models.Product {
	t.Helper()
	resetStore(t)
	return store.Create(models.Product{Name: "Keyboard", Price: 50.5, Stock: 3})
}

// prod builds a models.Product.
func prod(id int, name string, price float64, stock int) models.Product {
	return models.Product{ID: id, Name: name, Price: price, Stock: stock}
}

// do runs handler h with the given method, {id} path value and body.
func do(h http.HandlerFunc, method, id, body string) *httptest.ResponseRecorder {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, "/api/products/"+id, r)
	if id != "" {
		req.SetPathValue("id", id)
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

// assertJSON checks status, content type and decodes the body into dst.
func assertJSON(t *testing.T, rec *httptest.ResponseRecorder, status int, dst any) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, status, rec.Body)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("content-type = %q", got)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
		t.Fatalf("invalid JSON %q: %v", rec.Body, err)
	}
}

// assertError checks a JSON error response.
func assertError(t *testing.T, rec *httptest.ResponseRecorder, status int, want string) {
	t.Helper()
	var body map[string]string
	assertJSON(t, rec, status, &body)
	if !strings.Contains(body["error"], want) {
		t.Fatalf("error = %q, want it to contain %q", body["error"], want)
	}
}

// ---- helpers ------------------------------------------------------------

func TestReadJSON(t *testing.T) {
	var p models.Product
	if err := readJSON(&http.Request{}, &p); err == nil || err.Error() != "empty body" {
		t.Fatalf("nil body: err = %v", err)
	}

	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"a"} {"name":"b"}`))
	if err := readJSON(r, &p); err == nil || !strings.Contains(err.Error(), "single JSON object") {
		t.Fatalf("trailing data: err = %v", err)
	}

	r = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"ok","price":1,"stock":2}`))
	if err := readJSON(r, &p); err != nil || p.Name != "ok" {
		t.Fatalf("valid body: err = %v, p = %+v", err, p)
	}
}

func TestParseID(t *testing.T) {
	for in, ok := range map[string]bool{"1": true, "42": true, "0": false, "-3": false, "abc": false, "": false} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.SetPathValue("id", in)
		_, err := parseID(req)
		if (err == nil) != ok {
			t.Errorf("parseID(%q) err = %v, want ok=%v", in, err, ok)
		}
	}
}

// ---- Health -------------------------------------------------------------

func TestHealth(t *testing.T) {
	var body struct {
		Status string `json:"status"`
	}
	assertJSON(t, do(Health, http.MethodGet, "", ""), http.StatusOK, &body)
	if body.Status != "ok" {
		t.Fatalf("body = %+v", body)
	}
}

// ---- ListProducts -------------------------------------------------------

func TestListProducts(t *testing.T) {
	resetStore(t)
	store.Create(models.Product{Name: "Keyboard", Price: 50.5, Stock: 3})
	store.Create(models.Product{Name: "Mouse", Price: 10, Stock: 0})

	want := []models.Product{prod(1, "Keyboard", 50.5, 3), prod(2, "Mouse", 10, 0)}
	var got []models.Product
	assertJSON(t, do(ListProducts, http.MethodGet, "", ""), http.StatusOK, &got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestListProductsEmptyIsArray(t *testing.T) {
	resetStore(t)
	rec := do(ListProducts, http.MethodGet, "", "")
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("body = %q, want []", rec.Body)
	}
}

// ---- GetProduct ---------------------------------------------------------

func TestGetProduct(t *testing.T) {
	seed(t)

	var got models.Product
	assertJSON(t, do(GetProduct, http.MethodGet, "1", ""), http.StatusOK, &got)
	if want := prod(1, "Keyboard", 50.5, 3); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestGetProductBadID(t *testing.T) {
	resetStore(t)
	assertError(t, do(GetProduct, http.MethodGet, "abc", ""), http.StatusBadRequest, "id must be a positive integer")
}

func TestGetProductNotFound(t *testing.T) {
	resetStore(t)
	assertError(t, do(GetProduct, http.MethodGet, "99", ""), http.StatusNotFound, "product not found")
}

// ---- CreateProduct ------------------------------------------------------

func TestCreateProduct(t *testing.T) {
	resetStore(t)

	rec := do(CreateProduct, http.MethodPost, "", `{"name":"Keyboard","price":50.5,"stock":3}`)
	var got models.Product
	assertJSON(t, rec, http.StatusCreated, &got)
	if got.ID != 1 || got.Name != "Keyboard" || got.Price != 50.5 || got.Stock != 3 {
		t.Fatalf("got %+v", got)
	}
	if loc := rec.Header().Get("Location"); loc != "/api/products/1" {
		t.Fatalf("location = %q, want /api/products/1", loc)
	}
}

func TestCreateProductInvalidBody(t *testing.T) {
	cases := map[string]string{
		`not json`:           "invalid JSON body",
		`{"nme":"x"}`:        "unknown field",
		`{"name":"a"} extra`: "single JSON object",
	}
	for body, msg := range cases {
		t.Run(msg, func(t *testing.T) {
			resetStore(t)
			assertError(t, do(CreateProduct, http.MethodPost, "", body), http.StatusBadRequest, msg)
		})
	}
}

func TestCreateProductIgnoresBodyID(t *testing.T) {
	resetStore(t)

	rec := do(CreateProduct, http.MethodPost, "", `{"id":99,"name":"a","price":1,"stock":1}`)
	var got models.Product
	assertJSON(t, rec, http.StatusCreated, &got)
	if got.ID != 1 {
		t.Fatalf("id = %d, want 1 (the store assigns the id)", got.ID)
	}
	if loc := rec.Header().Get("Location"); loc != "/api/products/1" {
		t.Fatalf("location = %q, want /api/products/1", loc)
	}
}

// ---- ReplaceProduct -----------------------------------------------------

func TestReplaceProduct(t *testing.T) {
	seed(t)

	var got models.Product
	assertJSON(t, do(ReplaceProduct, http.MethodPut, "1", `{"name":"Keyboard RGB","price":80,"stock":5}`), http.StatusOK, &got)
	if want := prod(1, "Keyboard RGB", 80, 5); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestReplaceProductInvalidRequest(t *testing.T) {
	cases := []struct{ name, id, body, msg string }{
		{"bad id", "x", `{"name":"a"}`, "id must be a positive integer"},
		{"bad json", "1", `{`, "invalid JSON body"},
		{"unknown field", "1", `{"nme":"a"}`, "unknown field"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetStore(t)
			assertError(t, do(ReplaceProduct, http.MethodPut, tc.id, tc.body), http.StatusBadRequest, tc.msg)
		})
	}
}

func TestReplaceProductNotFound(t *testing.T) {
	resetStore(t)
	assertError(t, do(ReplaceProduct, http.MethodPut, "99", `{"name":"a","price":1,"stock":1}`),
		http.StatusNotFound, "product not found")
}

// ---- UpdateProduct (PATCH) ----------------------------------------------

func TestUpdateProductAllFields(t *testing.T) {
	seed(t)

	var got models.Product
	assertJSON(t, do(UpdateProduct, http.MethodPatch, "1", `{"name":"New","price":9.5,"stock":4}`), http.StatusOK, &got)
	if want := prod(1, "New", 9.5, 4); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestUpdateProductSingleField(t *testing.T) {
	seed(t)

	var got models.Product
	assertJSON(t, do(UpdateProduct, http.MethodPatch, "1", `{"stock":10}`), http.StatusOK, &got)
	if got.Stock != 10 || got.Name != "Keyboard" || got.Price != 50.5 {
		t.Fatalf("got %+v", got)
	}
}

func TestUpdateProductEmptyPatchKeepsProduct(t *testing.T) {
	seed(t)

	var got models.Product
	assertJSON(t, do(UpdateProduct, http.MethodPatch, "1", `{}`), http.StatusOK, &got)
	if want := prod(1, "Keyboard", 50.5, 3); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestUpdateProductInvalidRequest(t *testing.T) {
	cases := []struct{ name, id, body, msg string }{
		{"bad id", "0", `{"stock":1}`, "id must be a positive integer"},
		{"bad json", "1", `{"color":"red"}`, "invalid JSON body"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetStore(t)
			assertError(t, do(UpdateProduct, http.MethodPatch, tc.id, tc.body), http.StatusBadRequest, tc.msg)
		})
	}
}

func TestUpdateProductNotFound(t *testing.T) {
	resetStore(t)
	assertError(t, do(UpdateProduct, http.MethodPatch, "99", `{"stock":10}`), http.StatusNotFound, "product not found")
}

// ---- DeleteProduct ------------------------------------------------------

func TestDeleteProduct(t *testing.T) {
	seed(t)

	rec := do(DeleteProduct, http.MethodDelete, "1", "")
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("status = %d body = %q", rec.Code, rec.Body)
	}
	if _, ok := store.Get(1); ok {
		t.Fatal("product 1 must be gone after DELETE")
	}
}

func TestDeleteProductBadID(t *testing.T) {
	resetStore(t)
	assertError(t, do(DeleteProduct, http.MethodDelete, "abc", ""), http.StatusBadRequest, "id must be a positive integer")
}

func TestDeleteProductNotFound(t *testing.T) {
	resetStore(t)
	assertError(t, do(DeleteProduct, http.MethodDelete, "1", ""), http.StatusNotFound, "product not found")
}
