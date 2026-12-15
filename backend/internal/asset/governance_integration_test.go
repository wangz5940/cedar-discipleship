//go:build integration

package asset

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"agp/backend/internal/learning"
	"agp/backend/internal/testdb"
)

func TestDeleteOwnedResourceRejectsActiveTaskReference(t *testing.T) {
	db := testdb.Open(t)
	testdb.Exec(t, db, `INSERT INTO study_groups(id,code,name,created_at,updated_at)
		VALUES (1,'owner','Owner',NOW(),NOW());
		INSERT INTO study_weeks(id,group_id,start_date,end_date,created_at,updated_at)
		VALUES (1,1,'2026-09-21','2026-09-27',NOW(),NOW());
		INSERT INTO study_tasks(id,group_id,week_id,task_type,title,created_at,updated_at)
		VALUES (1,1,1,'weekly_book','Book',NOW(),NOW());
		INSERT INTO assets(id,group_id,category,title,original_name,storage_path,created_by,created_at,updated_at)
		VALUES
		  (1,1,'book','Book','book.pdf','team-owner-resources/objects/00000000000000000000000000000001/book.pdf',1,NOW(),NOW()),
		  (2,1,'book','Unused','unused.pdf','team-owner-resources/objects/00000000000000000000000000000002/unused.pdf',1,NOW(),NOW());
		INSERT INTO asset_bindings(asset_id,group_id,resource_key,asset_kind,created_at,updated_at)
		VALUES
		  (1,1,'00000000000000000000000000000001','owned',NOW(),NOW()),
		  (2,1,'00000000000000000000000000000002','owned',NOW(),NOW());
		INSERT INTO task_assets(group_id,task_id,asset_id,usage_type,created_at)
		VALUES (1,1,1,'book',NOW())`)

	repo := NewMySQLRepository(db)
	if _, err := repo.BatchDelete(t.Context(), 1, 1, BatchDeleteInput{AssetIDs: []uint64{2, 1}}, time.Now()); !errors.Is(err, ErrAssetInUse) {
		t.Fatalf("batch delete error = %v, want %v", err, ErrAssetInUse)
	}
	assertTaskResourceDownloadable(t, db, repo, 1, 1, 1)
	if _, err := repo.FindDownloadTarget(t.Context(), 1, 2); err != nil {
		t.Fatalf("earlier unreferenced deletion was not rolled back: %v", err)
	}
}

func TestRemoveImportedResourceRejectsActiveTaskReference(t *testing.T) {
	db := testdb.Open(t)
	testdb.Exec(t, db, `INSERT INTO study_groups(id,code,name,created_at,updated_at)
		VALUES (1,'owner','Owner',NOW(),NOW()),(2,'consumer','Consumer',NOW(),NOW());
		INSERT INTO study_weeks(id,group_id,start_date,end_date,created_at,updated_at)
		VALUES (2,2,'2026-09-21','2026-09-27',NOW(),NOW());
		INSERT INTO study_tasks(id,group_id,week_id,task_type,title,created_at,updated_at)
		VALUES (2,2,2,'weekly_book','Book',NOW(),NOW());
		INSERT INTO assets(id,group_id,category,title,original_name,storage_path,created_by,created_at,updated_at)
		VALUES
		  (1,1,'book','Book','book.pdf','team-owner-resources/objects/00000000000000000000000000000001/book.pdf',1,NOW(),NOW()),
		  (2,2,'book','Book','book.pdf','team-owner-resources/objects/00000000000000000000000000000001/book.pdf',1,NOW(),NOW());
		INSERT INTO asset_bindings(asset_id,group_id,resource_key,asset_kind,source_asset_id,imported_at,created_at,updated_at)
		VALUES
		  (1,1,'00000000000000000000000000000001','owned',NULL,NULL,NOW(),NOW()),
		  (2,2,'00000000000000000000000000000002','imported',1,NOW(),NOW(),NOW());
		INSERT INTO asset_share_grants(asset_id,owner_group_id,consumer_group_id,permission,status,created_by,created_at)
		VALUES (1,1,2,'import','active',1,NOW());
		INSERT INTO asset_dependencies(consumer_group_id,consumer_asset_id,provider_group_id,provider_asset_id,dependency_type,status,created_at,updated_at)
		VALUES (2,2,1,1,'import','active',NOW(),NOW());
		INSERT INTO task_assets(group_id,task_id,asset_id,usage_type,created_at)
		VALUES (2,2,2,'book',NOW())`)

	repo := NewMySQLRepository(db)
	if err := repo.RemoveImport(t.Context(), 2, 2, 1, time.Now()); !errors.Is(err, ErrAssetInUse) {
		t.Fatalf("remove import error = %v, want %v", err, ErrAssetInUse)
	}
	assertTaskResourceDownloadable(t, db, repo, 2, 2, 2)
}

