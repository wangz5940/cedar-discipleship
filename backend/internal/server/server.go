package server

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	assetdomain "agp/backend/internal/asset"
	auditdomain "agp/backend/internal/audit"
	backupdomain "agp/backend/internal/backup"
	checkindomain "agp/backend/internal/checkin"
	feedbackdomain "agp/backend/internal/feedback"
	learningdomain "agp/backend/internal/learning"
	"agp/backend/internal/logctx"
	ministrydomain "agp/backend/internal/ministry"
	notificationdomain "agp/backend/internal/notification"
	"agp/backend/internal/ovcm"
	statisticsdomain "agp/backend/internal/statistics"
	"agp/backend/internal/studymemory"
	userdomain "agp/backend/internal/user"

	_ "github.com/go-sql-driver/mysql"
)

const (
	roleGroupAdmin  = "group_admin"
	roleGroupLeader = "group_leader"
	appTZName       = "Asia/Shanghai"
)

type app struct {
	db            *sql.DB
	studyMemory   studymemory.Repository
	studyLearning studymemory.LearningRepository
	ovcmKeyHash   string
	ovcmCatalogue *ovcm.Catalogue
	secret        []byte
	resourceRoot  string
	migrationsDir string
	location      *time.Location
	learningPush  learningPushKeys
	tokenTTL      time.Duration
	refreshTTL    time.Duration
	loginLimiter  *loginLimiter
	audits        *auditdomain.Service
	assets        *assetdomain.Service
	backups       *backupdomain.Service
	checkins      *checkindomain.Service
	feedbacks     *feedbackdomain.Service
	learning      *learningdomain.Service
	ministry      *ministrydomain.Service
	statistics    *statisticsdomain.Service
	todayCache    *todayContentCache
	pdfRangeCache *pdfRangeCache
	cacheRefresh  chan uint64
	users         *userdomain.Service
	notifications interface {
		Enqueue(notificationdomain.Event) error
	}
	botManager interface {
		Robots(context.Context) []notificationdomain.RobotStatus
		Register(context.Context, notificationdomain.RobotRegistration) (notificationdomain.RobotStatus, error)
		Remove(string) error
		ClearFailed(string) (int, error)
		Assign(context.Context, string, notificationdomain.Target, uint64, uint64, time.Time) error
		BindingGroupID(string, int64) uint64
	}
	botAPIKey []byte

	automaticFeedback *automaticFeedbackReporter
}

type config struct {
	Addr                 string
	DSN                  string
	JWTSecret            string
	ResourceRoot         string
	MigrationsDir        string
	BootstrapUsername    string
	BootstrapPassword    string
	BootstrapDisplayName string
	TokenTTL             string
	RefreshTokenTTL      string
	PotatoRobots         string
	PotatoBotToken       string
	PotatoGroups         string
	NotificationDir      string
	BotAPIKey            string
	OVCMKeyHash          string
}

type ctxKey string

const (
	currentUserKey       ctxKey = "currentUser"
	requestAuditStateKey ctxKey = "requestAuditState"
)

type requestAuditState struct {
	recorded bool
	handled  bool
}

type currentUser = userdomain.UserVO
type group = userdomain.Group

type tokenClaims struct {
	UserID         uint64 `json:"uid"`
	CurrentGroupID uint64 `json:"gid,omitempty"`
	SessionID      uint64 `json:"sid,omitempty"`
	GroupVersion   uint64 `json:"gv,omitempty"`
	ExpiresAt      int64  `json:"exp"`
}

