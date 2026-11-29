package server

import (
	"database/sql"
	"errors"
	"net/http"
	"time"
)

// Existing valid sessions can open the page without waiting for a disk-backed
// renewal commit. Every business API still validates the session and group version.
func (a *app) handleResumeSession(w http.ResponseWriter, r *http.Request) {
	refreshToken, csrfToken, err := refreshCredentials(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var session refreshSession
	err = a.db.QueryRowContext(
		r.Context(),
		`SELECT id,user_id,COALESCE(current_group_id,0),group_version,expires_at
		FROM refresh_sessions
		WHERE token_hash=? AND csrf_hash=? AND revoked_at IS NULL AND expires_at>?`,
		tokenHash(refreshToken),
		tokenHash(csrfToken),
		time.Now().UTC(),
	).Scan(
		&session.ID,
		&session.UserID,
		&session.CurrentGroupID,
		&session.GroupVersion,
		&session.ExpiresAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		writeError(w, http.StatusServiceUnavailable, "session_resume_failed")
		return
	}
	if time.Until(session.ExpiresAt) <= time.Minute {
		writeError(w, http.StatusConflict, "refresh_required")
		return
	}
	user, err := a.users.CurrentUser(r.Context(), session.UserID, session.CurrentGroupID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	active, err := a.activeRefreshSession(
		r.Context(),
		session.ID,
		session.UserID,
		user.CurrentGroupID,
		session.GroupVersion,
	)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "session_resume_failed")
		return
	}
	if !active {
		writeError(w, http.StatusConflict, "refresh_required")
		return
	}
	token, err := a.signToken(tokenClaims{
		UserID:         session.UserID,
		CurrentGroupID: user.CurrentGroupID,
		SessionID:      session.ID,
		GroupVersion:   session.GroupVersion,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "token_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "user": user})
}

// Renewal after page load updates cookies only. Failure leaves the currently
// valid cookie and token intact; normal refresh keeps its existing error behavior.
func (a *app) handleRenewSession(w http.ResponseWriter, r *http.Request) {
	refreshToken, csrfToken, err := refreshCredentials(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	session, err := a.refreshSession(r.Context(), refreshToken, csrfToken)
	if err != nil {
		if err.Error() == "invalid_refresh_session" {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		writeError(w, http.StatusServiceUnavailable, "session_renewal_failed")
		return
	}
	if _, err := a.users.CurrentUser(r.Context(), session.UserID, session.CurrentGroupID); err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	setAuthCookies(w, r, refreshToken, csrfToken, session.ExpiresAt)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
