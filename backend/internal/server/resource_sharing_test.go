package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	assetdomain "agp/backend/internal/asset"
	auditdomain "agp/backend/internal/audit"
	learningdomain "agp/backend/internal/learning"
	notificationdomain "agp/backend/internal/notification"
)

type renameAssetRepository struct {
	item             assetdomain.Asset
	renamedTitle     string
	changedCategory  string
	batchCategoryIDs []uint64
	batchCategory    string
}

func (r *renameAssetRepository) FindByID(context.Context, uint64, uint64) (*assetdomain.Asset, error) {
	item := r.item
	item.Title = r.renamedTitle
	if r.changedCategory != "" {
		item.Category = r.changedCategory
	}
	return &item, nil
}

func (*renameAssetRepository) List(context.Context, uint64, int) ([]assetdomain.Asset, error) {
	return nil, errors.New("not implemented")
}

func (*renameAssetRepository) Create(context.Context, *assetdomain.Asset, uint64) (uint64, error) {
	return 0, errors.New("not implemented")
}

func (*renameAssetRepository) Delete(context.Context, uint64, uint64) error {
	return errors.New("not implemented")
}

func (r *renameAssetRepository) Rename(_ context.Context, _, _ uint64, title string, _ time.Time) error {
	r.renamedTitle = title
	return nil
}

func (r *renameAssetRepository) ChangeCategory(_ context.Context, _, _ uint64, category string, _ time.Time) error {
	r.changedCategory = category
	return nil
}

func (r *renameAssetRepository) BatchChangeCategory(_ context.Context, _ uint64, input assetdomain.BatchCategoryInput, _ time.Time) (*assetdomain.BatchCategoryResult, error) {
	r.batchCategoryIDs = append([]uint64(nil), input.AssetIDs...)
	r.batchCategory = input.Category
	return &assetdomain.BatchCategoryResult{
		AssetIDs: input.AssetIDs,
		Category: input.Category,
		Count:    len(input.AssetIDs),
	}, nil
}

type renameNotifier struct {
	enqueues int
	wakes    int
}

func (n *renameNotifier) Enqueue(notificationdomain.Event) error {
	n.enqueues++
	return nil
}

func (n *renameNotifier) WakeInitial(uint64, time.Time) error {
	n.wakes++
	return nil
}

func TestRenameAssetInvalidatesTodayContentWithoutSendingNotification(t *testing.T) {
	t.Parallel()

	location := time.FixedZone("CST", 8*60*60)
	now := time.Date(2026, 9, 25, 12, 0, 0, 0, location)
	cache := newTodayContentCache(4, 1<<20, location)
	for _, groupID := range []uint64{1, 2} {
		_, _, _ = cache.GetOrLoad(context.Background(), groupID, "2026-09-25", now, func(context.Context) (learningdomain.TodayContent, error) {
			return testTodayContent("2026-09-25", "旧名称"), nil
		})
	}

	repo := &renameAssetRepository{item: assetdomain.Asset{ID: 12, GroupID: 1, Title: "旧名称"}}
	notifier := &renameNotifier{}
	a := &app{
		assets:        assetdomain.NewService(repo, nil, ""),
		audits:        auditdomain.NewService(notificationAuditRepository{}),
		notifications: notifier,
		todayCache:    cache,
	}
	request := httptest.NewRequest(http.MethodPut, "/api/admin/assets/12/title", strings.NewReader(`{"title":"新名称"}`))
	request.SetPathValue("id", "12")
	request = request.WithContext(context.WithValue(request.Context(), currentUserKey, currentUser{
		ID:             7,
		CurrentGroupID: 1,
	}))
	response := httptest.NewRecorder()

	a.handleRenameAsset(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	if metrics := cache.Metrics(); metrics.Entries != 0 {
		t.Fatalf("today cache entries = %d, want 0", metrics.Entries)
	}
	if notifier.enqueues != 0 || notifier.wakes != 0 {
		t.Fatalf("notification calls = enqueues %d, wakes %d; want none", notifier.enqueues, notifier.wakes)
	}
}

func TestWriteAssetErrorMapsReferencedResourceToConflict(t *testing.T) {
	t.Parallel()
	response := httptest.NewRecorder()

	(&app{}).writeAssetError(response, assetdomain.ErrAssetInUse)

	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "asset_in_use") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body)
	}
}