func Run() error {
	cfg := loadConfig()
	if err := validateConfig(cfg); err != nil {
		return err
	}
	tokenTTL, err := parseTokenTTL(cfg.TokenTTL)
	if err != nil {
		return err
	}
	refreshTTL, err := parseRefreshTokenTTL(cfg.RefreshTokenTTL)
	if err != nil {
		return err
	}
	db, err := sql.Open("mysql", cfg.DSN)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(time.Hour)
	if err := waitForDatabase(context.Background(), db.PingContext); err != nil {
		return err
	}

	loc, err := time.LoadLocation(appTZName)
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	feedbackReads, err := feedbackdomain.NewReadStateStore(cfg.ResourceRoot, time.Now())
	if err != nil {
		slog.Error("feedback reminder state unavailable", "error", err)
	}
	checkinSvc := checkindomain.NewService(checkindomain.NewMySQLRepository(db))
	a := &app{
		db:            db,
		studyMemory:   studymemory.NewMySQLRepository(db),
		studyLearning: studymemory.NewMySQLRepository(db),
		ovcmKeyHash:   cfg.OVCMKeyHash,
		secret:        []byte(cfg.JWTSecret),
		resourceRoot:  cfg.ResourceRoot,
		migrationsDir: cfg.MigrationsDir,
		location:      loc,
		tokenTTL:      tokenTTL,
		refreshTTL:    refreshTTL,
		loginLimiter:  newLoginLimiter(),
		audits:        auditdomain.NewService(auditdomain.NewMySQLRepository(db)),
		backups:       backupdomain.NewService(backupdomain.NewMySQLRepository(db)),
		assets: assetdomain.NewService(
			assetdomain.NewMySQLRepository(db),
			assetdomain.NewLocalStorage(cfg.ResourceRoot),
			"",
		),
		checkins: checkinSvc,
		feedbacks: feedbackdomain.NewService(
			feedbackdomain.NewMySQLRepository(db),
			feedbackdomain.NewLocalStorage(cfg.ResourceRoot),
			feedbackReads,
		),
		learning:      learningdomain.NewService(learningdomain.NewMySQLRepository(db)),
		ministry:      ministrydomain.NewService(ministrydomain.NewMySQLRepository(db)),
		statistics:    statisticsdomain.NewService(statisticsdomain.NewMySQLRepository(db)),
		todayCache:    newTodayContentCache(defaultTodayCacheMaxEntries, defaultTodayCacheMaxBytes, loc),
		pdfRangeCache: newPDFRangeCache(defaultPDFRangeCacheMaxEntries, defaultPDFRangeCacheMaxBytes),
		cacheRefresh:  make(chan uint64, defaultTodayCacheMaxEntries),
		users:         userdomain.NewService(userdomain.NewMySQLRepository(db)),
		botAPIKey:     []byte(cfg.BotAPIKey),
	}
	if err := a.runMigrations(); err != nil {
		return err
	}
	if err := a.initLearningPush(); err != nil {
		return fmt.Errorf("initialize learning push: %w", err)
	}
	if err := a.ensureFuturePartitions(time.Now().In(loc), 2); err != nil {
		log.Printf("partition maintenance failed: %v", err)
	}
	if err := a.bootstrapSuperAdmin(cfg); err != nil {
		return err
	}
	robotConfigs, err := notificationdomain.ParseRobotConfigs(
		cfg.PotatoRobots,
		cfg.PotatoBotToken,
		cfg.PotatoGroups,
	)
	if err != nil {
		return err
	}
	a.automaticFeedback = newAutomaticFeedbackReporter(a.feedbacks)
	fleet, err := notificationdomain.NewFleet(
		cfg.NotificationDir,
		robotConfigs,
		feedbackNotificationSource{notificationdomain.NewCheckinSource(db, loc), a.automaticFeedback},
	)
	if err != nil {
		return err
	}
	if err := fleet.EnqueueInitial(time.Now().UTC()); err != nil {
		return fmt.Errorf("enqueue initial notification progress: %w", err)
	}
	a.notifications = fleet
	a.botManager = fleet
	notificationContext, stopNotifications := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	workers.Go(func() { fleet.Run(notificationContext) })
	workers.Go(func() { a.automaticFeedback.run(notificationContext) })
	workers.Go(func() { a.runLearningPush(notificationContext) })
	a.ovcmCatalogue = ovcm.New(cfg.ResourceRoot)
	workers.Go(func() { a.ovcmCatalogue.Run(notificationContext) })
	defer func() {
		stopNotifications()
		workers.Wait()
	}()
	cacheContext, stopCache := context.WithCancel(context.Background())
	defer stopCache()
	go a.runTodayCacheMaintenance(cacheContext)

	mux := http.NewServeMux()
	a.routes(mux)
	log.Printf("AGP backend listening on %s", cfg.Addr)
	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           withRequestLogging(withCommonHeaders(mux)),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	return server.ListenAndServe()
}

func loadConfig() config {
	return config{
		Addr:                 env("AGP_ADDR", ":8080"),
		DSN:                  env("AGP_DSN", "agp:agp@tcp(127.0.0.1:3306)/agp?parseTime=true&multiStatements=false&charset=utf8mb4,utf8"),
		JWTSecret:            env("AGP_JWT_SECRET", ""),
		ResourceRoot:         env("AGP_RESOURCE_ROOT", "/data/agp/resources"),
		MigrationsDir:        env("AGP_MIGRATIONS_DIR", "./migrations"),
		BootstrapUsername:    env("BOOTSTRAP_SUPERADMIN_USERNAME", "admin"),
		BootstrapPassword:    env("BOOTSTRAP_SUPERADMIN_PASSWORD", ""),
		BootstrapDisplayName: env("BOOTSTRAP_SUPERADMIN_DISPLAY_NAME", "超级管理员"),
		TokenTTL:             env("AGP_TOKEN_TTL", "15m"),
		RefreshTokenTTL:      env("AGP_REFRESH_TOKEN_TTL", "8760h"),
		PotatoRobots:         env("AGP_POTATO_ROBOTS", ""),
		PotatoBotToken:       env("AGP_POTATO_BOT_TOKEN", ""),
		PotatoGroups:         env("AGP_POTATO_GROUPS", ""),
		NotificationDir:      env("AGP_NOTIFICATION_DIR", "./data/notifications"),
		BotAPIKey:            env("AGP_BOT_API_KEY", ""),
		OVCMKeyHash:          strings.ToLower(strings.TrimSpace(env("AGP_OVCM_ACCESS_KEY_SHA256", ""))),
	}
}

