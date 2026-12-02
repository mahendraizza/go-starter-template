//go:build integration

package app_test

import (
	"bytes"
	jsonv2 "encoding/json/v2"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"aidanwoods.dev/go-paseto"
	"github.com/jackc/pgx/v5/pgxpool"
	"uuid"

	"github.com/mahendraizza/go-service-starter/internal/app"
	"github.com/mahendraizza/go-service-starter/internal/config"
	"github.com/mahendraizza/go-service-starter/internal/modules/orders"
	"github.com/mahendraizza/go-service-starter/internal/modules/orders/adapter/in/http/oapi"
	"github.com/mahendraizza/go-service-starter/internal/platform/auth"
	"github.com/mahendraizza/go-service-starter/internal/platform/db"
	"github.com/mahendraizza/go-service-starter/internal/platform/db/dbtest"
	"github.com/mahendraizza/go-service-starter/internal/platform/httperr"
	"github.com/mahendraizza/go-service-starter/internal/platform/idempotency"
	"github.com/mahendraizza/go-service-starter/internal/platform/jsoncodec"
)

const (
	testIssuer   = "go-service-starter"
	testAudience = "go-service-starter-api"
	testKeyID    = "test-kid-1"
)

var testDB *dbtest.Harness

func TestMain(m *testing.M) {
	jsoncodec.Install()
	os.Exit(dbtest.RunMain(m, &testDB))
}

type testEnv struct {
	t      *testing.T
	pool   *pgxpool.Pool
	srv    *httptest.Server
	client *http.Client
	secret paseto.V4AsymmetricSecretKey
}

func newTestEnv(t *testing.T, maxBodyBytes int64) *testEnv {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	pool := testDB.NewPool(t)
	secret := paseto.NewV4AsymmetricSecretKey()
	keyring, err := auth.NewKeyringFromSingle(testKeyID, secret.Public().ExportHex())
	if err != nil {
		t.Fatalf("new keyring: %v", err)
	}
	verifier, err := auth.NewVerifier(keyring, testIssuer, testAudience)
	if err != nil {
		t.Fatalf("new verifier: %v", err)
	}

	cfg := config.Config{
		App:  config.AppConfig{Env: "test"},
		HTTP: config.HTTPConfig{Addr: ":0", MaxBodyBytes: maxBodyBytes},
		DB:   config.DBConfig{IdempotencyTTL: 24 * time.Hour},
	}
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	router, err := app.NewRouter(cfg, orders.Deps{
		Pool:        pool,
		Tx:          db.NewTxManager(pool),
		Auth:        verifier,
		Idempotency: idempotency.NewStore(pool, cfg.DB.IdempotencyTTL),
		Logger:      logger,
	})
	if err != nil {
		t.Fatalf("new router: %v", err)
	}

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	return &testEnv{
		t:      t,
		pool:   pool,
		srv:    srv,
		client: srv.Client(),
		secret: secret,
	}
}

func (e *testEnv) token(tenantID uuid.UUID, scopes ...string) string {
	e.t.Helper()
	tok := paseto.NewToken()
	now := time.Now()
	tok.SetSubject("integration-user")
	tok.SetIssuer(testIssuer)
	tok.SetAudience(testAudience)
	tok.SetIssuedAt(now)
	tok.SetNotBefore(now.Add(-time.Minute))
	tok.SetExpiration(now.Add(time.Hour))
	tok.SetJti(uuid.NewV7().String())
	tok.SetString("tid", tenantID.String())
	if err := tok.Set("scopes", scopes); err != nil {
		e.t.Fatalf("set scopes: %v", err)
	}
	tok.SetFooter([]byte(fmt.Sprintf(`{"kid":%q}`, testKeyID)))
	return tok.V4Sign(e.secret, nil)
}

type rawResponse struct {
	Status  int
	Headers http.Header
	Body    []byte
}

