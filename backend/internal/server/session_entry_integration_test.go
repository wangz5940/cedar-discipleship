//go:build integration

package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"agp/backend/internal/testdb"
)

func entrySessionRequest(token, csrf string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.AddCookie(&http.Cookie{Name: refreshCookieName, Value: token})
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: csrf})
	req.Header.Set(csrfHeaderName, csrf)
	return req
}

func entryAccessToken(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	var data struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || data.Token == "" {
		t.Fatalf("resume: %d %s", response.Code, response.Body)
	}
	return data.Token
}

func assertEntryAccess(t *testing.T, a *app, token string, status int) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	a.auth(a.handleMe)(response, req)
	if response.Code != status {
		t.Fatalf("protected account entry: %d %s, want %d", response.Code, response.Body, status)
	}
}

func TestResumeSessionDoesNotWaitForRenewalWrites(t *testing.T) {
	a, db := passwordSessionFixture(t)
	testdb.Exec(t, db, `UPDATE refresh_sessions SET current_group_id=1 WHERE id=1`)
	var before time.Time
	if err := db.QueryRow(`SELECT expires_at FROM refresh_sessions WHERE id=1`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	testdb.Exec(t, db, `CREATE TRIGGER reject_entry_renewal BEFORE UPDATE ON refresh_sessions
		FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='renewal unavailable'`)
	response := httptest.NewRecorder()
	a.handleResumeSession(response, entrySessionRequest("user-1-device-0", "csrf"))
	token := entryAccessToken(t, response)
	if len(response.Result().Cookies()) != 0 {
		t.Fatal("read-only resume changed cookies")
	}
	var after time.Time
	if err := db.QueryRow(`SELECT expires_at FROM refresh_sessions WHERE id=1`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if !before.Equal(after) {
		t.Fatal("read-only resume extended expiration")
	}
	assertEntryAccess(t, a, token, http.StatusOK)
	response = httptest.NewRecorder()
	a.handleRenewSession(response, entrySessionRequest("user-1-device-0", "csrf"))
	if response.Code != http.StatusServiceUnavailable || len(response.Result().Cookies()) != 0 {
		t.Fatalf("optional renewal failure changed the session: %d %s", response.Code, response.Body)
	}
	assertEntryAccess(t, a, token, http.StatusOK)
	response = httptest.NewRecorder()
	a.handleRefreshSession(response, entrySessionRequest("user-1-device-0", "csrf"))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("normal refresh error changed: %d", response.Code)
	}
}

func TestResumeSessionOpensWhileTheRenewalRowIsLocked(t *testing.T) {
	a, db := passwordSessionFixture(t)
	testdb.Exec(t, db, `UPDATE refresh_sessions SET current_group_id=1 WHERE id=1`)
	locked, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer locked.Rollback()
	var id uint64
	if err := locked.QueryRow(`SELECT id FROM refresh_sessions WHERE id=1 FOR UPDATE`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	response := httptest.NewRecorder()
	a.handleResumeSession(response, entrySessionRequest("user-1-device-0", "csrf").WithContext(ctx))
	assertEntryAccess(t, a, entryAccessToken(t, response), http.StatusOK)
}

func TestResumeSessionRejectsInvalidIdentity(t *testing.T) {
	for _, name := range []string{"revoked", "expired", "csrf", "disabled"} {
		t.Run(name, func(t *testing.T) {
			a, db := passwordSessionFixture(t)
			csrf := "csrf"
			switch name {
			case "revoked":
				testdb.Exec(t, db, `UPDATE refresh_sessions SET revoked_at=NOW() WHERE id=1`)
			case "expired":
				testdb.Exec(t, db, `UPDATE refresh_sessions SET expires_at=DATE_SUB(UTC_TIMESTAMP(),INTERVAL 1 HOUR) WHERE id=1`)
			case "csrf":
				csrf = "wrong"
			case "disabled":
				testdb.Exec(t, db, `UPDATE users SET status=0 WHERE id=1`)
			}
			response := httptest.NewRecorder()
			a.handleResumeSession(response, entrySessionRequest("user-1-device-0", csrf))
			if response.Code != http.StatusUnauthorized || len(response.Result().Cookies()) != 0 {
				t.Fatalf("invalid identity: %d %s", response.Code, response.Body)
			}
		})
	}
}

func TestEntrySessionRenewalAndExpiryBoundary(t *testing.T) {
	a, db := passwordSessionFixture(t)
	testdb.Exec(t, db, `UPDATE refresh_sessions SET current_group_id=1,
		expires_at=DATE_ADD(UTC_TIMESTAMP(),INTERVAL 30 SECOND) WHERE id=1`)
	response := httptest.NewRecorder()
	a.handleResumeSession(response, entrySessionRequest("user-1-device-0", "csrf"))
	if response.Code != http.StatusConflict || len(response.Result().Cookies()) != 0 {
		t.Fatalf("near expiration must use normal refresh: %d %s", response.Code, response.Body)
	}
	response = httptest.NewRecorder()
	a.handleRefreshSession(response, entrySessionRequest("user-1-device-0", "csrf"))
	token := entryAccessToken(t, response)
	if len(response.Result().Cookies()) == 0 {
		t.Fatal("normal refresh did not renew cookies")
	}
	response = httptest.NewRecorder()
	a.handleRenewSession(response, entrySessionRequest("user-1-device-0", "csrf"))
	if response.Code != http.StatusOK || len(response.Result().Cookies()) == 0 {
		t.Fatalf("background renewal: %d %s", response.Code, response.Body)
	}
	var data map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if data["token"] != nil || data["user"] != nil {
		t.Fatal("background renewal replaced access identity")
	}
	assertEntryAccess(t, a, token, http.StatusOK)
}

func TestResumedAccessStillRequiresCurrentGroupVersion(t *testing.T) {
	a, db := passwordSessionFixture(t)
	testdb.Exec(t, db, `UPDATE refresh_sessions SET current_group_id=1 WHERE id=3`)
	response := httptest.NewRecorder()
	a.handleResumeSession(response, entrySessionRequest("user-2-device-0", "csrf"))
	token := entryAccessToken(t, response)
	assertEntryAccess(t, a, token, http.StatusOK)
	testdb.Exec(t, db, `UPDATE refresh_sessions SET current_group_id=2,group_version=group_version+1 WHERE id=3`)
	assertEntryAccess(t, a, token, http.StatusUnauthorized)
	response = httptest.NewRecorder()
	a.handleResumeSession(response, entrySessionRequest("user-2-device-0", "csrf"))
	assertEntryAccess(t, a, entryAccessToken(t, response), http.StatusOK)
}