func validateConfig(cfg config) error {
	if cfg.OVCMKeyHash != "" {
		hash, err := hex.DecodeString(cfg.OVCMKeyHash)
		if err != nil || len(hash) != 32 {
			return errors.New("AGP_OVCM_ACCESS_KEY_SHA256 must be a SHA-256 hex digest")
		}
	}
	if len(cfg.JWTSecret) < 32 {
		return errors.New("AGP_JWT_SECRET must be at least 32 characters")
	}
	if len(cfg.BootstrapPassword) < 8 {
		return errors.New("BOOTSTRAP_SUPERADMIN_PASSWORD must be at least 8 characters")
	}
	if _, err := parseTokenTTL(cfg.TokenTTL); err != nil {
		return err
	}
	if _, err := parseRefreshTokenTTL(cfg.RefreshTokenTTL); err != nil {
		return err
	}
	if _, err := notificationdomain.ParseRobotConfigs(cfg.PotatoRobots, cfg.PotatoBotToken, cfg.PotatoGroups); err != nil {
		return err
	}
	return nil
}

func parseTokenTTL(value string) (time.Duration, error) {
	value = strings.TrimSpace(strings.ToLower(value))
	switch value {
	case "", "0", "permanent", "never":
		return 0, nil
	}
	ttl, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("invalid AGP_TOKEN_TTL %q: %w", value, err)
	}
	if ttl < 0 {
		return 0, errors.New("AGP_TOKEN_TTL must not be negative")
	}
	return ttl, nil
}