func TestDeleteWaitsForConcurrentTaskReference(t *testing.T) {
	db := testdb.Open(t)
	testdb.Exec(t, db, `INSERT INTO study_groups(id,code,name,created_at,updated_at)
		VALUES (1,'owner','Owner',NOW(),NOW());
		INSERT INTO study_weeks(id,group_id,start_date,end_date,created_at,updated_at)
		VALUES (1,1,'2026-09-21','2026-09-27',NOW(),NOW());
		INSERT INTO study_tasks(id,group_id,week_id,task_type,title,created_at,updated_at)
		VALUES (1,1,1,'weekly_book','Book',NOW(),NOW());
		INSERT INTO assets(id,group_id,category,title,original_name,storage_path,created_by,created_at,updated_at)
		VALUES (1,1,'book','Book','book.pdf','team-owner-resources/objects/00000000000000000000000000000001/book.pdf',1,NOW(),NOW());
		INSERT INTO asset_bindings(asset_id,group_id,resource_key,asset_kind,created_at,updated_at)
		VALUES (1,1,'00000000000000000000000000000001','owned',NOW(),NOW())`)

	linkTx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var assetID uint64
	if err := linkTx.QueryRowContext(t.Context(), `SELECT asset_id FROM asset_bindings
		WHERE asset_id=1 AND group_id=1 AND deleted_at IS NULL FOR SHARE`).Scan(&assetID); err != nil {
		t.Fatal(err)
	}
	errCh := make(chan error, 1)
	repo := NewMySQLRepository(db)
	go func() {
		_, err := repo.BatchDelete(context.Background(), 1, 1, BatchDeleteInput{AssetIDs: []uint64{1}}, time.Now())
		errCh <- err
	}()
	testdb.WaitForLockWait(t, db)
	if _, err := linkTx.ExecContext(t.Context(), `INSERT INTO task_assets
		(group_id,task_id,asset_id,usage_type,created_at) VALUES (1,1,1,'book',NOW())`); err != nil {
		t.Fatal(err)
	}
	if err := linkTx.Commit(); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-errCh:
		if !errors.Is(err, ErrAssetInUse) {
			t.Fatalf("concurrent delete error = %v, want %v", err, ErrAssetInUse)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("concurrent delete did not finish")
	}
	assertTaskResourceDownloadable(t, db, repo, 1, 1, 1)
}

func assertTaskResourceDownloadable(
	t *testing.T,
	db *sql.DB,
	repo *MySQLRepository,
	groupID, weekID, assetID uint64,
) {
	t.Helper()
	if _, err := repo.FindDownloadTarget(t.Context(), groupID, assetID); err != nil {
		t.Fatalf("task resource is no longer downloadable: %v", err)
	}
	tasks, err := learning.NewMySQLRepository(db).ListTasks(t.Context(), groupID, weekID)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || len(tasks[0].Assets) != 1 || tasks[0].Assets[0].ID != assetID {
		t.Fatalf("task resource changed after rejected removal: %+v", tasks)
	}
}