func (e *testEnv) do(method, path, bearer string, headers map[string]string, body string) rawResponse {
	e.t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(e.t.Context(), method, e.srv.URL+path, reader)
	if err != nil {
		e.t.Fatalf("new request %s %s: %v", method, path, err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatalf("do %s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatalf("read response %s %s: %v", method, path, err)
	}
	return rawResponse{
		Status:  resp.StatusCode,
		Headers: resp.Header.Clone(),
		Body:    raw,
	}
}

func decodeOrder(t *testing.T, resp rawResponse) oapi.Order {
	t.Helper()
	var ord oapi.Order
	if err := jsonv2.Unmarshal(resp.Body, &ord); err != nil {
		t.Fatalf("decode Order (status %d, body %s): %v", resp.Status, string(resp.Body), err)
	}
	return ord
}

func decodeProblem(t *testing.T, resp rawResponse, wantStatus int) httperr.Problem {
	t.Helper()
	if resp.Status != wantStatus {
		t.Fatalf("status = %d, want %d; body=%s", resp.Status, wantStatus, string(resp.Body))
	}
	ct := resp.Headers.Get("Content-Type")
	if !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("Content-Type = %q, want application/problem+json", ct)
	}
	var prob httperr.Problem
	if err := jsonv2.Unmarshal(resp.Body, &prob); err != nil {
		t.Fatalf("decode Problem: %v; body=%s", err, string(resp.Body))
	}
	if prob.Status != wantStatus {
		t.Fatalf("problem.status = %d, want %d", prob.Status, wantStatus)
	}
	if prob.TraceID == "" {
		t.Fatalf("expected non-empty problem.trace_id; body=%s", string(resp.Body))
	}
	return prob
}

func TestOrdersCreateIdempotencyLifecycleAndKeysetHTTP(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Parallel()

	env := newTestEnv(t, 1<<20)
	tenantID := uuid.NewV7()
	tok := env.token(tenantID, "orders:read", "orders:write")
	prod1 := uuid.NewV7()
	prod2 := uuid.NewV7()

	createBody := fmt.Sprintf(
		`{"currency":"IDR","line_items":[{"product_id":%q,"quantity":2,"unit_price_minor":10000},{"product_id":%q,"quantity":1,"unit_price_minor":15000}]}`,
		prod1.String(),
		prod2.String(),
	)

	// POST tanpa Idempotency-Key ditolak 400.
	missingKeyResp := env.do(http.MethodPost, "/orders", tok, nil, createBody)
	if prob := decodeProblem(t, missingKeyResp, http.StatusBadRequest); prob.Code != "missing_idempotency_key" {
		t.Fatalf("code = %q, want missing_idempotency_key", prob.Code)
	}

	// POST /orders sukses menghasilkan 201 Created + Location + strong ETag "1".
	createResp := env.do(http.MethodPost, "/orders", tok, map[string]string{"Idempotency-Key": "create-order-1"}, createBody)
	if createResp.Status != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", createResp.Status, string(createResp.Body))
	}
	orderA := decodeOrder(t, createResp)
	orderAID := uuid.UUID(orderA.Id).String()
	if gotLoc, wantLoc := createResp.Headers.Get("Location"), "/orders/"+orderAID; gotLoc != wantLoc {
		t.Fatalf("Location = %q, want %q", gotLoc, wantLoc)
	}
	if gotETag := createResp.Headers.Get("ETag"); gotETag != `"1"` {
		t.Fatalf("ETag = %q, want \"1\"", gotETag)
	}
	if orderA.Status != oapi.Draft || orderA.Revision != 1 || orderA.TotalMinor != 35_000 {
		t.Fatalf("unexpected created order: %+v", orderA)
	}

	// Replay dengan Idempotency-Key sama (termasuk spasi/urutan field kanonik berbeda) memutar ulang 201 yang sama.
	reformattedBody := fmt.Sprintf(
		`{ "line_items": [ {"unit_price_minor":10000, "quantity":2, "product_id":%q}, {"product_id":%q, "quantity":1, "unit_price_minor":15000} ], "currency": "IDR" }`,
		prod1.String(),
		prod2.String(),
	)
	replayResp := env.do(http.MethodPost, "/orders", tok, map[string]string{"Idempotency-Key": "create-order-1"}, reformattedBody)
	if replayResp.Status != http.StatusCreated {
		t.Fatalf("replay status = %d, want 201; body=%s", replayResp.Status, string(replayResp.Body))
	}
	replayed := decodeOrder(t, replayResp)
	if replayed.Id != orderA.Id || replayResp.Headers.Get("ETag") != `"1"` || replayResp.Headers.Get("Location") != "/orders/"+orderAID {
		t.Fatalf("replay mismatch: got id=%s etag=%q loc=%q", replayed.Id, replayResp.Headers.Get("ETag"), replayResp.Headers.Get("Location"))
	}

	// Fingerprint mismatch pada endpoint sama menghasilkan 422.
	diffPayload := fmt.Sprintf(`{"currency":"USD","line_items":[{"product_id":%q,"quantity":2,"unit_price_minor":10000}]}`, prod1.String())
	mismatchResp := env.do(http.MethodPost, "/orders", tok, map[string]string{"Idempotency-Key": "create-order-1"}, diffPayload)
	if prob := decodeProblem(t, mismatchResp, http.StatusUnprocessableEntity); prob.Code != "idempotency_key_reuse" {
		t.Fatalf("fingerprint mismatch code = %q, want idempotency_key_reuse", prob.Code)
	}

	// Buat Order kedua untuk menguji pemakaian ulang Idempotency-Key pada Order berbeda.
	time.Sleep(2 * time.Millisecond)
	createBResp := env.do(http.MethodPost, "/orders", tok, map[string]string{"Idempotency-Key": "create-order-2"}, createBody)
	if createBResp.Status != http.StatusCreated {
		t.Fatalf("create order B status = %d, want 201", createBResp.Status)
	}
	orderB := decodeOrder(t, createBResp)
	orderBID := uuid.UUID(orderB.Id).String()

	placeAResp := env.do(
		http.MethodPost,
		"/orders/"+orderAID+"/place",
		tok,
		map[string]string{"Idempotency-Key": "shared-transition-key", "If-Match": `"1"`},
		"",
	)
	if placeAResp.Status != http.StatusOK || placeAResp.Headers.Get("ETag") != `"2"` {
		t.Fatalf("place order A: status=%d etag=%q body=%s", placeAResp.Status, placeAResp.Headers.Get("ETag"), string(placeAResp.Body))
	}

	reuseDiffOrderResp := env.do(
		http.MethodPost,
		"/orders/"+orderBID+"/place",
		tok,
		map[string]string{"Idempotency-Key": "shared-transition-key", "If-Match": `"1"`},
		"",
	)
	if prob := decodeProblem(t, reuseDiffOrderResp, http.StatusUnprocessableEntity); prob.Code != "idempotency_key_reuse" {
		t.Fatalf("cross-order key reuse code = %q, want idempotency_key_reuse", prob.Code)
	}

	// Pastikan Order B tetap draft pada revision 1, lalu uji cancel -> pay (409) serta PUT line-items pada order non-draft (409).
	getBResp := env.do(http.MethodGet, "/orders/"+orderBID, tok, nil, "")
	if getBResp.Status != http.StatusOK || getBResp.Headers.Get("ETag") != `"1"` {
		t.Fatalf("GET order B: status=%d etag=%q", getBResp.Status, getBResp.Headers.Get("ETag"))
	}
	if gotB := decodeOrder(t, getBResp); gotB.Status != oapi.Draft {
		t.Fatalf("order B status = %s, want draft", gotB.Status)
	}

	cancelBResp := env.do(http.MethodPost, "/orders/"+orderBID+"/cancel", tok, map[string]string{"Idempotency-Key": "cancel-b", "If-Match": `"1"`}, "")
	if cancelBResp.Status != http.StatusOK || cancelBResp.Headers.Get("ETag") != `"2"` {
		t.Fatalf("cancel order B: status=%d etag=%q body=%s", cancelBResp.Status, cancelBResp.Headers.Get("ETag"), string(cancelBResp.Body))
	}
	if cancelledB := decodeOrder(t, cancelBResp); cancelledB.Status != oapi.Cancelled {
		t.Fatalf("order B status after cancel = %s, want cancelled", cancelledB.Status)
	}

	payCancelledResp := env.do(http.MethodPost, "/orders/"+orderBID+"/pay", tok, map[string]string{"Idempotency-Key": "pay-cancelled-b", "If-Match": `"2"`}, "")
	if prob := decodeProblem(t, payCancelledResp, http.StatusConflict); prob.Code != "invalid_transition" {
		t.Fatalf("pay on cancelled order code = %q, want invalid_transition", prob.Code)
	}

	putPlacedResp := env.do(
		http.MethodPut,
		"/orders/"+orderAID+"/line-items",
		tok,
		map[string]string{"If-Match": `"2"`},
		fmt.Sprintf(`{"line_items":[{"product_id":%q,"quantity":1,"unit_price_minor":10000}]}`, prod1.String()),
	)
	if prob := decodeProblem(t, putPlacedResp, http.StatusConflict); prob.Code != "invalid_transition" {
		t.Fatalf("PUT line-items on placed order code = %q, want invalid_transition", prob.Code)
	}

	// Idempotency-Key yang masih berstatus in_flight dengan fingerprint sama menghasilkan 409 Conflict.
	inFlightFingerprint := idempotency.Fingerprint(http.MethodPost, "/orders", []byte(createBody))
	if _, err := env.pool.Exec(
		t.Context(),
		`INSERT INTO platform.idempotency_keys (tenant_id, idempotency_key, request_fingerprint, state, expires_at)
		 VALUES ($1, $2, $3, 'in_flight', now() + interval '1 hour')`,
		tenantID.String(),
		"in-flight-key",
		inFlightFingerprint,
	); err != nil {
		t.Fatalf("seed in_flight idempotency key: %v", err)
	}
	inFlightResp := env.do(http.MethodPost, "/orders", tok, map[string]string{"Idempotency-Key": "in-flight-key"}, createBody)
	if prob := decodeProblem(t, inFlightResp, http.StatusConflict); prob.Code != "idempotency_in_flight" {
		t.Fatalf("in-flight key code = %q, want idempotency_in_flight", prob.Code)
	}

	// Selesaikan transisi Order A (placed -> paid -> fulfilled) dan tolak transisi tidak valid (409).
	payResp := env.do(http.MethodPost, "/orders/"+orderAID+"/pay", tok, map[string]string{"Idempotency-Key": "pay-a", "If-Match": `"2"`}, "")
	if payResp.Status != http.StatusOK || payResp.Headers.Get("ETag") != `"3"` {
		t.Fatalf("pay order A: status=%d etag=%q", payResp.Status, payResp.Headers.Get("ETag"))
	}
	fulfillResp := env.do(http.MethodPost, "/orders/"+orderAID+"/fulfill", tok, map[string]string{"Idempotency-Key": "fulfill-a", "If-Match": `"3"`}, "")
	if fulfillResp.Status != http.StatusOK || fulfillResp.Headers.Get("ETag") != `"4"` {
		t.Fatalf("fulfill order A: status=%d etag=%q", fulfillResp.Status, fulfillResp.Headers.Get("ETag"))
	}
	invalidCancelResp := env.do(http.MethodPost, "/orders/"+orderAID+"/cancel", tok, map[string]string{"Idempotency-Key": "cancel-a", "If-Match": `"4"`}, "")
	if prob := decodeProblem(t, invalidCancelResp, http.StatusConflict); prob.Code != "invalid_transition" {
		t.Fatalf("cancel fulfilled code = %q, want invalid_transition", prob.Code)
	}

	// Tambah 3 order lagi (total 5) dan verifikasi keyset pagination melalui GET /orders.
	expectedIDs := []string{orderAID, orderBID}
	for i := 3; i <= 5; i++ {
		time.Sleep(2 * time.Millisecond)
		r := env.do(http.MethodPost, "/orders", tok, map[string]string{"Idempotency-Key": fmt.Sprintf("create-order-%d", i)}, createBody)
		if r.Status != http.StatusCreated {
			t.Fatalf("create order %d: status=%d", i, r.Status)
		}
		ord := decodeOrder(t, r)
		expectedIDs = append(expectedIDs, uuid.UUID(ord.Id).String())
	}

	var (
		listedIDs []string
		cursor    string
	)
	for range 5 {
		path := "/orders?limit=2"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		listResp := env.do(http.MethodGet, path, tok, nil, "")
		if listResp.Status != http.StatusOK {
			t.Fatalf("list status = %d, body=%s", listResp.Status, string(listResp.Body))
		}
		var page oapi.OrderList
		if err := jsonv2.Unmarshal(listResp.Body, &page); err != nil {
			t.Fatalf("decode OrderList: %v", err)
		}
		for _, item := range page.Items {
			listedIDs = append(listedIDs, uuid.UUID(item.Id).String())
		}
		if page.NextCursor == nil {
			break
		}
		cursor = *page.NextCursor
	}

	if len(listedIDs) != len(expectedIDs) {
		t.Fatalf("listed count = %d, want %d", len(listedIDs), len(expectedIDs))
	}
	for i := range expectedIDs {
		want := expectedIDs[len(expectedIDs)-1-i]
		if listedIDs[i] != want {
			t.Fatalf("listedIDs[%d] = %s, want %s", i, listedIDs[i], want)
		}
	}
}