func parseRefreshTokenTTL(value string) (time.Duration, error) {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		value = "8760h"
	}
	ttl, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("invalid AGP_REFRESH_TOKEN_TTL %q: %w", value, err)
	}
	if ttl <= 0 {
		return 0, errors.New("AGP_REFRESH_TOKEN_TTL must be positive")
	}
	return ttl, nil
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func (a *app) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", a.handleHealth)
	mux.HandleFunc("GET /api/bot/groups", a.botAuth(a.handleBotGroups))
	mux.HandleFunc("GET /api/bot/groups/{code}/config", a.botAuth(a.handleBotConfig))
	mux.HandleFunc("GET /api/bot/groups/{code}/assets/{id}/download", a.botAuth(a.handleBotAsset))
	mux.HandleFunc("GET /api/bot/groups/{code}/state", a.botAuth(a.handleBotState))
	mux.HandleFunc("GET /api/bot/groups/{code}/events", a.botAuth(a.handleBotEvents))
	mux.HandleFunc("POST /api/bot/groups/{code}/checkins", a.botAuth(a.handleBotCreateCheckin))
	mux.HandleFunc("DELETE /api/bot/groups/{code}/checkins/{id}", a.botAuth(a.handleBotDeleteCheckin))
	mux.HandleFunc("POST /api/auth/login", a.handleLogin)
	mux.HandleFunc("POST /api/auth/refresh", a.handleRefreshSession)
	mux.HandleFunc("POST /api/auth/resume", a.handleResumeSession)
	mux.HandleFunc("POST /api/auth/renew", a.handleRenewSession)
	mux.HandleFunc("POST /api/auth/logout", a.handleLogout)
	mux.HandleFunc("GET /api/auth/me", a.auth(a.handleMe))
	mux.HandleFunc("POST /api/auth/switch-group", a.auth(a.handleSwitchGroup))
	mux.HandleFunc("POST /api/auth/default-group", a.auth(a.handleSetDefaultGroup))
	mux.HandleFunc("PUT /api/personal-settings", a.auth(a.handleUpdatePersonalSettings))
	mux.HandleFunc("GET /api/personal-books", a.auth(a.handlePersonalBooks))
	mux.HandleFunc("PUT /api/personal-books", a.auth(a.handleSavePersonalBook))
	mux.HandleFunc("DELETE /api/personal-books/{date}", a.auth(a.handleDeletePersonalBook))
	mux.HandleFunc("PUT /api/personal-books/{date}/completion", a.auth(a.handlePersonalBookCompletion))
	mux.HandleFunc("DELETE /api/personal-books/{date}/completion", a.auth(a.handlePersonalBookCompletion))
	mux.HandleFunc("GET /api/study-memory", a.auth(a.handleStudyMemory))
	mux.HandleFunc("GET /api/study-access", a.auth(a.handleStudyAccess))
	mux.HandleFunc("GET /api/ovcm/catalogue", a.handleOvcmCatalogue)
	mux.HandleFunc("POST /api/study-access", a.auth(a.handleToggleStudyAccess))
	mux.HandleFunc("GET /api/assets/{id}/handout", a.auth(a.handleMediaHandout))
	mux.HandleFunc("PUT /api/assets/{id}/handout", a.auth(a.requireRole(roleGroupAdmin, a.handleMediaHandout)))
	mux.HandleFunc("PUT /api/study-memory/progress", a.auth(a.handleStudyProgress))
	mux.HandleFunc("PUT /api/study-memory/favorites", a.auth(a.handleStudyFavorite))
	mux.HandleFunc("POST /api/auth/change-password", a.auth(a.handleChangePassword))
	mux.HandleFunc("POST /api/feedback", a.auth(a.handleCreateFeedback))
	mux.HandleFunc("POST /api/feedback/automatic", a.auth(a.handleAutomaticFeedback))
	mux.HandleFunc("GET /api/feedback/automatic-settings", a.auth(a.handleAutomaticFeedbackSettings))
	mux.HandleFunc("GET /api/feedback/unread", a.auth(a.handleFeedbackUnread))
	mux.HandleFunc("POST /api/feedback/{id}/read", a.auth(a.handleOwnFeedbackRead))
	mux.HandleFunc("GET /api/feedback", a.auth(a.handleListOwnFeedback))
	mux.HandleFunc("GET /api/feedback/{id}", a.auth(a.handleOwnFeedbackDetail))
	mux.HandleFunc("GET /api/feedback/{id}/attachments/{attachment_id}", a.auth(a.handleOwnFeedbackAttachment))

	mux.HandleFunc("GET /api/app/bootstrap", a.auth(a.handleBootstrap))
	mux.HandleFunc("GET /api/today", a.auth(a.handleToday))
	mux.HandleFunc("GET /api/learning-reminders", a.auth(a.handleLearningReminders))
	mux.HandleFunc("GET /api/learning-reminders/push-key", a.auth(a.handleLearningPushKey))
	mux.HandleFunc("PUT /api/learning-reminders/push-subscription", a.auth(a.handleLearningPushSubscribe))
	mux.HandleFunc("DELETE /api/learning-reminders/push-subscription", a.auth(a.handleLearningPushUnsubscribe))
	mux.HandleFunc("POST /api/learning-reminders", a.auth(a.handleCreateLearningReminder))
	mux.HandleFunc("POST /api/learning-reminders/{id}/read", a.auth(a.handleReadLearningReminder))
	mux.HandleFunc("POST /api/learning-reminders/read-all", a.auth(a.handleReadAllLearningReminders))
	mux.HandleFunc("PUT /api/learning-reminders/preference", a.auth(a.handleLearningReminderPreference))
	mux.HandleFunc("GET /api/dashboard/summary", a.auth(a.handleDashboardSummary))
	mux.HandleFunc("GET /api/dashboard/task-completions", a.auth(a.handleDashboardTaskCompletions))
	mux.HandleFunc("GET /api/dashboard/monthly-ranking", a.auth(a.handleDashboardMonthlyRanking))
	mux.HandleFunc("PUT /api/dashboard/active-rule", a.auth(a.requireRole(roleGroupAdmin, a.handleDashboardActiveRule)))
	mux.HandleFunc("GET /api/members", a.auth(a.handleMembers))
	mux.HandleFunc("GET /api/members/{id}/calendar", a.auth(a.handleMemberCalendar))

	mux.HandleFunc("GET /api/ministry-groups", a.auth(a.handleMinistryGroups))
	mux.HandleFunc("POST /api/ministry-groups", a.auth(a.handleMinistryCreateGroup))
	mux.HandleFunc("GET /api/ministry-groups/{id}", a.auth(a.handleMinistryGroup))
	mux.HandleFunc("PUT /api/ministry-groups/{id}", a.auth(a.handleMinistryUpdateGroup))
	mux.HandleFunc("DELETE /api/ministry-groups/{id}", a.auth(a.handleMinistryDeleteGroup))
	mux.HandleFunc("POST /api/ministry-groups/{id}/join-request", a.auth(a.handleMinistryJoinRequest))
	mux.HandleFunc("POST /api/ministry-groups/{id}/leave", a.auth(a.handleMinistryLeave))
	mux.HandleFunc("PUT /api/ministry-groups/{id}/identity", a.auth(a.handleMinistryIdentity))
	mux.HandleFunc("PUT /api/ministry-groups/{id}/settings", a.auth(a.handleMinistrySettings))
	mux.HandleFunc("PUT /api/ministry-groups/{id}/members/{user_id}/role", a.auth(a.handleMinistryMemberRole))
	mux.HandleFunc("GET /api/ministry-requests", a.auth(a.handleMinistryRequests))
	mux.HandleFunc("POST /api/ministry-requests/{id}/decision", a.auth(a.handleMinistryRequestDecision))
	mux.HandleFunc("GET /api/ministry-notifications", a.auth(a.handleMinistryNotifications))
	mux.HandleFunc("POST /api/ministry-notifications/{id}/read", a.auth(a.handleMinistryNotificationRead))
	mux.HandleFunc("POST /api/ministry-groups/{id}/shares", a.auth(a.handleMinistryCreateShare))
	mux.HandleFunc("PUT /api/ministry-groups/{id}/shares/{share_id}", a.auth(a.handleMinistryUpdateShare))
	mux.HandleFunc("POST /api/ministry-groups/{id}/shares/{share_id}/decision", a.auth(a.handleMinistryShareDecision))
	mux.HandleFunc("PUT /api/ministry-groups/{id}/shares/{share_id}/pin", a.auth(a.handleMinistrySharePin))
	mux.HandleFunc("DELETE /api/ministry-groups/{id}/shares/{share_id}", a.auth(a.handleMinistryDeleteShare))
	mux.HandleFunc("POST /api/ministry-groups/{id}/shares/{share_id}/restore", a.auth(a.handleMinistryRestoreShare))
	mux.HandleFunc("POST /api/ministry-groups/{id}/progress", a.auth(a.handleMinistryCreateProgress))
	mux.HandleFunc("DELETE /api/ministry-groups/{id}/progress/{progress_id}", a.auth(a.handleMinistryDeleteProgress))
	mux.HandleFunc("POST /api/ministry-groups/{id}/progress/{progress_id}/restore", a.auth(a.handleMinistryRestoreProgress))
	mux.HandleFunc("POST /api/ministry-groups/{id}/attachments", a.auth(a.handleMinistryAttachment))
	mux.HandleFunc("GET /api/ministry-groups/{id}/attendance", a.auth(a.handleMinistryAttendance))
	mux.HandleFunc("PUT /api/ministry-groups/{id}/attendance/settings", a.auth(a.handleMinistryAttendanceSettings))
	mux.HandleFunc("PUT /api/ministry-groups/{id}/attendance/{date}/members/{user_id}", a.auth(a.handleMinistryAttendanceMark))
	mux.HandleFunc("GET /api/ministry-groups/{id}/attendance/export", a.auth(a.handleMinistryAttendanceExport))

	mux.HandleFunc("GET /api/study-weeks", a.auth(a.handleStudyWeeks))
	mux.HandleFunc("GET /api/study-weeks/current", a.auth(a.handleCurrentStudyWeek))
	mux.HandleFunc("POST /api/admin/study-weeks", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminCreateStudyWeek)))
	mux.HandleFunc("PUT /api/admin/study-weeks/{id}", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminUpdateStudyWeek)))
	mux.HandleFunc("PATCH /api/admin/study-weeks/{id}/enabled", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminStudyWeekEnabled)))
	mux.HandleFunc("DELETE /api/admin/study-weeks/{id}", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminDeleteStudyWeek)))

	mux.HandleFunc("POST /api/checkins", a.auth(a.handleCreateCheckin))
	mux.HandleFunc("DELETE /api/checkins/{id}", a.auth(a.handleDeleteOwnCheckin))
	mux.HandleFunc("GET /api/checkins", a.auth(a.handleListCheckins))
	mux.HandleFunc("GET /api/recite-attempts", a.auth(a.handleListReciteAttempts))
	mux.HandleFunc("GET /api/recite-attempts/{id}/paper", a.auth(a.handleGetRecitePaper))
	mux.HandleFunc("POST /api/recite-attempts", a.auth(a.handleCreateReciteAttempt))
	mux.HandleFunc("GET /api/recite-leaderboard", a.auth(a.handleReciteLeaderboard))
	mux.HandleFunc("DELETE /api/admin/checkins/{id}", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminDeleteCheckin)))

	mux.HandleFunc("GET /api/assets", a.auth(a.handleListAssets))
	mux.HandleFunc("GET /api/library", a.auth(a.handleResourceLibrary))
	mux.HandleFunc("GET /api/assets/{id}/download", a.auth(a.handleDownloadAsset))
	mux.HandleFunc("GET /api/assets/{id}/content", a.auth(a.handleAssetContent))
	mux.HandleFunc("GET /api/assets/{id}/playback", a.auth(a.handleAssetPlayback))
	mux.HandleFunc("GET /api/assets/{id}/stream", a.handleStreamAsset)
	mux.HandleFunc("GET /api/assets/{id}/range", a.auth(a.handleDownloadAssetRange))
	mux.HandleFunc("POST /api/admin/assets/upload", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminUploadAsset)))
	mux.HandleFunc("GET /api/admin/assets/{id}/sharing", a.auth(a.requireRole(roleGroupAdmin, a.handleAssetSharing)))
	mux.HandleFunc("PUT /api/admin/assets/{id}/sharing", a.auth(a.requireRole(roleGroupAdmin, a.handleUpdateAssetSharing)))
	mux.HandleFunc("PUT /api/admin/assets/{id}/title", a.auth(a.requireRole(roleGroupAdmin, a.handleRenameAsset)))
	mux.HandleFunc("PUT /api/admin/assets/{id}/category", a.auth(a.requireRole(roleGroupAdmin, a.handleChangeAssetCategory)))
	mux.HandleFunc("GET /api/admin/resource-library", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminResourceLibrary)))
	mux.HandleFunc("GET /api/admin/resource-groups", a.auth(a.requireRole(roleGroupAdmin, a.handleResourceGroups)))
	mux.HandleFunc("GET /api/admin/shared-resources", a.auth(a.requireRole(roleGroupAdmin, a.handleSharedResources)))
	mux.HandleFunc("POST /api/admin/resource-imports/preview", a.auth(a.requireRole(roleGroupAdmin, a.handleResourceImportPreview)))
	mux.HandleFunc("POST /api/admin/resource-imports", a.auth(a.requireRole(roleGroupAdmin, a.handleResourceImport)))
	mux.HandleFunc("PUT /api/admin/resource-batch/sharing", a.auth(a.requireRole(roleGroupAdmin, a.handleBatchAssetSharing)))
	mux.HandleFunc("PUT /api/admin/resource-batch/category", a.auth(a.requireRole(roleGroupAdmin, a.handleBatchAssetCategory)))
	mux.HandleFunc("DELETE /api/admin/resource-batch/assets", a.auth(a.requireRole(roleGroupAdmin, a.handleBatchDeleteAssets)))
	mux.HandleFunc("POST /api/admin/resource-batch/imports", a.auth(a.requireRole(roleGroupAdmin, a.handleBatchResourceImport)))
	mux.HandleFunc("DELETE /api/admin/resource-imports/{id}", a.auth(a.requireRole(roleGroupAdmin, a.handleRemoveResourceImport)))
	mux.HandleFunc("GET /api/admin/resource-import-history", a.auth(a.requireRole(roleGroupAdmin, a.handleResourceImportHistory)))
	mux.HandleFunc("GET /api/admin/resource-dependencies/graph", a.auth(a.requireRole(roleGroupAdmin, a.handleResourceDependencyGraph)))
	mux.HandleFunc("GET /api/admin/learning-config", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminLearningConfig)))
	mux.HandleFunc("PUT /api/admin/learning-config", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminSaveLearningConfig)))
	mux.HandleFunc("PUT /api/admin/resource-download", a.auth(a.requireRole(roleGroupAdmin, a.handleResourceDownloadSettings)))
	mux.HandleFunc("GET /api/admin/today-cache/metrics", a.auth(a.requireRole(roleGroupAdmin, a.handleTodayCacheMetrics)))
	mux.HandleFunc("DELETE /api/admin/today-cache", a.auth(a.requireRole(roleGroupAdmin, a.handleClearTodayCache)))
	mux.HandleFunc("GET /api/admin/exports/checkins-detail", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminExportCheckinsCSV)))
	mux.HandleFunc("GET /api/admin/exports/daily-summary", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminExportDailySummaryCSV)))
	mux.HandleFunc("GET /api/admin/exports/study-weeks", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminExportStudyWeeksExcel)))
	mux.HandleFunc("POST /api/admin/imports/study-weeks", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminImportStudyWeeksExcel)))
	mux.HandleFunc("GET /api/admin/exports/local-backup", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminExportLocalBackupJSON)))
	mux.HandleFunc("POST /api/admin/imports/local-backup", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminImportLocalBackupJSON)))
	mux.HandleFunc("POST /api/admin/members", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminCreateMember)))
	mux.HandleFunc("DELETE /api/admin/members/{id}", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminRemoveMember)))
	mux.HandleFunc("POST /api/admin/members/{id}/reset-password", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminResetMemberPassword)))
	mux.HandleFunc("PUT /api/admin/group/default-password", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminSetGroupDefaultPassword)))
	mux.HandleFunc("GET /api/admin/group/default-password", a.auth(a.requireRole(roleGroupAdmin, a.handleAdminGetGroupDefaultPassword)))
	mux.HandleFunc("POST /api/admin/members/{id}/admins", a.auth(a.requireRole(roleGroupAdmin, a.handleGrantGroupAdmin)))
	mux.HandleFunc("DELETE /api/admin/members/{id}/admins", a.auth(a.requireRole(roleGroupAdmin, a.handleRevokeGroupAdmin)))
	mux.HandleFunc("GET /api/admin/audit-logs", a.auth(a.requireRole(roleGroupAdmin, a.handleAuditLogs)))

	mux.HandleFunc("GET /api/super-admin/groups", a.auth(a.requireSuper(a.handleSuperListGroups)))
	mux.HandleFunc("GET /api/tenants", a.auth(a.handleTenants))
	mux.HandleFunc("POST /api/super-admin/tenants", a.auth(a.requireSuper(a.handleCreateTenant)))
	mux.HandleFunc("PUT /api/super-admin/tenants/{tenant_id}", a.auth(a.requireSuper(a.handleUpdateTenant)))
	mux.HandleFunc("DELETE /api/super-admin/tenants/{tenant_id}", a.auth(a.requireSuper(a.handleDeleteTenant)))
	mux.HandleFunc("PUT /api/super-admin/groups/{group_id}/tenant", a.auth(a.requireSuper(a.handleMoveGroupTenant)))
	mux.HandleFunc("GET /api/tenants/{tenant_id}/groups", a.auth(a.requireTenantAdmin(a.handleTenantGroups)))
	mux.HandleFunc("POST /api/tenants/{tenant_id}/groups", a.auth(a.requireTenantAdmin(a.handleTenantCreateGroup)))
	mux.HandleFunc("PUT /api/tenants/{tenant_id}/groups/{group_id}", a.auth(a.requireTenantAdmin(a.handleTenantUpdateGroup)))
	mux.HandleFunc("DELETE /api/tenants/{tenant_id}/groups/{group_id}", a.auth(a.requireTenantAdmin(a.handleTenantDeleteGroup)))
	mux.HandleFunc("GET /api/tenants/{tenant_id}/admins", a.auth(a.requireTenantAdmin(a.handleTenantAdmins)))
	mux.HandleFunc("POST /api/super-admin/tenants/{tenant_id}/admins", a.auth(a.requireSuper(a.handleCreateTenantAdmin)))
	mux.HandleFunc("PUT /api/super-admin/tenants/{tenant_id}/admins/{user_id}", a.auth(a.requireSuper(a.handleUpdateTenantAdmin)))
	mux.HandleFunc("GET /api/tenant-admin/recite-attempts", a.auth(a.requireCurrentTenantAdmin(a.handleSuperListReciteAttempts)))
	mux.HandleFunc("DELETE /api/tenant-admin/recite-attempts/{id}", a.auth(a.requireCurrentTenantAdmin(a.handleSuperDeleteReciteAttempt)))
	mux.HandleFunc("POST /api/super-admin/groups", a.auth(a.requireSuper(a.handleSuperCreateGroup)))
	mux.HandleFunc("PUT /api/super-admin/groups/{id}", a.auth(a.requireSuper(a.handleSuperUpdateGroup)))
	mux.HandleFunc("DELETE /api/super-admin/groups/{id}", a.auth(a.requireSuper(a.handleSuperDeleteGroup)))
	mux.HandleFunc("POST /api/super-admin/groups/{id}/default-password", a.auth(a.requireSuper(a.handleSuperSetGroupDefaultPassword)))
	mux.HandleFunc("GET /api/super-admin/users", a.auth(a.requireSuper(a.handleSuperListUsers)))
	mux.HandleFunc("GET /api/super-admin/account-links", a.auth(a.requireSuper(a.handleAccountLinkReviews)))
	mux.HandleFunc("POST /api/super-admin/account-links", a.auth(a.requireSuper(a.handleCreateAccountLinkReview)))
	mux.HandleFunc("POST /api/super-admin/account-links/{id}/review", a.auth(a.requireSuper(a.handleReviewAccountLink)))
	mux.HandleFunc("POST /api/super-admin/users", a.auth(a.requireSuper(a.handleSuperCreateUser)))
	mux.HandleFunc("POST /api/super-admin/users/reset-all-passwords", a.auth(a.requireSuper(a.handleSuperResetAllPasswords)))
	mux.HandleFunc("POST /api/super-admin/groups/{id}/members", a.auth(a.requireSuper(a.handleSuperAddGroupMember)))
	mux.HandleFunc("GET /api/super-admin/recite-attempts", a.auth(a.requireSuper(a.handleSuperListReciteAttempts)))
	mux.HandleFunc("DELETE /api/super-admin/recite-attempts/{id}", a.auth(a.requireSuper(a.handleSuperDeleteReciteAttempt)))
	mux.HandleFunc("GET /api/super-admin/audit-logs", a.auth(a.requireSuper(a.handleAllAuditLogs)))
	mux.HandleFunc("POST /api/super-admin/feedback/{id}/read", a.auth(a.requireSuper(a.handleSuperFeedbackRead)))
	mux.HandleFunc("GET /api/super-admin/feedback", a.auth(a.requireSuper(a.handleSuperListFeedback)))
	mux.HandleFunc("PUT /api/super-admin/feedback/automatic-settings", a.auth(a.requireSuper(a.handleSuperUpdateAutomaticFeedbackSettings)))
	mux.HandleFunc("GET /api/super-admin/feedback/{id}", a.auth(a.requireSuper(a.handleSuperFeedbackDetail)))
	mux.HandleFunc("GET /api/super-admin/feedback/{id}/attachments/{attachment_id}", a.auth(a.requireSuper(a.handleSuperFeedbackAttachment)))
	mux.HandleFunc("PATCH /api/super-admin/feedback/{id}/status", a.auth(a.requireSuper(a.handleSuperUpdateFeedbackStatus)))
	mux.HandleFunc("POST /api/super-admin/feedback/{id}/replies", a.auth(a.requireSuper(a.handleSuperReplyFeedback)))
	mux.HandleFunc("GET /api/super-admin/bot-management", a.auth(a.requireBotAdmin(a.handleBotManagement)))
	mux.HandleFunc("POST /api/super-admin/bot-robots", a.auth(a.requireBotAdmin(a.handleBotRobot)))
	mux.HandleFunc("DELETE /api/super-admin/bot-robots/{id}", a.auth(a.requireBotAdmin(a.handleBotRobotDelete)))
	mux.HandleFunc("DELETE /api/super-admin/bot-robots/{id}/failed-notifications", a.auth(a.requireBotAdmin(a.handleBotNotificationFailuresDelete)))
	mux.HandleFunc("PUT /api/super-admin/bot-bindings", a.auth(a.requireBotAdmin(a.handleBotBinding)))
}

func withCommonHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type statusResponseWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *statusResponseWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusResponseWriter) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(data)
	w.bytes += n
	return n, err
}

func (w *statusResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *statusResponseWriter) statusCode() int {
	if w.status == 0 {
		return http.StatusOK
	}
	return w.status
}

func withRequestLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logID := strings.TrimSpace(r.Header.Get(logctx.Header))
		if !logctx.Valid(logID) {
			var err error
			logID, err = logctx.New()
			if err != nil {
				slog.ErrorContext(r.Context(), "log ID generation failed", "error", err)
				writeError(w, http.StatusInternalServerError, "internal_server_error")
				return
			}
		}
		w.Header().Set(logctx.Header, logID)
		r = r.WithContext(logctx.WithLogID(r.Context(), logID))

		start := time.Now()
		recorder := &statusResponseWriter{ResponseWriter: w}
		var panicValue any
		defer func() {
			if recovered := recover(); recovered != nil {
				panicValue = recovered
				if recorder.status == 0 {
					writeError(recorder, http.StatusInternalServerError, "internal_server_error")
				}
			}
			logHTTPRequest(r, recorder, time.Since(start), panicValue)
		}()
		next.ServeHTTP(recorder, r)
	})
}

func logHTTPRequest(r *http.Request, w *statusResponseWriter, duration time.Duration, panicValue any) {
	status := w.statusCode()
	if panicValue != nil {
		status = http.StatusInternalServerError
	}
	attrs := []any{
		"method", r.Method,
		"path", r.URL.Path,
		"route", requestPattern(r),
		"status", status,
		"bytes", w.bytes,
		"duration_ms", duration.Milliseconds(),
		"client_ip", clientIP(r),
	}
	if errorCode := w.Header().Get("X-AGP-Error-Code"); errorCode != "" {
		attrs = append(attrs, "error_code", errorCode)
	}
	if panicValue != nil {
		attrs = append(attrs, "panic", panicValue, "stack", string(debug.Stack()))
		slog.ErrorContext(r.Context(), "http request panic", attrs...)
		return
	}
	if status >= http.StatusInternalServerError {
		slog.ErrorContext(r.Context(), "http request failed", attrs...)
		return
	}
	if status >= http.StatusBadRequest {
		slog.WarnContext(r.Context(), "http request rejected", attrs...)
	}
}

