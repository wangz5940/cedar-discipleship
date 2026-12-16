package checkin

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	"agp/backend/internal/reading"
)

type MySQLRepository struct {
	db *sql.DB
}

func NewMySQLRepository(db *sql.DB) *MySQLRepository {
	return &MySQLRepository{db: db}
}

func (r *MySQLRepository) ValidateWeeklyTarget(
	ctx context.Context,
	groupID, taskID, weekID uint64,
	taskType, logicalDate string,
) error {
	return validateWeeklyTarget(ctx, r.db, groupID, taskID, weekID, taskType, logicalDate)
}

func (r *MySQLRepository) FindExistingDaily(ctx context.Context, groupID, userID uint64, taskType, logicalDate, part string) (uint64, error) {
	var id uint64
	err := r.db.QueryRowContext(ctx, `SELECT id FROM checkin_records
		WHERE group_id=? AND user_id=? AND task_type=? AND logical_date=?
		  AND part=? AND deleted_at IS NULL ORDER BY id LIMIT 1`,
		groupID, userID, taskType, logicalDate, truncate(strings.TrimSpace(part), 64)).Scan(&id)
	return id, err
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func validateWeeklyTarget(
	ctx context.Context,
	queryer queryRower,
	groupID, taskID, weekID uint64,
	taskType, logicalDate string,
) error {
	var found int
	return queryer.QueryRowContext(ctx, `
		SELECT 1
		FROM study_tasks t
		JOIN study_weeks w
		  ON w.id=t.week_id AND w.group_id=t.group_id
		WHERE t.id=? AND t.group_id=? AND t.week_id=?
		  AND t.task_type=? AND t.enabled=1
		  AND ? BETWEEN w.start_date AND w.end_date
		LIMIT 1`,
		taskID,
		groupID,
		weekID,
		taskType,
		logicalDate,
	).Scan(&found)
}

func (r *MySQLRepository) FindExistingWeeklyBook(ctx context.Context, groupID, userID, taskID, weekID uint64, part, detail string) (uint64, error) {
	return findExistingWeeklyBook(ctx, r.db, groupID, userID, taskID, weekID, part, detail)
}

func findExistingWeeklyBook(ctx context.Context, queryer queryRower, groupID, userID, taskID, weekID uint64, part, detail string) (uint64, error) {
	if taskID > 0 {
		var id uint64
		err := queryer.QueryRowContext(ctx, `SELECT id FROM checkin_records
			WHERE group_id=? AND user_id=? AND task_id=? AND task_type='weekly_book' AND deleted_at IS NULL
			ORDER BY logical_date,id LIMIT 1`, groupID, userID, taskID).Scan(&id)
		if err == nil || !errors.Is(err, sql.ErrNoRows) {
			return id, err
		}
	}
	if weekID == 0 {
		return 0, sql.ErrNoRows
	}
	title := strings.TrimSpace(firstNonEmpty(part, detail))
	if title == "" {
		return 0, sql.ErrNoRows
	}
	var start, end time.Time
	if err := queryer.QueryRowContext(ctx, `SELECT start_date,end_date FROM study_weeks WHERE group_id=? AND id=?`, groupID, weekID).Scan(&start, &end); err != nil {
		return 0, err
	}
	var id uint64
	err := queryer.QueryRowContext(ctx, `SELECT id FROM checkin_records
		WHERE group_id=? AND user_id=? AND task_type='weekly_book'
		  AND logical_date BETWEEN ? AND ? AND deleted_at IS NULL
		  AND (part=? OR detail=?)
		ORDER BY logical_date,id LIMIT 1`,
		groupID, userID, start.Format("2006-01-02"), end.Format("2006-01-02"), title, title).Scan(&id)
	if !errors.Is(err, sql.ErrNoRows) || taskID == 0 {
		return id, err
	}
	// A replaced task retains its historical resource binding. Reuse only a
	// proven superset in this week, so editing a page range cannot lose progress
	// or create another completion on a different day.
	rows, err := queryer.QueryContext(ctx, `SELECT c.id,c.part,c.detail,COALESCE(old_task.content,''),target.title,COALESCE(target.content,'')
		FROM checkin_records c
		JOIN study_tasks old_task ON old_task.id=c.task_id AND old_task.group_id=c.group_id
		JOIN study_tasks target ON target.id=? AND target.group_id=c.group_id AND target.week_id=?
		WHERE c.group_id=? AND c.user_id=? AND c.week_id=? AND c.task_type='weekly_book'
		  AND c.logical_date BETWEEN ? AND ? AND c.deleted_at IS NULL
		  AND EXISTS (SELECT 1 FROM task_assets old_asset JOIN task_assets target_asset
		    ON target_asset.group_id=old_asset.group_id AND target_asset.asset_id=old_asset.asset_id
		    WHERE old_asset.group_id=c.group_id AND old_asset.task_id=c.task_id AND target_asset.task_id=target.id)
		ORDER BY c.logical_date,c.id`, taskID, weekID, groupID, userID, weekID,
		start.Format("2006-01-02"), end.Format("2006-01-02"))
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var completedPart, completedDetail, completedContent, targetTitle, targetContent string
		if err := rows.Scan(&id, &completedPart, &completedDetail, &completedContent, &targetTitle, &targetContent); err != nil {
			return 0, err
		}
		if reading.Covers(completedPart, completedContent, targetTitle, targetContent) ||
			reading.Covers(completedDetail, completedContent, targetTitle, targetContent) {
			return id, nil
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	return 0, sql.ErrNoRows
}

func (r *MySQLRepository) FindExistingWeeklyTask(ctx context.Context, groupID, userID, taskID, weekID uint64, taskType string) (uint64, error) {
	return findExistingWeeklyTask(ctx, r.db, groupID, userID, taskID, weekID, taskType)
}

func findExistingWeeklyTask(ctx context.Context, queryer queryRower, groupID, userID, taskID, weekID uint64, taskType string) (uint64, error) {
	taskType = strings.TrimSpace(taskType)
	if taskType == "" {
		return 0, sql.ErrNoRows
	}
	if taskID > 0 {
		var id uint64
		err := queryer.QueryRowContext(ctx, `SELECT id FROM checkin_records
			WHERE group_id=? AND user_id=? AND task_id=? AND task_type=? AND deleted_at IS NULL
			ORDER BY logical_date,id LIMIT 1`, groupID, userID, taskID, taskType).Scan(&id)
		if err == nil || !errors.Is(err, sql.ErrNoRows) {
			return id, err
		}
		if taskType == "weekly_video" {
			err = queryer.QueryRowContext(ctx, `
				SELECT c.id
				FROM checkin_records c
				JOIN task_assets checked_ta
				  ON checked_ta.group_id=c.group_id
				 AND checked_ta.task_id=c.task_id
				JOIN task_assets target_ta
				  ON target_ta.group_id=checked_ta.group_id
				 AND target_ta.asset_id=checked_ta.asset_id
				WHERE c.group_id=? AND c.user_id=?
				  AND c.task_type='weekly_video'
				  AND c.deleted_at IS NULL
				  AND target_ta.task_id=?
				ORDER BY c.logical_date,c.id
				LIMIT 1`,
				groupID,
				userID,
				taskID,
			).Scan(&id)
			if err == nil || !errors.Is(err, sql.ErrNoRows) {
				return id, err
			}
		}
	}
	if weekID == 0 {
		return 0, sql.ErrNoRows
	}
	var id uint64
	err := queryer.QueryRowContext(ctx, `SELECT id FROM checkin_records
		WHERE group_id=? AND user_id=? AND week_id=? AND task_type=? AND deleted_at IS NULL
		  AND (?<>'weekly_video' OR NOT EXISTS (
		    SELECT 1 FROM task_assets ta JOIN assets a ON a.id=ta.asset_id AND a.group_id=ta.group_id
		    WHERE ta.group_id=? AND ta.task_id=?
		  ))
		ORDER BY logical_date,id LIMIT 1`,
		groupID, userID, weekID, taskType, taskType, groupID, taskID).Scan(&id)
	return id, err
}

func (r *MySQLRepository) Create(ctx context.Context, record *Record, actorID uint64) (uint64, bool, error) {
	now := nowSQL()
	if record.TaskType == "daily_verse" && record.PeriodStart != "" {
		return r.createPeriodVerse(ctx, record, actorID, now)
	}
	if !isWeeklyTaskType(record.TaskType) {
		id, err := createRecord(ctx, r.db, record, actorID, now)
		return id, false, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	var lockedWeekID uint64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM study_weeks
		WHERE id=? AND group_id=? FOR SHARE`, record.WeekID, record.GroupID).Scan(&lockedWeekID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, false, ErrInvalidWeeklyTarget
		}
		return 0, false, err
	}
	// Serialize this member's weekly completions, including videos shared across weeks.
	// No consistent read precedes this lock, so the lookup below sees the last writer.
	var lockedUserID uint64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=? FOR UPDATE`, record.UserID).Scan(&lockedUserID); err != nil {
		return 0, false, err
	}
	if err := validateWeeklyTarget(
		ctx,
		tx,
		record.GroupID,
		record.TaskID,
		record.WeekID,
		record.TaskType,
		record.LogicalDate,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, false, ErrInvalidWeeklyTarget
		}
		return 0, false, err
	}
	var existingID uint64
	if record.TaskType == "weekly_book" {
		existingID, err = findExistingWeeklyBook(ctx, tx, record.GroupID, record.UserID, record.TaskID, record.WeekID, record.Part, record.Detail)
	} else {
		existingID, err = findExistingWeeklyTask(ctx, tx, record.GroupID, record.UserID, record.TaskID, record.WeekID, record.TaskType)
	}
	if err == nil {
		return existingID, true, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	id, err := createRecord(ctx, tx, record, actorID, now)
	if err != nil {
		return 0, false, err
	}
	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	return id, false, nil
}

func (r *MySQLRepository) createPeriodVerse(ctx context.Context, record *Record, actorID uint64, now string) (uint64, bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	var id uint64
	if err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=? FOR UPDATE`, record.UserID).Scan(&id); err != nil {
		return 0, false, err
	}
	err = tx.QueryRowContext(ctx, `SELECT id FROM checkin_records
		WHERE group_id=? AND user_id=? AND task_type='daily_verse' AND task_id IS NULL AND week_id IS NULL
		AND logical_date BETWEEN ? AND ? AND detail=? AND deleted_at IS NULL ORDER BY id LIMIT 1`,
		record.GroupID, record.UserID, record.PeriodStart, record.PeriodEnd, record.Detail).Scan(&id)
	if err == nil {
		return id, true, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	// Keep legacy empty-part completions discoverable above while allowing a
	// changed verse in the same period to retain its own completion history.
	periodKey := sha256.Sum256([]byte(record.PeriodStart + "\x00" + record.PeriodEnd + "\x00" + record.Detail))
	record.Part = hex.EncodeToString(periodKey[:])
	id, err = createRecord(ctx, tx, record, actorID, now)
	if err != nil {
		return 0, false, err
	}
	return id, false, tx.Commit()
}

type recordExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func createRecord(ctx context.Context, execer recordExecer, record *Record, actorID uint64, now string) (uint64, error) {
	part := truncate(record.Part, 64)
	if record.TaskType == "weekly_video" && record.TaskID > 0 {
		// Distinct videos may be completed on the same day. Keep the existing
		// unique-key dimension while legacy records remain matched by task/asset.
		part = "video:" + strconv.FormatUint(record.TaskID, 10)
	}
	res, err := execer.ExecContext(ctx, `INSERT INTO checkin_records (group_id,user_id,task_id,week_id,logical_date,checkin_time,task_type,status,is_retro,detail,note,part,source,active_key,created_by,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		record.GroupID, record.UserID, nullableID(record.TaskID), nullableID(record.WeekID), record.LogicalDate, now, record.TaskType, "done", record.IsRetro, record.Detail, record.Note, part, "web", ActiveRecordKey(record.TaskType, record.TaskID), actorID, now, now)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if id <= 0 {
		return 0, errors.New("invalid_insert_id")
	}
	return uint64(id), nil
}

func isWeeklyTaskType(taskType string) bool {
	switch taskType {
	case "weekly_book", "weekly_video", "weekly_verse", "weekly_outline":
		return true
	default:
		return false
	}
}

func (r *MySQLRepository) DeleteOwn(ctx context.Context, groupID, userID, recordID uint64) error {
	now := nowSQL()
	result, err := r.db.ExecContext(ctx, `UPDATE checkin_records SET deleted_at=?, active_key=id, updated_at=? WHERE id=? AND group_id=? AND user_id=? AND deleted_at IS NULL`, now, now, recordID, groupID, userID)
	return requireDeletedRecord(result, err)
}

func (r *MySQLRepository) DeleteAny(ctx context.Context, groupID, recordID uint64) error {
	now := nowSQL()
	result, err := r.db.ExecContext(ctx, `UPDATE checkin_records SET deleted_at=?, active_key=id, updated_at=? WHERE id=? AND group_id=? AND deleted_at IS NULL`, now, now, recordID, groupID)
	return requireDeletedRecord(result, err)
}

func requireDeletedRecord(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	if affected != 1 {
		return errors.New("unexpected deleted record count")
	}
	return nil
}

func (r *MySQLRepository) List(ctx context.Context, groupID uint64, from, to string, userID uint64, limit int) ([]Record, error) {
	args := []any{groupID, from, to}
	where := "group_id=? AND logical_date BETWEEN ? AND ? AND deleted_at IS NULL"
	if userID > 0 {
		where += " AND user_id=?"
		args = append(args, userID)
	}
	args = append(args, limit)
	rows, err := r.db.QueryContext(ctx, `SELECT id,user_id,task_id,week_id,logical_date,checkin_time,task_type,part,detail,note FROM checkin_records WHERE `+where+` ORDER BY checkin_time DESC, id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []Record
	for rows.Next() {
		var item Record
		var taskID, weekID sql.NullInt64
		var logicalDate, checkinTime time.Time
		var note sql.NullString
		if err := rows.Scan(&item.ID, &item.UserID, &taskID, &weekID, &logicalDate, &checkinTime, &item.TaskType, &item.Part, &item.Detail, &note); err != nil {
			return nil, err
		}
		item.GroupID = groupID
		if taskID.Valid && taskID.Int64 > 0 {
			item.TaskID = uint64(taskID.Int64)
		}
		if weekID.Valid && weekID.Int64 > 0 {
			item.WeekID = uint64(weekID.Int64)
		}
		item.LogicalDate = logicalDate.Format("2006-01-02")
		item.CheckinTime = checkinTime.Format(time.RFC3339)
		item.Note = note.String
		items = append(items, item)
	}
	return items, rows.Err()
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func nullableID(id uint64) any {
	if id == 0 {
		return nil
	}
	return id
}

func nowSQL() string {
	return time.Now().UTC().Format("2006-01-02 15:04:05.000")
}

func truncate(s string, n int) string {
	rs := []rune(strings.TrimSpace(s))
	if len(rs) <= n {
		return string(rs)
	}
	return string(rs[:n])
}