func TestOrdersAuthNAuthZAndTenantIsolationHTTP(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Parallel()

	env := newTestEnv(t, 1<<20)
	tenantA := uuid.NewV7()
	tenantB := uuid.NewV7()
	prod := uuid.NewV7()
	body := fmt.Sprintf(`{"currency":"IDR","line_items":[{"product_id":%q,"quantity":1,"unit_price_minor":10000}]}`, prod.String())

	// 401 tanpa token dan dengan token tidak valid.
	decodeProblem(t, env.do(http.MethodGet, "/orders", "", nil, ""), http.StatusUnauthorized)
	decodeProblem(t, env.do(http.MethodPost, "/orders", "", map[string]string{"Idempotency-Key": "k1"}, body), http.StatusUnauthorized)
	decodeProblem(t, env.do(http.MethodGet, "/orders", "v4.public.invalid-token", nil, ""), http.StatusUnauthorized)

	readOnlyA := env.token(tenantA, "orders:read")
	writeOnlyA := env.token(tenantA, "orders:write")
	fullA := env.token(tenantA, "orders:read", "orders:write")
	fullB := env.token(tenantB, "orders:read", "orders:write")

	// 403 untuk Tenant sama tetapi scope tidak mencukupi.
	if prob := decodeProblem(t, env.do(http.MethodPost, "/orders", readOnlyA, map[string]string{"Idempotency-Key": "ro-create"}, body), http.StatusForbidden); prob.Code != "insufficient_scope" {
		t.Fatalf("read-only POST code = %q, want insufficient_scope", prob.Code)
	}

	createResp := env.do(http.MethodPost, "/orders", writeOnlyA, map[string]string{"Idempotency-Key": "shared-tenant-key"}, body)
	if createResp.Status != http.StatusCreated {
		t.Fatalf("write-only POST status = %d, want 201", createResp.Status)
	}
	orderA := decodeOrder(t, createResp)
	orderAID := uuid.UUID(orderA.Id).String()

	if prob := decodeProblem(t, env.do(http.MethodGet, "/orders/"+orderAID, writeOnlyA, nil, ""), http.StatusForbidden); prob.Code != "insufficient_scope" {
		t.Fatalf("write-only GET code = %q, want insufficient_scope", prob.Code)
	}
	if prob := decodeProblem(t, env.do(http.MethodGet, "/orders", writeOnlyA, nil, ""), http.StatusForbidden); prob.Code != "insufficient_scope" {
		t.Fatalf("write-only list code = %q, want insufficient_scope", prob.Code)
	}
	if prob := decodeProblem(t, env.do(http.MethodPost, "/orders/"+orderAID+"/place", readOnlyA, map[string]string{"Idempotency-Key": "ro-place", "If-Match": `"1"`}, ""), http.StatusForbidden); prob.Code != "insufficient_scope" {
		t.Fatalf("read-only place code = %q, want insufficient_scope", prob.Code)
	}

	// 404 untuk resource milik Tenant lain walaupun pemanggil memiliki orders:read + orders:write.
	decodeProblem(t, env.do(http.MethodGet, "/orders/"+orderAID, fullB, nil, ""), http.StatusNotFound)
	decodeProblem(t, env.do(http.MethodPut, "/orders/"+orderAID+"/line-items", fullB, map[string]string{"If-Match": `"1"`}, fmt.Sprintf(`{"line_items":[{"product_id":%q,"quantity":2,"unit_price_minor":10000}]}`, prod.String())), http.StatusNotFound)
	decodeProblem(t, env.do(http.MethodPost, "/orders/"+orderAID+"/place", fullB, map[string]string{"Idempotency-Key": "b-place", "If-Match": `"1"`}, ""), http.StatusNotFound)

	listBResp := env.do(http.MethodGet, "/orders", fullB, nil, "")
	if listBResp.Status != http.StatusOK {
		t.Fatalf("tenant B list status = %d", listBResp.Status)
	}
	var listB oapi.OrderList
	if err := jsonv2.Unmarshal(listBResp.Body, &listB); err != nil {
		t.Fatalf("decode tenant B list: %v", err)
	}
	if len(listB.Items) != 0 {
		t.Fatalf("tenant B saw %d orders, want 0", len(listB.Items))
	}

	// Idempotency-Key ter-scope per Tenant: key yang sama pada Tenant B berhasil membuat Order sendiri.
	createBResp := env.do(http.MethodPost, "/orders", fullB, map[string]string{"Idempotency-Key": "shared-tenant-key"}, fmt.Sprintf(`{"currency":"USD","line_items":[{"product_id":%q,"quantity":3,"unit_price_minor":500}]}`, prod.String()))
	if createBResp.Status != http.StatusCreated {
		t.Fatalf("tenant B create with same key status = %d, want 201; body=%s", createBResp.Status, string(createBResp.Body))
	}
	orderB := decodeOrder(t, createBResp)
	if orderB.Id == orderA.Id || uuid.UUID(orderB.TenantId) != tenantB {
		t.Fatalf("tenant B order leaked tenant A state: %+v", orderB)
	}

	// Pastikan Order Tenant A masih dapat diakses utuh oleh Tenant A.
	getAResp := env.do(http.MethodGet, "/orders/"+orderAID, fullA, nil, "")
	if getAResp.Status != http.StatusOK {
		t.Fatalf("tenant A GET status = %d", getAResp.Status)
	}
}