func logUserOperation(r *http.Request, w http.ResponseWriter, user currentUser) {
	switch r.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return
	}
	status := http.StatusOK
	if recorder, ok := w.(*statusResponseWriter); ok {
		status = recorder.statusCode()
	}
	if status >= http.StatusBadRequest {
		return
	}
	action := requestPattern(r)
	if !strings.HasPrefix(action, r.Method+" ") {
		action = r.Method + " " + action
	}
	slog.InfoContext(
		r.Context(),
		"user operation completed",
		"actor_user_id", user.ID,
		"actor_username", user.Username,
		"actor_display_name", user.DisplayName,
		"group_id", user.CurrentGroupID,
		"action", action,
		"status", status,
		"client_ip", clientIP(r),
	)
}

func requestPattern(r *http.Request) string {
	if r.Pattern != "" {
		return r.Pattern
	}
	return r.URL.Path
}

func (a *app) runMigrations() error {
	entries, err := os.ReadDir(a.migrationsDir)
	if err != nil {
		return err
	}
	ctx := context.Background()
	conn, err := a.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(a.migrationsDir, entry.Name()))
		if err != nil {
			return err
		}
		for _, stmt := range splitSQL(string(data)) {
			if _, err := conn.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("%s: %w", entry.Name(), err)
			}
		}
	}
	return nil
}

