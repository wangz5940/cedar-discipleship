package checkin

import "context"

type Repository interface {
	ValidateWeeklyTarget(ctx context.Context, groupID, taskID, weekID uint64, taskType, logicalDate string) error
	FindExistingDaily(ctx context.Context, groupID, userID uint64, taskType, logicalDate, part string) (uint64, error)
	FindExistingWeeklyBook(ctx context.Context, groupID, userID, taskID, weekID uint64, part, detail string) (uint64, error)
	FindExistingWeeklyTask(ctx context.Context, groupID, userID, taskID, weekID uint64, taskType string) (uint64, error)
	List(ctx context.Context, groupID uint64, from, to string, userID uint64, limit int) ([]Record, error)
	Create(ctx context.Context, record *Record, actorID uint64) (id uint64, existing bool, err error)
	DeleteOwn(ctx context.Context, groupID, userID, recordID uint64) error
	DeleteAny(ctx context.Context, groupID, recordID uint64) error
}