func TestOrdersIfMatchPreconditionsHTTP(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Parallel()

	env := newTestEnv(t, 1<<20)
	tenantID := uuid.NewV7()
	tok := env.token(tenantID, "orders:read", "orders:write")
	prod := uuid.NewV7()

	createBody := fmt.Sprintf(`{"currency":"IDR","line_items":[{"product_id":%q,"quantity":1,"unit_price_minor":20000}]}`, prod.String())
	createResp := env.do(http.MethodPost, "/orders", tok, map[string]string{"Idempotency-Key": "precond-create"}, createBody)
	if createResp.Status != http.StatusCreated {
		t.Fatalf("create status = %d", createResp.Status)
	}
	orderID := uuid.UUID(decodeOrder(t, createResp).Id).String()
	replaceBody := fmt.Sprintf(`{"line_items":[{"product_id":%q,"quantity":2,"unit_price_minor":20000}]}`, prod.String())

	// 428 tanpa If-Match.
	if prob := decodeProblem(t, env.do(http.MethodPut, "/orders/"+orderID+"/line-items", tok, nil, replaceBody), http.StatusPreconditionRequired); prob.Code != "missing_precondition" {
		t.Fatalf("PUT missing If-Match code = %q, want missing_precondition", prob.Code)
	}
	if prob := decodeProblem(t, env.do(http.MethodPost, "/orders/"+orderID+"/place", tok, map[string]string{"Idempotency-Key": "missing-if-match"}, ""), http.StatusPreconditionRequired); prob.Code != "missing_precondition" {
		t.Fatalf("POST place missing If-Match code = %q, want missing_precondition", prob.Code)
	}
	// Header If-Match dikirim tetapi kosong pada protokol HTTP dipetakan sebagai 400 malformed request.
	decodeProblem(t, env.do(http.MethodPost, "/orders/"+orderID+"/place", tok, map[string]string{"Idempotency-Key": "blank-if-match", "If-Match": "   "}, ""), http.StatusBadRequest)

	// 400 untuk If-Match rusak atau wildcard.
	malformedHeaders := []string{"*", `W/"1"`, "1", `"0"`, `"abc"`, `"1", "2"`}
	for i, bad := range malformedHeaders {
		putResp := env.do(http.MethodPut, "/orders/"+orderID+"/line-items", tok, map[string]string{"If-Match": bad}, replaceBody)
		if prob := decodeProblem(t, putResp, http.StatusBadRequest); prob.Code != "invalid_if_match" {
			t.Fatalf("PUT bad If-Match %q code = %q, want invalid_if_match", bad, prob.Code)
		}

		postResp := env.do(
			http.MethodPost,
			"/orders/"+orderID+"/place",
			tok,
			map[string]string{"Idempotency-Key": fmt.Sprintf("bad-if-match-%d", i), "If-Match": bad},
			"",
		)
		if prob := decodeProblem(t, postResp, http.StatusBadRequest); prob.Code != "invalid_if_match" {
			t.Fatalf("POST bad If-Match %q code = %q, want invalid_if_match", bad, prob.Code)
		}
	}

	// Naikkan revision ke 2 melalui PUT, lalu verifikasi ETag basi "1" menghasilkan 412.
	okPut := env.do(http.MethodPut, "/orders/"+orderID+"/line-items", tok, map[string]string{"If-Match": `"1"`}, replaceBody)
	if okPut.Status != http.StatusOK || okPut.Headers.Get("ETag") != `"2"` {
		t.Fatalf("valid PUT status=%d etag=%q", okPut.Status, okPut.Headers.Get("ETag"))
	}

	stalePut := env.do(http.MethodPut, "/orders/"+orderID+"/line-items", tok, map[string]string{"If-Match": `"1"`}, replaceBody)
	if prob := decodeProblem(t, stalePut, http.StatusPreconditionFailed); prob.Code != "revision_mismatch" {
		t.Fatalf("stale PUT code = %q, want revision_mismatch", prob.Code)
	}

	stalePlace := env.do(http.MethodPost, "/orders/"+orderID+"/place", tok, map[string]string{"Idempotency-Key": "stale-place", "If-Match": `"1"`}, "")
	if prob := decodeProblem(t, stalePlace, http.StatusPreconditionFailed); prob.Code != "revision_mismatch" {
		t.Fatalf("stale POST place code = %q, want revision_mismatch", prob.Code)
	}
}