func splitSQL(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ";") {
		stmt := strings.TrimSpace(part)
		if stmt != "" {
			out = append(out, stmt)
		}
	}
	return out
}

func (a *app) ensureFuturePartitions(now time.Time, quartersAhead int) error {
	for i := 0; i <= quartersAhead; i++ {
		start := quarterStart(now).AddDate(0, i*3, 0)
		name := fmt.Sprintf("p%dq%d", start.Year(), int(start.Month()-1)/3+1)
		lessThan := start.AddDate(0, 3, 0).Format("2006-01-02")
		var exists int
		err := a.db.QueryRow(`
			SELECT COUNT(*) FROM information_schema.PARTITIONS
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'checkin_records' AND PARTITION_NAME = ?`, name).Scan(&exists)
		if err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		// #nosec G201 -- partition name and boundary are derived exclusively from time.Time above.
		stmt := fmt.Sprintf("ALTER TABLE checkin_records REORGANIZE PARTITION pmax INTO (PARTITION %s VALUES LESS THAN ('%s'), PARTITION pmax VALUES LESS THAN (MAXVALUE))", name, lessThan)
		if _, err := a.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func quarterStart(t time.Time) time.Time {
	month := time.Month((int(t.Month())-1)/3*3 + 1)
	return time.Date(t.Year(), month, 1, 0, 0, 0, 0, t.Location())
}

func (a *app) bootstrapSuperAdmin(cfg config) error {
	hash, err := hashPassword(cfg.BootstrapPassword)
	if err != nil {
		return err
	}
	return a.users.EnsureBootstrapSuperAdmin(context.Background(), cfg.BootstrapUsername, cfg.BootstrapDisplayName, hash, time.Now().UTC())
}

const defaultJSONBodyLimit = int64(1 << 20)
const backupJSONBodyLimit = int64(64 << 20)

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return readJSONWithLimit(w, r, v, defaultJSONBodyLimit)
}

func readJSONWithLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	defer r.Body.Close()
	body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json")
		return false
	}
	if int64(len(body)) > limit {
		writeError(w, http.StatusRequestEntityTooLarge, "request_too_large")
		return false
	}
	if err := json.Unmarshal(body, v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("X-AGP-Error-Code", code)
	writeJSON(w, status, map[string]any{"error": code})
}

func nullableUint64Value(v uint64) any {
	if v == 0 {
		return nil
	}
	return v
}

func queryDate(r *http.Request, key string, fallback time.Time) string {
	v := r.URL.Query().Get(key)
	if _, err := time.Parse("2006-01-02", v); err == nil {
		return v
	}
	return fallback.Format("2006-01-02")
}

func queryInt(r *http.Request, key string, fallback int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil {
		return fallback
	}
	return v
}

func clampInt(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func containsGroup(groups []group, id uint64) bool {
	for _, g := range groups {
		if g.ID == id {
			return true
		}
	}
	return false
}

func hasRole(roles []string, role string) bool {
	for _, r := range roles {
		if r == role {
			return true
		}
	}
	return false
}

func clientIP(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); v != "" {
		parts := strings.Split(v, ",")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func randomPassword(n int) string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "Agp" + strconv.FormatInt(time.Now().Unix()%100000, 10)
	}
	for i := range buf {
		buf[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	return string(buf)
}
