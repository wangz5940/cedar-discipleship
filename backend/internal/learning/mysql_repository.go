package learning

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

type MySQLRepository struct {
	db *sql.DB
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func NewMySQLRepository(db *sql.DB) *MySQLRepository {
	return &MySQLRepository{db: db}
}

func (r *MySQLRepository) CurrentWeek(ctx context.Context, groupID uint64, date string) (*Week, error) {
	var week Week
	var start, end time.Time
	var recite sql.NullString
	err := r.db.QueryRowContext(ctx, `SELECT id,start_date,end_date,title,verse_ref,recite_text,book_enabled,video_enabled,verse_enabled,outline_enabled
		FROM study_weeks WHERE group_id=? AND start_date <= ? AND end_date >= ? ORDER BY start_date DESC LIMIT 1`, groupID, date, date).
		Scan(&week.ID, &start, &end, &week.Title, &week.VerseRef, &recite, &week.BookEnabled, &week.VideoEnabled, &week.VerseEnabled, &week.OutlineEnabled)
	if err != nil {
		return nil, err
	}
	week.GroupID = groupID
	week.StartDate = start.Format("2006-01-02")
	week.EndDate = end.Format("2006-01-02")
	week.ReciteText = recite.String
	return &week, nil
}

func (r *MySQLRepository) ListWeeks(ctx context.Context, groupID uint64) ([]Week, error) {
	return listWeeks(ctx, r.db, groupID)
}

func listWeeks(ctx context.Context, q queryer, groupID uint64) ([]Week, error) {
	rows, err := q.QueryContext(ctx, `SELECT id,start_date,end_date,title,verse_ref,recite_text,book_enabled,video_enabled,verse_enabled,outline_enabled
		FROM study_weeks WHERE group_id=? ORDER BY start_date,id`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var weeks []Week
	for rows.Next() {
		var week Week
		var start, end time.Time
		var recite sql.NullString
		if err := rows.Scan(&week.ID, &start, &end, &week.Title, &week.VerseRef, &recite, &week.BookEnabled, &week.VideoEnabled, &week.VerseEnabled, &week.OutlineEnabled); err != nil {
			return nil, err
		}
		week.GroupID = groupID
		week.StartDate = start.Format("2006-01-02")
		week.EndDate = end.Format("2006-01-02")
		week.ReciteText = recite.String
		weeks = append(weeks, week)
	}
	return weeks, rows.Err()
}

func (r *MySQLRepository) ListTasks(ctx context.Context, groupID, weekID uint64) ([]Task, error) {
	return r.ListTasksForWeeks(ctx, groupID, []uint64{weekID})
}

func (r *MySQLRepository) ListTasksForWeeks(ctx context.Context, groupID uint64, weekIDs []uint64) ([]Task, error) {
	return listTasksForWeeks(ctx, r.db, groupID, weekIDs)
}

func listTasksForWeeks(ctx context.Context, q queryer, groupID uint64, weekIDs []uint64) ([]Task, error) {
	if len(weekIDs) == 0 {
		return []Task{}, nil
	}
	args := []any{groupID}
	for _, id := range weekIDs {
		args = append(args, id)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(weekIDs)), ",")
	rows, err := q.QueryContext(ctx, `SELECT id,week_id,task_type,title,COALESCE(content,''),required,enabled
		FROM study_tasks WHERE group_id=? AND week_id IN (`+placeholders+`)
		AND enabled=1 ORDER BY week_id,sort_order,id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []Task
	for rows.Next() {
		var task Task
		if err := rows.Scan(&task.ID, &task.WeekID, &task.TaskType, &task.Title, &task.Content, &task.Required, &task.Enabled); err != nil {
			return nil, err
		}
		task.GroupID = groupID
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return tasks, nil
	}
	assets, err := weekTaskAssets(ctx, q, groupID, weekIDs)
	if err != nil {
		return nil, err
	}
	for i := range tasks {
		tasks[i].Assets = assets[tasks[i].ID]
	}
	return tasks, nil
}

func (r *MySQLRepository) ListCompletionRecords(ctx context.Context, groupID, userID uint64, from, to string) ([]TodayRecord, error) {
	userFilter := ""
	args := []any{groupID}
	if userID > 0 {
		userFilter = " AND c.user_id=?"
		args = append(args, userID)
	}
	args = append(args, from, to, from, to)
	rows, err := r.db.QueryContext(ctx, `
		SELECT c.id,c.user_id,c.task_id,c.week_id,c.logical_date,c.checkin_time,
		       c.task_type,c.part,c.detail,c.note,
		       COALESCE((
		         SELECT MIN(ta.asset_id)
		         FROM task_assets ta
		         WHERE ta.group_id=c.group_id AND ta.task_id=c.task_id
		       ),0) AS asset_id,COALESCE(checked_task.content,'')
		FROM checkin_records c
		LEFT JOIN study_tasks checked_task ON checked_task.id=c.task_id AND checked_task.group_id=c.group_id
		WHERE c.group_id=?`+userFilter+` AND c.deleted_at IS NULL
		  AND (
		    c.logical_date BETWEEN ? AND ?
		    OR (
		      c.task_type='weekly_video'
		      AND EXISTS (
		        SELECT 1
		        FROM task_assets checked_ta
		        JOIN task_assets current_ta
		          ON current_ta.group_id=checked_ta.group_id
		         AND current_ta.asset_id=checked_ta.asset_id
		        JOIN study_tasks current_task
		          ON current_task.id=current_ta.task_id
		         AND current_task.group_id=current_ta.group_id
		         AND current_task.task_type='weekly_video'
		         AND current_task.enabled=1
		        JOIN study_weeks current_week
		          ON current_week.id=current_task.week_id
		         AND current_week.group_id=current_task.group_id
		        WHERE checked_ta.group_id=c.group_id
		          AND checked_ta.task_id=c.task_id
		          AND current_week.start_date=?
		          AND current_week.end_date=?
		      )
		    )
		  )
		ORDER BY c.logical_date DESC,c.id DESC`,
		args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []TodayRecord
	for rows.Next() {
		var record TodayRecord
		var taskID, weekID sql.NullInt64
		var logicalDate, checkinTime time.Time
		var note sql.NullString
		if err := rows.Scan(
			&record.ID,
			&record.UserID,
			&taskID,
			&weekID,
			&logicalDate,
			&checkinTime,
			&record.TaskType,
			&record.Part,
			&record.Detail,
			&note,
			&record.AssetID,
			&record.ReadingContent,
		); err != nil {
			return nil, err
		}
		record.TaskID = nullableUint64Ptr(taskID)
		record.WeekID = nullableUint64Ptr(weekID)
		record.LogicalDate = logicalDate.Format("2006-01-02")
		record.CheckinTime = checkinTime.Format(time.RFC3339)
		record.Note = note.String
		records = append(records, record)
	}
	return records, rows.Err()
}

func (r *MySQLRepository) LearningConfig(ctx context.Context, groupID uint64) (map[string]any, error) {
	return learningConfig(ctx, r.db, groupID)
}

func learningConfig(ctx context.Context, q queryer, groupID uint64) (map[string]any, error) {
	var raw sql.NullString
	err := q.QueryRowContext(ctx, `SELECT settings FROM group_settings WHERE group_id=?`, groupID).Scan(&raw)
	return decodeLearningConfig(raw, err)
}

func learningConfigForUpdate(ctx context.Context, tx *sql.Tx, groupID uint64) (map[string]any, error) {
	var raw sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT settings FROM group_settings WHERE group_id=? FOR UPDATE`, groupID).Scan(&raw)
	return decodeLearningConfig(raw, err)
}

func decodeLearningConfig(raw sql.NullString, err error) (map[string]any, error) {
	if errors.Is(err, sql.ErrNoRows) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	if !raw.Valid || strings.TrimSpace(raw.String) == "" {
		return map[string]any{}, nil
	}
	var settings map[string]any
	if err := json.Unmarshal([]byte(raw.String), &settings); err != nil {
		return map[string]any{}, nil
	}
	if settings == nil {
		settings = map[string]any{}
	}
	return settings, nil
}

func BackupLearningDataTx(ctx context.Context, tx *sql.Tx, groupID uint64) (map[string]any, []WeekInput, error) {
	settings, err := learningConfig(ctx, tx, groupID)
	if err != nil {
		return nil, nil, err
	}
	weeks, err := listWeeks(ctx, tx, groupID)
	if err != nil {
		return nil, nil, err
	}
	weekIDs := make([]uint64, 0, len(weeks))
	for _, week := range weeks {
		weekIDs = append(weekIDs, week.ID)
	}
	tasks, err := listTasksForWeeks(ctx, tx, groupID, weekIDs)
	if err != nil {
		return nil, nil, err
	}
	tasksByWeek := make(map[uint64][]Task)
	for _, task := range tasks {
		tasksByWeek[task.WeekID] = append(tasksByWeek[task.WeekID], task)
	}
	inputs := make([]WeekInput, 0, len(weeks))
	for _, week := range weeks {
		taskMaps := TaskMaps(tasksByWeek[week.ID])
		readings, videos, outline := SplitWeekTaskBindings(taskMaps)
		inputs = append(inputs, WeekInput{
			ID:             week.ID,
			StartDate:      week.StartDate,
			EndDate:        week.EndDate,
			Title:          week.Title,
			VerseRef:       week.VerseRef,
			ReciteText:     week.ReciteText,
			BookEnabled:    week.BookEnabled,
			WeeklyCheckin:  hasAggregateWeeklyTask(taskMaps),
			VideoEnabled:   week.VideoEnabled,
			VerseEnabled:   week.VerseEnabled,
			VerseMode:      verseModeFromTasks(taskMaps),
			OutlineEnabled: week.OutlineEnabled,
			Readings:       readings,
			Videos:         videos,
			Outline:        outline,
		})
	}
	return settings, inputs, nil
}

func (r *MySQLRepository) SaveLearningConfig(ctx context.Context, groupID uint64, settings map[string]any) error {
	_, _, err := r.SaveLearningConfigWithSnapshots(ctx, groupID, settings)
	return err
}

func (r *MySQLRepository) SaveLearningConfigWithSnapshots(
	ctx context.Context,
	groupID uint64,
	settings map[string]any,
) (map[string]any, map[string]any, error) {
	if settings == nil {
		settings = map[string]any{}
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()

	now := nowSQL()
	if _, err := tx.ExecContext(ctx, `INSERT INTO group_settings(group_id,settings,created_at,updated_at)
		VALUES (?,JSON_OBJECT(),?,?)
		ON DUPLICATE KEY UPDATE group_id=VALUES(group_id)`, groupID, now, now); err != nil {
		return nil, nil, err
	}
	existing, err := learningConfigForUpdate(ctx, tx, groupID)
	if err != nil {
		return nil, nil, err
	}
	if _, supplied := settings["_revision"]; supplied && mapUint64(settings, "_revision") != mapUint64(existing, "_revision") {
		return nil, nil, ErrLearningConfigConflict
	}
	settings["_revision"] = mapUint64(existing, "_revision") + 1
	if err := preserveDailyScheduleHistory(existing, settings); err != nil {
		return nil, nil, err
	}
	if enabled, ok := existing["resource_download_enabled"]; ok {
		if settings == nil {
			settings = map[string]any{}
		}
		settings["resource_download_enabled"] = enabled
	} else {
		delete(settings, "resource_download_enabled")
	}
	if rule, ok := existing["active_member_rule"]; ok {
		if settings == nil {
			settings = map[string]any{}
		}
		settings["active_member_rule"] = rule
	} else {
		delete(settings, "active_member_rule")
	}
	if err := UpsertLearningConfigTx(ctx, tx, groupID, settings); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	return existing, settings, nil
}

func (r *MySQLRepository) SaveActiveMemberRule(ctx context.Context, groupID uint64, rule map[string]any) error {
	payload, err := json.Marshal(map[string]any{"active_member_rule": rule})
	if err != nil {
		return err
	}
	now := nowSQL()
	_, err = r.db.ExecContext(ctx, `INSERT INTO group_settings(group_id,settings,created_at,updated_at)
		VALUES (?,?,?,?)
		ON DUPLICATE KEY UPDATE
		  settings=JSON_SET(IF(JSON_TYPE(settings)='OBJECT',settings,JSON_OBJECT()),'$.active_member_rule',
		    JSON_EXTRACT(VALUES(settings),'$.active_member_rule')),
		  updated_at=VALUES(updated_at)`, groupID, string(payload), now, now)
	return err
}

func (r *MySQLRepository) SaveResourceDownloadEnabled(ctx context.Context, groupID uint64, enabled bool) error {
	payload, err := json.Marshal(map[string]any{"resource_download_enabled": enabled})
	if err != nil {
		return err
	}
	now := nowSQL()
	_, err = r.db.ExecContext(ctx, `INSERT INTO group_settings(group_id,settings,created_at,updated_at)
		VALUES (?,?,?,?)
		ON DUPLICATE KEY UPDATE
		  settings=JSON_SET(IF(JSON_TYPE(settings)='OBJECT',settings,JSON_OBJECT()),'$.resource_download_enabled',
		    JSON_EXTRACT(VALUES(settings),'$.resource_download_enabled')),
		  updated_at=VALUES(updated_at)`, groupID, string(payload), now, now)
	return err
}

func (r *MySQLRepository) ExistingTaskTitle(ctx context.Context, groupID, weekID uint64, taskType string) (string, error) {
	var title sql.NullString
	err := r.db.QueryRowContext(ctx, `SELECT title FROM study_tasks WHERE group_id=? AND week_id=? AND task_type=? ORDER BY sort_order,id LIMIT 1`, groupID, weekID, taskType).Scan(&title)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(title.String), nil
}

func (r *MySQLRepository) SaveWeek(
	ctx context.Context,
	groupID, weekID uint64,
	input WeekInput,
	tasks []TaskDraft,
	force bool,
	now time.Time,
) (uint64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	id := weekID
	if id == 0 {
		id, err = InsertWeekTx(ctx, tx, groupID, input, now)
		if err != nil {
			return 0, err
		}
	} else {
		var existingID uint64
		err := tx.QueryRowContext(ctx, `SELECT id FROM study_weeks WHERE id=? AND group_id=? FOR UPDATE`, id, groupID).Scan(&existingID)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrWeekNotFound
		}
		if err != nil {
			return 0, err
		}
		if !force {
			var checkinID uint64
			err = tx.QueryRowContext(ctx, `SELECT id FROM checkin_records
				WHERE group_id=? AND week_id=? AND deleted_at IS NULL
				LIMIT 1 FOR UPDATE`, groupID, weekID).Scan(&checkinID)
			if err == nil {
				return 0, ErrWeekHasCheckins
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return 0, err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE study_weeks SET start_date=?,end_date=?,title=?,verse_ref=?,recite_text=?,book_enabled=?,video_enabled=?,verse_enabled=?,outline_enabled=?,updated_at=? WHERE id=? AND group_id=?`,
			input.StartDate, input.EndDate, input.Title, input.VerseRef, input.ReciteText, input.BookEnabled, input.VideoEnabled, input.VerseEnabled, input.OutlineEnabled, now, id, groupID); err != nil {
			return 0, weekWriteError(err)
		}
	}
	if err := ReplaceWeekTasksTx(ctx, tx, groupID, id, tasks, now); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func (r *MySQLRepository) DeleteWeek(ctx context.Context, groupID, weekID uint64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := DeleteWeekTasksTx(ctx, tx, groupID, weekID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM study_weeks WHERE id=? AND group_id=?`, weekID, groupID); err != nil {
		return err
	}
	return tx.Commit()
}

func InsertWeekTx(ctx context.Context, tx *sql.Tx, groupID uint64, input WeekInput, now time.Time) (uint64, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO study_weeks (group_id,start_date,end_date,title,verse_ref,recite_text,book_enabled,video_enabled,verse_enabled,outline_enabled,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		groupID, input.StartDate, input.EndDate, input.Title, input.VerseRef, input.ReciteText, input.BookEnabled, input.VideoEnabled, input.VerseEnabled, input.OutlineEnabled, now, now)
	if err != nil {
		return 0, weekWriteError(err)
	}
	return insertedID(res)
}

// Translate only the study_weeks write conflict; other constraints retain their errors.
func weekWriteError(err error) error {
	var duplicate *mysql.MySQLError
	if errors.As(err, &duplicate) && duplicate.Number == 1062 {
		return ErrWeekAlreadyExists
	}
	return err
}

func (r *MySQLRepository) weekTaskAssets(ctx context.Context, groupID uint64, weekIDs []uint64) (map[uint64][]TaskAsset, error) {
	return weekTaskAssets(ctx, r.db, groupID, weekIDs)
}

func weekTaskAssets(ctx context.Context, q queryer, groupID uint64, weekIDs []uint64) (map[uint64][]TaskAsset, error) {
	args := []any{groupID}
	for _, id := range weekIDs {
		args = append(args, id)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(weekIDs)), ",")
	rows, err := q.QueryContext(ctx, `SELECT ta.task_id,a.id,a.category,a.title,a.original_name,a.mime_type,ta.usage_type
		FROM task_assets ta JOIN assets a ON a.id=ta.asset_id
		JOIN study_tasks t ON t.id=ta.task_id AND t.group_id=ta.group_id
		WHERE ta.group_id=? AND t.week_id IN (`+placeholders+`) AND t.enabled=1 AND a.group_id=ta.group_id
		ORDER BY ta.task_id,ta.sort_order,ta.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	assets := make(map[uint64][]TaskAsset)
	for rows.Next() {
		var taskID uint64
		var asset TaskAsset
		if err := rows.Scan(&taskID, &asset.ID, &asset.Category, &asset.Title, &asset.OriginalName, &asset.MimeType, &asset.UsageType); err != nil {
			return nil, err
		}
		assets[taskID] = append(assets[taskID], asset)
	}
	return assets, rows.Err()
}

func DeleteAllWeeksTx(ctx context.Context, tx *sql.Tx, groupID uint64) error {
	if _, err := tx.ExecContext(ctx, `DELETE ta FROM task_assets ta
		JOIN study_tasks st ON st.id=ta.task_id
		WHERE st.group_id=?`, groupID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM study_tasks WHERE group_id=?`, groupID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM study_weeks WHERE group_id=?`, groupID)
	return err
}

type configExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func UpsertLearningConfigTx(ctx context.Context, execer configExecer, groupID uint64, settings map[string]any) error {
	if err := ValidateDailyVerse(settings); err != nil {
		return err
	}
	if err := ValidateDailyScripture(settings); err != nil {
		return err
	}
	payload, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	now := nowSQL()
	_, err = execer.ExecContext(ctx, `INSERT INTO group_settings (group_id,settings,created_at,updated_at)
		VALUES (?,?,?,?)
		ON DUPLICATE KEY UPDATE settings=VALUES(settings), updated_at=VALUES(updated_at)`,
		groupID, string(payload), now, now)
	return err
}

func DeleteWeekTasksTx(ctx context.Context, tx *sql.Tx, groupID, weekID uint64) error {
	if _, err := tx.ExecContext(ctx, `UPDATE study_tasks st
		SET st.week_id=NULL,st.enabled=0,st.updated_at=UTC_TIMESTAMP(3)
		WHERE st.group_id=? AND st.week_id=?
		  AND EXISTS (
		    SELECT 1 FROM checkin_records c
		    WHERE c.group_id=st.group_id AND c.task_id=st.id
		  )`, groupID, weekID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE ta FROM task_assets ta
		JOIN study_tasks st ON st.id=ta.task_id
		WHERE st.group_id=? AND st.week_id=?`, groupID, weekID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM study_tasks WHERE group_id=? AND week_id=?`, groupID, weekID)
	return err
}

func ReplaceWeekTasksTx(ctx context.Context, tx *sql.Tx, groupID, weekID uint64, tasks []TaskDraft, now time.Time) error {
	_, err := ReplaceWeekTasksWithIDsTx(ctx, tx, groupID, weekID, tasks, now)
	return err
}

func ReplaceWeekTasksWithIDsTx(
	ctx context.Context,
	tx *sql.Tx,
	groupID, weekID uint64,
	tasks []TaskDraft,
	now time.Time,
) ([]uint64, error) {
	if err := DeleteWeekTasksTx(ctx, tx, groupID, weekID); err != nil {
		return nil, err
	}
	taskIDs := make([]uint64, 0, len(tasks))
	for _, task := range tasks {
		taskID, err := insertStudyTaskTx(ctx, tx, groupID, weekID, task, now)
		if err != nil {
			return nil, err
		}
		taskIDs = append(taskIDs, taskID)
		if task.AssetID > 0 {
			if err := linkTaskAssetTx(ctx, tx, groupID, taskID, task.AssetID, task.UsageType, task.SortOrder, now); err != nil {
				return nil, err
			}
		}
	}
	return taskIDs, nil
}

func insertStudyTaskTx(ctx context.Context, tx *sql.Tx, groupID, weekID uint64, task TaskDraft, now time.Time) (uint64, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO study_tasks (group_id,week_id,task_type,title,content,required,enabled,sort_order,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?)`, groupID, weekID, task.TaskType, task.Title, task.Content, !task.Optional, true, task.SortOrder, now, now)
	if err != nil {
		return 0, err
	}
	return insertedID(res)
}

func linkTaskAssetTx(ctx context.Context, tx *sql.Tx, groupID, taskID, assetID uint64, usageType string, sortOrder int, now time.Time) error {
	var activeAssetID uint64
	err := tx.QueryRowContext(ctx, `SELECT a.id
		FROM assets a
		JOIN asset_bindings b ON b.asset_id=a.id AND b.group_id=a.group_id
		WHERE a.id=? AND a.group_id=? AND b.deleted_at IS NULL
		FOR SHARE`, assetID, groupID).Scan(&activeAssetID)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("asset_not_found")
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO task_assets (group_id,task_id,asset_id,usage_type,sort_order,created_at)
		VALUES (?,?,?,?,?,?)`, groupID, taskID, assetID, usageType, sortOrder, now)
	return err
}

func nullableUint64Ptr(v sql.NullInt64) *uint64 {
	if !v.Valid || v.Int64 <= 0 {
		return nil
	}
	u := uint64(v.Int64)
	return &u
}

func nowSQL() string {
	return time.Now().UTC().Format("2006-01-02 15:04:05.000")
}

func insertedID(result sql.Result) (uint64, error) {
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	if id <= 0 {
		return 0, errors.New("invalid_insert_id")
	}
	return uint64(id), nil
}