func TestChangeAssetCategoryInvalidatesTodayContentWithoutSendingNotification(t *testing.T) {
	t.Parallel()

	location := time.FixedZone("CST", 8*60*60)
	now := time.Date(2026, 9, 25, 12, 0, 0, 0, location)
	cache := newTodayContentCache(4, 1<<20, location)
	_, _, _ = cache.GetOrLoad(context.Background(), 1, "2026-09-25", now, func(context.Context) (learningdomain.TodayContent, error) {
		return testTodayContent("2026-09-25", "课程"), nil
	})

	repo := &renameAssetRepository{item: assetdomain.Asset{
		ID: 12, GroupID: 1, Category: "markdown", Title: "课程", OriginalName: "课程.pdf",
	}}
	notifier := &renameNotifier{}
	a := &app{
		assets:        assetdomain.NewService(repo, nil, ""),
		audits:        auditdomain.NewService(notificationAuditRepository{}),
		notifications: notifier,
		todayCache:    cache,
	}
	request := httptest.NewRequest(http.MethodPut, "/api/admin/assets/12/category", strings.NewReader(`{"category":"handout"}`))
	request.SetPathValue("id", "12")
	request = request.WithContext(context.WithValue(request.Context(), currentUserKey, currentUser{
		ID:             7,
		CurrentGroupID: 1,
	}))
	response := httptest.NewRecorder()

	a.handleChangeAssetCategory(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	if repo.changedCategory != "handout" {
		t.Fatalf("changed category = %q, want handout", repo.changedCategory)
	}
	if metrics := cache.Metrics(); metrics.Entries != 0 {
		t.Fatalf("today cache entries = %d, want 0", metrics.Entries)
	}
	if notifier.enqueues != 0 || notifier.wakes != 0 {
		t.Fatalf("notification calls = enqueues %d, wakes %d; want none", notifier.enqueues, notifier.wakes)
	}
}

func TestBatchChangeAssetCategoryInvalidatesTodayContentWithoutSendingNotification(t *testing.T) {
	t.Parallel()

	location := time.FixedZone("CST", 8*60*60)
	now := time.Date(2026, 9, 25, 12, 0, 0, 0, location)
	cache := newTodayContentCache(4, 1<<20, location)
	_, _, _ = cache.GetOrLoad(context.Background(), 1, "2026-09-25", now, func(context.Context) (learningdomain.TodayContent, error) {
		return testTodayContent("2026-09-25", "课程"), nil
	})

	repo := &renameAssetRepository{item: assetdomain.Asset{
		ID: 12, GroupID: 1, Category: "book", Title: "课程", OriginalName: "课程.pdf",
	}}
	notifier := &renameNotifier{}
	a := &app{
		assets:        assetdomain.NewService(repo, nil, ""),
		audits:        auditdomain.NewService(notificationAuditRepository{}),
		notifications: notifier,
		todayCache:    cache,
	}
	request := httptest.NewRequest(http.MethodPut, "/api/admin/resource-batch/category", strings.NewReader(`{"asset_ids":[12,13,12],"category":"handout"}`))
	request = request.WithContext(context.WithValue(request.Context(), currentUserKey, currentUser{
		ID:             7,
		CurrentGroupID: 1,
	}))
	response := httptest.NewRecorder()

	a.handleBatchAssetCategory(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	if len(repo.batchCategoryIDs) != 2 || repo.batchCategoryIDs[0] != 12 || repo.batchCategoryIDs[1] != 13 ||
		repo.batchCategory != "handout" {
		t.Fatalf("batch update = ids %v category %q", repo.batchCategoryIDs, repo.batchCategory)
	}
	if metrics := cache.Metrics(); metrics.Entries != 0 {
		t.Fatalf("today cache entries = %d, want 0", metrics.Entries)
	}
	if notifier.enqueues != 0 || notifier.wakes != 0 {
		t.Fatalf("notification calls = enqueues %d, wakes %d; want none", notifier.enqueues, notifier.wakes)
	}
}

type governanceReadRepository struct {
	renameAssetRepository
	lastHistoryGroupID uint64
	lastHistoryFilter  assetdomain.ImportHistoryFilter
	historyEvents      []assetdomain.ImportEvent
	lastGraphGroupID   uint64
	lastGraphSuper     bool
	lastGraphFilter    assetdomain.DependencyFilter
	graphResult        *assetdomain.DependencyGraph
}

func (*governanceReadRepository) GroupCode(context.Context, uint64) (string, error) {
	return "cq", nil
}
func (*governanceReadRepository) FindDownloadTarget(context.Context, uint64, uint64) (*assetdomain.Asset, error) {
	return nil, errors.New("not implemented")
}
func (*governanceReadRepository) ShareSettings(context.Context, uint64, uint64) (*assetdomain.SharingSettings, error) {
	return nil, errors.New("not implemented")
}
func (*governanceReadRepository) SaveShareSettings(context.Context, uint64, uint64, uint64, assetdomain.ShareInput, time.Time) error {
	return errors.New("not implemented")
}
func (*governanceReadRepository) SharedResources(context.Context, uint64, assetdomain.SharedFilter) ([]assetdomain.SharedResource, error) {
	return nil, errors.New("not implemented")
}
func (*governanceReadRepository) ImportPreview(context.Context, uint64, uint64) (*assetdomain.ImportPreview, error) {
	return nil, errors.New("not implemented")
}
func (*governanceReadRepository) Import(context.Context, uint64, uint64, assetdomain.ImportInput, time.Time) (*assetdomain.Asset, error) {
	return nil, errors.New("not implemented")
}
func (r *governanceReadRepository) ImportHistory(_ context.Context, groupID uint64, filter assetdomain.ImportHistoryFilter) ([]assetdomain.ImportEvent, error) {
	r.lastHistoryGroupID = groupID
	r.lastHistoryFilter = filter
	return r.historyEvents, nil
}
func (*governanceReadRepository) RemoveImport(context.Context, uint64, uint64, uint64, time.Time) error {
	return errors.New("not implemented")
}
func (r *governanceReadRepository) DependencyGraph(_ context.Context, groupID uint64, isSuperAdmin bool, filter assetdomain.DependencyFilter) (*assetdomain.DependencyGraph, error) {
	r.lastGraphGroupID = groupID
	r.lastGraphSuper = isSuperAdmin
	r.lastGraphFilter = filter
	return r.graphResult, nil
}
func (*governanceReadRepository) BatchSaveShareSettings(context.Context, uint64, uint64, assetdomain.BatchShareInput, time.Time) (*assetdomain.BatchShareResult, error) {
	return nil, errors.New("not implemented")
}
func (*governanceReadRepository) BatchDelete(context.Context, uint64, uint64, assetdomain.BatchDeleteInput, time.Time) (*assetdomain.BatchDeleteResult, error) {
	return nil, errors.New("not implemented")
}
func (*governanceReadRepository) BatchImport(context.Context, uint64, uint64, assetdomain.BatchImportInput, time.Time) (*assetdomain.BatchImportResult, error) {
	return nil, errors.New("not implemented")
}

func TestHandleResourceImportHistoryParsesSearchAndReturnsEnrichedEvents(t *testing.T) {
	t.Parallel()

	createdAt := time.Date(2026, 12, 15, 14, 20, 42, 0, time.UTC)
	repo := &governanceReadRepository{
		historyEvents: []assetdomain.ImportEvent{
			{
				ID:                   515,
				TargetGroupID:        12,
				TargetGroupName:      "CQ_真理1",
				ImportedAssetID:      1438,
				ImportedAssetTitle:   "M3-0G101_谦卑内在生活",
				ImportedOriginalName: "M3-0G101_谦卑内在生活.pdf",
				ImportedCategory:     "passage",
				SourceAssetID:        1426,
				SourceGroupID:        19,
				SourceGroupName:      "CQ_生命3",
				SourceAssetTitle:     "M3-0G101_谦卑内在生活",
				SourceOriginalName:   "M3-0G101_谦卑内在生活.pdf",
				SourceCategory:       "passage",
				EventType:            "imported",
				ActorUserID:          99,
				ActorName:            "合聪",
				CreatedAt:            createdAt,
			},
		},
	}
	a := &app{assets: assetdomain.NewService(repo, nil, "")}

	req := httptest.NewRequest(http.MethodGet, "/api/admin/resource-import-history?limit=250&q=%E8%B0%A6%E5%8D%91", nil)
	req = req.WithContext(context.WithValue(req.Context(), currentUserKey, currentUser{ID: 99, CurrentGroupID: 12}))
	res := httptest.NewRecorder()
	a.handleResourceImportHistory(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", res.Code, res.Body.String())
	}
	if repo.lastHistoryGroupID != 12 || repo.lastHistoryFilter.Limit != 250 || repo.lastHistoryFilter.Keyword != "谦卑" {
		t.Fatalf("history args = group %d filter %+v", repo.lastHistoryGroupID, repo.lastHistoryFilter)
	}
	var payload struct {
		Events []assetdomain.ImportEvent `json:"events"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(payload.Events) != 1 || payload.Events[0].ImportedAssetTitle != "M3-0G101_谦卑内在生活" || payload.Events[0].SourceGroupName != "CQ_生命3" || payload.Events[0].ActorName != "合聪" {
		t.Fatalf("unexpected events payload: %+v", payload.Events)
	}

	fallbackReq := httptest.NewRequest(http.MethodGet, "/api/admin/resource-import-history?keyword=1426", nil)
	fallbackReq = fallbackReq.WithContext(context.WithValue(fallbackReq.Context(), currentUserKey, currentUser{ID: 99, CurrentGroupID: 12}))
	fallbackRes := httptest.NewRecorder()
	a.handleResourceImportHistory(fallbackRes, fallbackReq)
	if fallbackRes.Code != http.StatusOK || repo.lastHistoryFilter.Keyword != "1426" {
		t.Fatalf("fallback keyword status=%d filter=%+v", fallbackRes.Code, repo.lastHistoryFilter)
	}
}

func TestHandleResourceDependencyGraphReturnsScopeAndEdgeDetails(t *testing.T) {
	t.Parallel()

	repo := &governanceReadRepository{
		graphResult: &assetdomain.DependencyGraph{
			ScopeGroupID:   19,
			ScopeGroupName: "CQ_生命3",
			Nodes: []assetdomain.DependencyNode{
				{ID: "group:12", Kind: "group", Label: "CQ_真理1", GroupID: 12},
				{ID: "group:19", Kind: "group", Label: "CQ_生命3", GroupID: 19},
			},
			Edges: []assetdomain.DependencyEdge{
				{
					ID:                 "dependency:515",
					Source:             "asset:1426",
					Target:             "asset:1438",
					SourceGroupID:      19,
					SourceGroupName:    "CQ_生命3",
					TargetGroupID:      12,
					TargetGroupName:    "CQ_真理1",
					SourceAssetID:      1426,
					SourceAssetTitle:   "M3-0G101_谦卑内在生活",
					SourceOriginalName: "M3-0G101_谦卑内在生活.pdf",
					TargetAssetID:      1438,
					TargetAssetTitle:   "M3-0G101_谦卑内在生活",
					TargetOriginalName: "M3-0G101_谦卑内在生活.pdf",
					Category:           "passage",
					Strength:           1,
					Status:             "active",
				},
			},
			Metrics: assetdomain.DependencyMetrics{Imports: 1, Dependents: 1, MaxDepth: 1},
		},
	}
	a := &app{assets: assetdomain.NewService(repo, nil, "")}

	req := httptest.NewRequest(http.MethodGet, "/api/admin/resource-dependencies/graph?group_id=19&type=passage&strength=weak&depth=3", nil)
	req = req.WithContext(context.WithValue(req.Context(), currentUserKey, currentUser{ID: 1, CurrentGroupID: 12, IsSuperAdmin: true}))
	res := httptest.NewRecorder()
	a.handleResourceDependencyGraph(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", res.Code, res.Body.String())
	}
	if repo.lastGraphGroupID != 12 || !repo.lastGraphSuper || repo.lastGraphFilter.GroupID != 19 || repo.lastGraphFilter.Category != "passage" {
		t.Fatalf("graph args = group %d super %v filter %+v", repo.lastGraphGroupID, repo.lastGraphSuper, repo.lastGraphFilter)
	}
	var payload assetdomain.DependencyGraph
	if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode graph: %v", err)
	}
	if payload.ScopeGroupID != 19 || payload.ScopeGroupName != "CQ_生命3" || len(payload.Edges) != 1 || payload.Edges[0].SourceGroupName != "CQ_生命3" || payload.Edges[0].TargetAssetTitle != "M3-0G101_谦卑内在生活" {
		t.Fatalf("unexpected graph payload: %+v", payload)
	}
}