func TestImportHistoryEnrichesMetadataAndFiltersByKeyword(t *testing.T) {
	db := testdb.Open(t)
	testdb.Exec(t, db, `INSERT INTO study_groups(id,code,name,created_at,updated_at)
		VALUES (1,'source','CQ_生命3',NOW(),NOW()),(2,'target','CQ_真理1',NOW(),NOW());
		INSERT INTO users(id,username,display_name,name_pinyin,created_at,updated_at)
		VALUES (7,'hecong','合聪','hecong',NOW(),NOW());
		INSERT INTO assets(id,group_id,category,title,original_name,storage_path,created_by,created_at,updated_at)
		VALUES
		  (10,1,'book','M3-0G101_谦卑内在生活','M3-0G101_谦卑内在生活.pdf','team-source-resources/objects/00000000000000000000000000000010/book.pdf',7,NOW(),NOW()),
		  (11,2,'book','谦卑内在生活（本组名）','M3-0G101_谦卑内在生活.pdf','team-source-resources/objects/00000000000000000000000000000010/book.pdf',7,NOW(),NOW()),
		  (12,1,'handout','100%_罗马书讲义','romans_100%.pdf','team-source-resources/objects/00000000000000000000000000000012/romans.pdf',7,NOW(),NOW()),
		  (13,2,'handout','100%_罗马书讲义','romans_100%.pdf','team-source-resources/objects/00000000000000000000000000000012/romans.pdf',7,NOW(),NOW());
		INSERT INTO asset_import_events(id,target_group_id,imported_asset_id,source_asset_id,event_type,actor_user_id,created_at)
		VALUES
		  (1,2,11,10,'imported',7,NOW()),
		  (2,2,13,12,'removed',7,NOW())`)

	repo := NewMySQLRepository(db)
	all, err := repo.ImportHistory(t.Context(), 2, ImportHistoryFilter{})
	if err != nil {
		t.Fatalf("ImportHistory all: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("all len = %d, want 2", len(all))
	}
	if all[1].ImportedAssetTitle != "谦卑内在生活（本组名）" || all[1].SourceAssetTitle != "M3-0G101_谦卑内在生活" || all[1].SourceGroupName != "CQ_生命3" || all[1].ActorName != "合聪" {
		t.Fatalf("enriched event mismatch: %+v", all[1])
	}

	byTitle, err := repo.ImportHistory(t.Context(), 2, ImportHistoryFilter{Keyword: "谦卑"})
	if err != nil || len(byTitle) != 1 || byTitle[0].ID != 1 {
		t.Fatalf("filter by title: err=%v events=%+v", err, byTitle)
	}
	byID, err := repo.ImportHistory(t.Context(), 2, ImportHistoryFilter{Keyword: "#10"})
	if err != nil || len(byID) != 1 || byID[0].ID != 1 {
		t.Fatalf("filter by source id: err=%v events=%+v", err, byID)
	}
	byPercent, err := repo.ImportHistory(t.Context(), 2, ImportHistoryFilter{Keyword: "100%_"})
	if err != nil || len(byPercent) != 1 || byPercent[0].ID != 2 {
		t.Fatalf("filter by literal wildcard: err=%v events=%+v", err, byPercent)
	}
}

func TestDependencyGraphEnrichesRelationsAndFiltersOrphanNodes(t *testing.T) {
	db := testdb.Open(t)
	testdb.Exec(t, db, `INSERT INTO study_groups(id,code,name,created_at,updated_at)
		VALUES (1,'source','CQ_生命3',NOW(),NOW()),(2,'target','CQ_生命4',NOW(),NOW());
		INSERT INTO assets(id,group_id,category,title,original_name,storage_path,created_by,created_at,updated_at)
		VALUES
		  (10,1,'book','M3-0G101_谦卑内在生活','M3-0G101_谦卑内在生活.pdf','team-source-resources/objects/00000000000000000000000000000010/book.pdf',1,NOW(),NOW()),
		  (11,2,'book','谦卑内在生活 （每日灵修内容）','M3-0G101_谦卑内在生活.pdf','team-source-resources/objects/00000000000000000000000000000010/book.pdf',1,NOW(),NOW());
		INSERT INTO asset_bindings(asset_id,group_id,resource_key,asset_kind,source_asset_id,imported_at,created_at,updated_at)
		VALUES
		  (10,1,'00000000000000000000000000000010','owned',NULL,NULL,NOW(),NOW()),
		  (11,2,'00000000000000000000000000000011','imported',10,NOW(),NOW(),NOW());
		INSERT INTO asset_share_grants(asset_id,owner_group_id,consumer_group_id,permission,status,created_by,created_at)
		VALUES (10,1,NULL,'import','active',1,NOW());
		INSERT INTO asset_dependencies(id,consumer_group_id,consumer_asset_id,provider_group_id,provider_asset_id,dependency_type,status,created_at,updated_at)
		VALUES (5,2,11,1,10,'import','active',NOW(),NOW())`)

	repo := NewMySQLRepository(db)
	graph, err := repo.DependencyGraph(t.Context(), 2, false, DependencyFilter{Strength: "all"})
	if err != nil {
		t.Fatalf("DependencyGraph: %v", err)
	}
	if graph.ScopeGroupID != 2 || graph.ScopeGroupName != "CQ_生命4" {
		t.Fatalf("scope mismatch: %+v", graph)
	}
	if len(graph.Edges) != 1 {
		t.Fatalf("edges len = %d, want 1", len(graph.Edges))
	}
	edge := graph.Edges[0]
	if edge.SourceGroupName != "CQ_生命3" || edge.TargetGroupName != "CQ_生命4" ||
		edge.SourceAssetID != 10 || edge.SourceAssetTitle != "M3-0G101_谦卑内在生活" ||
		edge.TargetAssetID != 11 || edge.TargetAssetTitle != "谦卑内在生活 （每日灵修内容）" ||
		edge.Category != "book" || edge.Status != "active" {
		t.Fatalf("unexpected enriched edge: %+v", edge)
	}

	strongGraph, err := repo.DependencyGraph(t.Context(), 2, false, DependencyFilter{Strength: "strong"})
	if err != nil {
		t.Fatalf("DependencyGraph strong: %v", err)
	}
	if len(strongGraph.Edges) != 0 || len(strongGraph.Nodes) != 0 || strongGraph.Metrics.Imports != 0 {
		t.Fatalf("expected pruned graph for unmatched strength filter, got %+v", strongGraph)
	}
}