func TestIdempotencyEvaluatedBeforeIfMatchHTTP(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Parallel()

	env := newTestEnv(t, 1<<20)
	tenantID := uuid.NewV7()
	tok := env.token(tenantID, "orders:read", "orders:write")
	prod := uuid.NewV7()

	createBody := fmt.Sprintf(`{"currency":"IDR","line_items":[{"product_id":%q,"quantity":1,"unit_price_minor":50000}]}`, prod.String())
	createResp := env.do(http.MethodPost, "/orders", tok, map[string]string{"Idempotency-Key": "idem-order-create"}, createBody)
	if createResp.Status != http.StatusCreated {
		t.Fatalf("create status = %d", createResp.Status)
	}
	orderID := uuid.UUID(decodeOrder(t, createResp).Id).String()

	// Permintaan pertama menaikkan revision dari 1 ke 2.
	firstPlace := env.do(
		http.MethodPost,
		"/orders/"+orderID+"/place",
		tok,
		map[string]string{"Idempotency-Key": "place-retry-key", "If-Match": `"1"`},
		"",
	)
	if firstPlace.Status != http.StatusOK || firstPlace.Headers.Get("ETag") != `"2"` {
		t.Fatalf("first place status=%d etag=%q body=%s", firstPlace.Status, firstPlace.Headers.Get("ETag"), string(firstPlace.Body))
	}
	placed := decodeOrder(t, firstPlace)
	if placed.Status != oapi.Placed || placed.Revision != 2 {
		t.Fatalf("unexpected placed order: %+v", placed)
	}

	// Retry sah mengirim ulang If-Match: "1" (kini basi terhadap DB revision 2).
	// Karena Idempotency-Key dievaluasi sebelum If-Match, server memutar ulang 200 OK, bukan 412.
	retryPlace := env.do(
		http.MethodPost,
		"/orders/"+orderID+"/place",
		tok,
		map[string]string{"Idempotency-Key": "place-retry-key", "If-Match": `"1"`},
		"",
	)
	if retryPlace.Status != http.StatusOK {
		t.Fatalf("retry place status = %d, want 200 (not 412); body=%s", retryPlace.Status, string(retryPlace.Body))
	}
	if retryPlace.Headers.Get("ETag") != `"2"` {
		t.Fatalf("retry ETag = %q, want \"2\"", retryPlace.Headers.Get("ETag"))
	}
	if !bytes.Equal(retryPlace.Body, firstPlace.Body) {
		t.Fatalf("retry body = %s, want exact replay %s", string(retryPlace.Body), string(firstPlace.Body))
	}

	// Bahkan setelah Order maju ke status paid (revision 3), replay key lama tetap mengembalikan respons place yang tersimpan.
	payResp := env.do(http.MethodPost, "/orders/"+orderID+"/pay", tok, map[string]string{"Idempotency-Key": "pay-next", "If-Match": `"2"`}, "")
	if payResp.Status != http.StatusOK || payResp.Headers.Get("ETag") != `"3"` {
		t.Fatalf("pay status=%d etag=%q", payResp.Status, payResp.Headers.Get("ETag"))
	}

	secondRetry := env.do(
		http.MethodPost,
		"/orders/"+orderID+"/place",
		tok,
		map[string]string{"Idempotency-Key": "place-retry-key", "If-Match": `"1"`},
		"",
	)
	if secondRetry.Status != http.StatusOK || secondRetry.Headers.Get("ETag") != `"2"` {
		t.Fatalf("second retry status=%d etag=%q, want 200 and \"2\"", secondRetry.Status, secondRetry.Headers.Get("ETag"))
	}

	// Pastikan state terkini di database tetap paid pada revision 3.
	current := env.do(http.MethodGet, "/orders/"+orderID, tok, nil, "")
	if current.Status != http.StatusOK || current.Headers.Get("ETag") != `"3"` {
		t.Fatalf("current GET status=%d etag=%q", current.Status, current.Headers.Get("ETag"))
	}
	if got := decodeOrder(t, current); got.Status != oapi.Paid || got.Revision != 3 {
		t.Fatalf("current order mutated by replay: %+v", got)
	}
}

func TestStrictJSONValidationEndToEndHTTP(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Parallel()

	env := newTestEnv(t, 1<<20)
	tenantID := uuid.NewV7()
	tok := env.token(tenantID, "orders:read", "orders:write")
	prod := uuid.NewV7()

	// Member tak dikenal pada root body create -> 400.
	unknownRootCreate := fmt.Sprintf(`{"currency":"IDR","line_items":[],"unknown_root":true}`)
	resp1 := env.do(http.MethodPost, "/orders", tok, map[string]string{"Idempotency-Key": "strict-1"}, unknownRootCreate)
	if prob := decodeProblem(t, resp1, http.StatusBadRequest); prob.Code != "invalid_body" {
		t.Fatalf("unknown root create code = %q, want invalid_body", prob.Code)
	}

	// Member tak dikenal pada nested line_items body create -> 400.
	unknownNestedCreate := fmt.Sprintf(
		`{"currency":"IDR","line_items":[{"product_id":%q,"quantity":1,"unit_price_minor":10000,"unknown_nested":"x"}]}`,
		prod.String(),
	)
	resp2 := env.do(http.MethodPost, "/orders", tok, map[string]string{"Idempotency-Key": "strict-2"}, unknownNestedCreate)
	if prob := decodeProblem(t, resp2, http.StatusBadRequest); prob.Code != "invalid_body" {
		t.Fatalf("unknown nested create code = %q, want invalid_body", prob.Code)
	}

	// Buat order sah lalu uji PUT /orders/{id}/line-items terhadap unknown field root dan nested.
	validCreate := fmt.Sprintf(`{"currency":"IDR","line_items":[{"product_id":%q,"quantity":1,"unit_price_minor":10000}]}`, prod.String())
	createdResp := env.do(http.MethodPost, "/orders", tok, map[string]string{"Idempotency-Key": "strict-valid"}, validCreate)
	if createdResp.Status != http.StatusCreated {
		t.Fatalf("valid create status = %d", createdResp.Status)
	}
	orderID := uuid.UUID(decodeOrder(t, createdResp).Id).String()

	resp3 := env.do(http.MethodPut, "/orders/"+orderID+"/line-items", tok, map[string]string{"If-Match": `"1"`}, `{"line_items":[],"extra":1}`)
	if prob := decodeProblem(t, resp3, http.StatusBadRequest); prob.Code != "invalid_body" {
		t.Fatalf("unknown root PUT code = %q, want invalid_body", prob.Code)
	}

	unknownNestedPut := fmt.Sprintf(`{"line_items":[{"product_id":%q,"quantity":2,"unit_price_minor":10000,"typo":1}]}`, prod.String())
	resp4 := env.do(http.MethodPut, "/orders/"+orderID+"/line-items", tok, map[string]string{"If-Match": `"1"`}, unknownNestedPut)
	if prob := decodeProblem(t, resp4, http.StatusBadRequest); prob.Code != "invalid_body" {
		t.Fatalf("unknown nested PUT code = %q, want invalid_body", prob.Code)
	}
}

func TestFullMiddlewareChainActiveTogetherHTTP(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Parallel()

	// Batasi MaxBodyBytes ke 256 byte agar keempat middleware diuji bersamaan secara nyata.
	env := newTestEnv(t, 256)
	tenantID := uuid.NewV7()
	tok := env.token(tenantID, "orders:read", "orders:write")
	prod := uuid.NewV7()

	oversized := fmt.Sprintf(
		`{"currency":"IDR","line_items":[{"product_id":%q,"quantity":1,"unit_price_minor":100}],"pad":%q}`,
		prod.String(),
		strings.Repeat("a", 300),
	)

	// 1. Tanpa token, AuthN menolak 401 sebelum Idempotency-Key atau StrictBodyValidation menyentuh body/DB.
	unauthResp := env.do(http.MethodPost, "/orders", "", nil, oversized)
	decodeProblem(t, unauthResp, http.StatusUnauthorized)
	if unauthResp.Headers.Get("X-Content-Type-Options") != "nosniff" || unauthResp.Headers.Get("X-Request-Id") == "" {
		t.Fatalf("expected global security & request-id headers on 401: %+v", unauthResp.Headers)
	}

	// 2. Dengan token sah, body yang melebihi MaxBytesReader dihentikan sebelum mutasi atau penyimpanan idempotency.
	overLimitResp := env.do(http.MethodPost, "/orders", tok, map[string]string{"Idempotency-Key": "chain-key"}, oversized)
	if prob := decodeProblem(t, overLimitResp, http.StatusBadRequest); prob.Code != "read_body_failed" {
		t.Fatalf("oversized POST code = %q, want read_body_failed", prob.Code)
	}

	var idemCount int
	if err := env.pool.QueryRow(t.Context(), "SELECT count(*) FROM platform.idempotency_keys").Scan(&idemCount); err != nil {
		t.Fatalf("count idempotency_keys: %v", err)
	}
	if idemCount != 0 {
		t.Fatalf("idempotency_keys count = %d after MaxBytes rejection, want 0", idemCount)
	}

	// 3. Body di bawah batas tetapi memiliki unknown member ditolak StrictBodyValidation (400) dan klaim idempotency di-rollback.
	strictFailBody := `{"currency":"IDR","line_items":[],"unknown":1}`
	strictFailResp := env.do(http.MethodPost, "/orders", tok, map[string]string{"Idempotency-Key": "chain-key"}, strictFailBody)
	if prob := decodeProblem(t, strictFailResp, http.StatusBadRequest); prob.Code != "invalid_body" {
		t.Fatalf("strict failure code = %q, want invalid_body", prob.Code)
	}
	if err := env.pool.QueryRow(t.Context(), "SELECT count(*) FROM platform.idempotency_keys").Scan(&idemCount); err != nil {
		t.Fatalf("count idempotency_keys after rollback: %v", err)
	}
	if idemCount != 0 {
		t.Fatalf("expected rolled-back idempotency claim, got %d rows", idemCount)
	}

	// 4. Key yang sama tetap dapat dipakai untuk request valid berikutnya hingga mencapai handler dan menyimpan 201.
	validSmallBody := fmt.Sprintf(`{"currency":"IDR","line_items":[{"product_id":%q,"quantity":1,"unit_price_minor":5000}]}`, prod.String())
	okResp := env.do(http.MethodPost, "/orders", tok, map[string]string{"Idempotency-Key": "chain-key"}, validSmallBody)
	if okResp.Status != http.StatusCreated || okResp.Headers.Get("ETag") != `"1"` {
		t.Fatalf("valid chain POST status=%d etag=%q body=%s", okResp.Status, okResp.Headers.Get("ETag"), string(okResp.Body))
	}
	orderID := uuid.UUID(decodeOrder(t, okResp).Id).String()

	// 5. MaxBytesReader juga membatasi PUT /orders/{id}/line-items sebelum StrictBodyValidation selesai membaca.
	oversizedPut := fmt.Sprintf(
		`{"line_items":[{"product_id":%q,"quantity":1,"unit_price_minor":5000},{"product_id":%q,"quantity":1,"unit_price_minor":5000},{"product_id":%q,"quantity":1,"unit_price_minor":5000}]}`,
		uuid.NewV7().String(),
		uuid.NewV7().String(),
		uuid.NewV7().String(),
	)
	overPutResp := env.do(http.MethodPut, "/orders/"+orderID+"/line-items", tok, map[string]string{"If-Match": `"1"`}, oversizedPut)
	if prob := decodeProblem(t, overPutResp, http.StatusBadRequest); prob.Code != "read_body_failed" {
		t.Fatalf("oversized PUT code = %q, want read_body_failed", prob.Code)
	}
}
