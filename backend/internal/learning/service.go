package learning

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"agp/backend/internal/reading"
)

var (
	ErrInvalidVerseMode  = errors.New("invalid_verse_mode")
	ErrWeekNotFound      = errors.New("week_not_found")
	ErrWeekHasCheckins   = errors.New("week_has_checkins")
	ErrWeekAlreadyExists = errors.New("week_already_exists")
)

var taskBindingPageRangePattern = regexp.MustCompile(`([0-9]{1,4})\s*(?:[-~—–至到]\s*([0-9]{1,4}))?\s*页`)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) ListWeeks(ctx context.Context, groupID uint64) ([]WeekVO, error) {
	weeks, err := s.repo.ListWeeks(ctx, groupID)
	if err != nil {
		return nil, err
	}
	tasksByWeek, err := s.tasksByWeek(ctx, groupID, weeks)
	if err != nil {
		return nil, err
	}
	out := make([]WeekVO, 0, len(weeks))
	for _, week := range weeks {
		tasks := tasksByWeek[week.ID]
		readings, videos, outline := SplitWeekTaskBindings(tasks)
		vo := weekVO(week, readings, videos, outline)
		vo.WeeklyCheckin = hasAggregateWeeklyTask(tasks)
		vo.VerseMode = verseModeFromTasks(tasks)
		out = append(out, vo)
	}
	return out, nil
}

func (s *Service) tasksByWeek(ctx context.Context, groupID uint64, weeks []Week) (map[uint64][]map[string]any, error) {
	ids := make([]uint64, 0, len(weeks))
	for _, week := range weeks {
		ids = append(ids, week.ID)
	}
	tasks, err := s.repo.ListTasksForWeeks(ctx, groupID, ids)
	if err != nil {
		return nil, err
	}
	models := make(map[uint64][]Task)
	for _, task := range tasks {
		models[task.WeekID] = append(models[task.WeekID], task)
	}
	out := make(map[uint64][]map[string]any, len(models))
	for weekID, tasks := range models {
		out[weekID] = TaskMaps(tasks)
	}
	return out, nil
}

func (s *Service) ListWeekInputs(ctx context.Context, groupID uint64) ([]WeekInput, error) {
	weeks, err := s.ListWeeks(ctx, groupID)
	if err != nil {
		return nil, err
	}
	inputs := make([]WeekInput, 0, len(weeks))
	for _, week := range weeks {
		inputs = append(inputs, WeekInput{
			ID:             week.ID,
			StartDate:      week.Start,
			EndDate:        week.End,
			Title:          week.Title,
			VerseRef:       week.VerseRef,
			ReciteText:     week.ReciteText,
			BookEnabled:    week.BookEnabled,
			WeeklyCheckin:  week.WeeklyCheckin,
			VideoEnabled:   week.VideoEnabled,
			VerseEnabled:   week.VerseEnabled,
			VerseMode:      week.VerseMode,
			OutlineEnabled: week.OutlineEnabled,
			Readings:       week.Readings,
			Videos:         week.Videos,
			Outline:        week.Outline,
		})
	}
	return inputs, nil
}

func (s *Service) CurrentWeek(ctx context.Context, groupID uint64, date string) (map[string]any, error) {
	week, err := s.repo.CurrentWeek(ctx, groupID, date)
	if err != nil {
		return nil, err
	}
	return WeekMap(*week), nil
}

func (s *Service) WeekTasks(ctx context.Context, groupID, weekID uint64) ([]map[string]any, error) {
	tasks, err := s.repo.ListTasks(ctx, groupID, weekID)
	if err != nil {
		return nil, err
	}
	return activeWeekTaskMaps(tasks), nil
}

// StatisticsTaskTypes uses the same enabled-task rules as the learning page.
func (s *Service) StatisticsTaskTypes(ctx context.Context, groupID uint64, from, to string, settings map[string]any) ([]string, error) {
	weeks, err := s.repo.ListWeeks(ctx, groupID)
	if err != nil {
		return nil, err
	}
	selected := make([]Week, 0)
	for _, week := range weeks {
		if week.StartDate <= to && week.EndDate >= from {
			selected = append(selected, week)
		}
	}
	tasksByWeek, err := s.tasksByWeek(ctx, groupID, selected)
	if err != nil {
		return nil, err
	}
	types := map[string]bool{}
	start, err := time.Parse("2006-01-02", from)
	if err != nil {
		return nil, err
	}
	for day := start; day.Format("2006-01-02") <= to; day = day.AddDate(0, 0, 1) {
		for _, task := range dailyTasks(day.Format("2006-01-02"), settings) {
			types[task.Type] = true
		}
	}
	for _, week := range selected {
		for _, task := range buildTodayTasks(to, WeekMap(week), tasksByWeek[week.ID], settings, nil) {
			types[task.Type] = true
		}
	}
	result := make([]string, 0, len(types))
	for taskType := range types {
		result = append(result, taskType)
	}
	sort.Strings(result)
	return result, nil
}

func activeWeekTaskMaps(tasks []Task) []map[string]any {
	active := make([]Task, 0, len(tasks))
	for _, task := range tasks {
		if task.TaskType == "weekly_checkin" {
			continue
		}
		active = append(active, task)
	}
	return TaskMaps(active)
}

func (s *Service) SaveWeek(ctx context.Context, groupID, weekID uint64, input WeekInput, force bool, now time.Time) (uint64, error) {
	if input.VerseMode != "" && input.VerseMode != "weekly" && input.VerseMode != "daily" {
		return 0, ErrInvalidVerseMode
	}
	existingVerseTitle := ""
	if weekID > 0 {
		title, err := s.repo.ExistingTaskTitle(ctx, groupID, weekID, "weekly_verse")
		if errors.Is(err, sql.ErrNoRows) {
			title, err = s.repo.ExistingTaskTitle(ctx, groupID, weekID, "daily_verse")
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
		existingVerseTitle = title
	}
	input.Title = WeekTitle(input)
	tasks := BuildTaskDrafts(input, existingVerseTitle)
	return s.repo.SaveWeek(ctx, groupID, weekID, input, tasks, force, now)
}

func (s *Service) DeleteWeek(ctx context.Context, groupID, weekID uint64) error {
	return s.repo.DeleteWeek(ctx, groupID, weekID)
}

func (s *Service) TodayHub(ctx context.Context, groupID, userID uint64, date string, settings map[string]any, now time.Time) (TodayVO, error) {
	content, err := s.TodayContent(ctx, groupID, date, settings, now)
	if err != nil {
		return TodayVO{}, err
	}
	return s.TodayHubFromContent(ctx, groupID, userID, content)
}

func (s *Service) TodayContent(ctx context.Context, groupID uint64, date string, settings map[string]any, now time.Time) (TodayContent, error) {
	var week map[string]any
	weekModel, err := s.repo.CurrentWeek(ctx, groupID, date)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return TodayContent{}, err
		}
		week = nil
	} else {
		week = WeekMap(*weekModel)
	}

	var weekTasks []map[string]any
	if weekID := mapUint64(week, "id"); weekID > 0 {
		tasks, err := s.repo.ListTasks(ctx, groupID, weekID)
		if err != nil {
			return TodayContent{}, err
		}
		weekTasks = activeWeekTaskMaps(tasks)
	}

	from, to := date, date
	if start, end := asString(week["start"]), asString(week["end"]); start != "" && end != "" {
		from, to = start, end
	}

	title := "今日学习"
	if date != now.Format("2006-01-02") {
		title = "学习回顾"
	}
	return TodayContent{
		Date:        date,
		Title:       title,
		CurrentWeek: week,
		WeekTasks:   weekTasks,
		Settings:    settings,
		RecordFrom:  from,
		RecordTo:    to,
	}, nil
}

func (s *Service) TodayHubFromContent(ctx context.Context, groupID, userID uint64, content TodayContent) (TodayVO, error) {
	records, err := s.completionRecords(ctx, groupID, userID, content)
	if err != nil {
		return TodayVO{}, err
	}

	tasks := buildTodayTasks(content.Date, content.CurrentWeek, content.WeekTasks, content.Settings, records)
	completed := 0
	for _, task := range tasks {
		if task.Completed {
			completed++
		}
	}
	total := len(tasks)
	percent := 0
	if total > 0 {
		percent = int(math.Round(float64(completed) / float64(total) * 100))
	}

	return TodayVO{
		Date:        content.Date,
		Title:       content.Title,
		CurrentWeek: content.CurrentWeek,
		Progress:    TodayProgress{Completed: completed, Total: total, Percent: percent},
		Tasks:       tasks,
		Records:     records,
	}, nil
}

func (s *Service) GroupTaskCompletionsFromContent(
	ctx context.Context,
	groupID uint64,
	content TodayContent,
) (GroupTaskCompletionsVO, error) {
	records, err := s.completionRecords(ctx, groupID, 0, content)
	if err != nil {
		return GroupTaskCompletionsVO{}, err
	}
	return GroupTaskCompletionsVO{
		Date: content.Date,
		Items: buildGroupTaskCompletions(
			content.Date,
			content.CurrentWeek,
			content.WeekTasks,
			content.Settings,
			records,
		),
	}, nil
}

func (s *Service) LearningConfig(ctx context.Context, groupID uint64) (map[string]any, error) {
	return s.repo.LearningConfig(ctx, groupID)
}

func (s *Service) SaveActiveMemberRule(ctx context.Context, groupID uint64, rule map[string]any) error {
	return s.repo.SaveActiveMemberRule(ctx, groupID, rule)
}

func ResourceDownloadsAllowed(settings map[string]any) bool {
	return settings["resource_download_enabled"] != false
}

func (s *Service) SaveResourceDownloadEnabled(ctx context.Context, groupID uint64, enabled bool) error {
	return s.repo.SaveResourceDownloadEnabled(ctx, groupID, enabled)
}

func (s *Service) SaveLearningConfig(ctx context.Context, groupID uint64, settings map[string]any) error {
	return s.repo.SaveLearningConfig(ctx, groupID, settings)
}

func (s *Service) SaveLearningConfigWithSnapshots(
	ctx context.Context,
	groupID uint64,
	settings map[string]any,
) (map[string]any, map[string]any, error) {
	repo, ok := s.repo.(interface {
		SaveLearningConfigWithSnapshots(
			context.Context,
			uint64,
			map[string]any,
		) (map[string]any, map[string]any, error)
	})
	if ok {
		return repo.SaveLearningConfigWithSnapshots(ctx, groupID, settings)
	}
	before, err := s.repo.LearningConfig(ctx, groupID)
	if err != nil {
		return nil, nil, err
	}
	if err := s.repo.SaveLearningConfig(ctx, groupID, settings); err != nil {
		return nil, nil, err
	}
	after, err := s.repo.LearningConfig(ctx, groupID)
	if err != nil {
		return nil, nil, err
	}
	return before, after, nil
}

func BuildTaskDrafts(input WeekInput, existingVerseTitle string) []TaskDraft {
	var tasks []TaskDraft
	if input.BookEnabled {
		order := 1
		for _, reading := range input.Readings {
			if strings.TrimSpace(reading.Title) == "" && reading.AssetID == 0 && strings.TrimSpace(reading.URL) == "" {
				continue
			}
			title := taskBindingTitleWithPageRange(reading)
			tasks = append(tasks, TaskDraft{
				TaskType:  "weekly_book",
				Title:     title,
				Content:   strings.TrimSpace(reading.URL),
				SortOrder: order,
				AssetID:   reading.AssetID,
				UsageType: "reading",
			})
			order++
		}
	}
	if input.VideoEnabled {
		order := 1
		for _, video := range input.Videos {
			if strings.TrimSpace(video.Title) == "" && video.AssetID == 0 && strings.TrimSpace(video.URL) == "" {
				continue
			}
			tasks = append(tasks, TaskDraft{
				TaskType:  "weekly_video",
				Title:     firstNonEmpty(strings.TrimSpace(video.Title), "本周视频"),
				Content:   strings.TrimSpace(video.URL),
				SortOrder: order,
				AssetID:   video.AssetID,
				UsageType: "video",
			})
			order++
		}
	}
	if verseTitle := WeeklyVerseTaskTitle(input, existingVerseTitle); verseTitle != "" &&
		firstNonEmpty(input.VerseRef, input.ReciteText, existingVerseTitle) != "" {
		tasks = append(tasks, TaskDraft{
			TaskType:  "weekly_verse",
			Title:     verseTitle,
			Content:   strings.TrimSpace(input.ReciteText),
			SortOrder: 1,
		})
	}
	if input.OutlineEnabled && (strings.TrimSpace(input.Outline.Title) != "" || input.Outline.AssetID > 0 || strings.TrimSpace(input.Outline.URL) != "") {
		tasks = append(tasks, TaskDraft{
			TaskType:  "weekly_outline",
			Title:     firstNonEmpty(strings.TrimSpace(input.Outline.Title), "提纲背诵"),
			Content:   strings.TrimSpace(input.Outline.URL),
			SortOrder: 1,
			AssetID:   input.Outline.AssetID,
			UsageType: "outline",
		})
	}
	return tasks
}

func WeekTitle(input WeekInput) string {
	if title := strings.TrimSpace(input.Title); title != "" {
		return title
	}
	parts := make([]string, 0, 3)
	if input.BookEnabled {
		for _, reading := range input.Readings {
			if strings.TrimSpace(reading.Title) == "" && reading.AssetID == 0 && strings.TrimSpace(reading.URL) == "" {
				continue
			}
			if title := taskBindingTitleWithPageRange(reading); title != "" {
				parts = append(parts, title)
			}
		}
	}
	if input.VideoEnabled {
		for _, video := range input.Videos {
			if title := strings.TrimSpace(video.Title); title != "" {
				parts = append(parts, title)
			}
		}
	}
	if input.VerseEnabled {
		if verse := strings.TrimSpace(input.VerseRef); verse != "" {
			parts = append(parts, verse)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "；")
}

func WeeklyVerseTaskTitle(input WeekInput, existingTitle string) string {
	if !input.VerseEnabled {
		return ""
	}
	return firstNonEmpty(strings.TrimSpace(input.VerseRef), strings.TrimSpace(existingTitle), "背经")
}

func taskBindingTitleWithPageRange(binding TaskBinding) string {
	title := firstNonEmpty(strings.TrimSpace(binding.Title), "周读物")
	if taskBindingPageRangePattern.MatchString(title) {
		return title
	}
	start, end := normalizeTaskBindingPages(binding.PageStart, binding.PageEnd)
	if start == "" {
		return title
	}
	return strings.TrimSpace(title + " " + start + "-" + end + "页")
}

func SplitWeekTaskBindings(tasks []map[string]any) ([]TaskBinding, []TaskBinding, TaskBinding) {
	var readings []TaskBinding
	var videos []TaskBinding
	var outline TaskBinding
	for _, task := range tasks {
		binding := taskBindingFromMap(task)
		switch asString(task["task_type"]) {
		case "weekly_book":
			if binding.Title != "" || binding.URL != "" || binding.AssetID > 0 {
				readings = append(readings, binding)
			}
		case "weekly_video":
			if binding.Title != "" || binding.URL != "" || binding.AssetID > 0 {
				videos = append(videos, binding)
			}
		case "weekly_outline":
			outline = binding
		}
	}
	return readings, videos, outline
}

func WeekMap(week Week) map[string]any {
	return map[string]any{
		"id":              week.ID,
		"start":           week.StartDate,
		"end":             week.EndDate,
		"title":           week.Title,
		"verse_ref":       week.VerseRef,
		"recite_text":     week.ReciteText,
		"book_enabled":    week.BookEnabled,
		"video_enabled":   week.VideoEnabled,
		"verse_enabled":   week.VerseEnabled,
		"outline_enabled": week.OutlineEnabled,
	}
}

func TaskMaps(tasks []Task) []map[string]any {
	out := make([]map[string]any, 0, len(tasks))
	for _, task := range tasks {
		item := map[string]any{
			"id":        task.ID,
			"task_type": task.TaskType,
			"title":     task.Title,
			"content":   task.Content,
			"enabled":   task.Enabled,
			"assets":    taskAssetMaps(task.Assets),
		}
		if task.TaskType == "weekly_book" {
			start, end, sourceTitle := readingPageRangeParts(task.Title, task.Content)
			if start != "" {
				item["page_start"] = start
				item["page_end"] = end
			}
			if sourceTitle != "" {
				item["source_title"] = sourceTitle
			}
		}
		out = append(out, item)
	}
	return out
}

func buildTodayTasks(date string, week map[string]any, rawTasks []map[string]any, settings map[string]any, records []TodayRecord) []TodayTaskVO {
	weekID := mapUint64(week, "id")
	tasks := dailyTasks(date, settings)

	if week != nil {
		for _, raw := range rawTasks {
			if !mapBool(raw, "enabled", true) {
				continue
			}
			taskType := asString(raw["task_type"])
			switch taskType {
			case "weekly_book":
				if !mapBool(week, "book_enabled", true) {
					continue
				}
			case "weekly_video":
				if !mapBool(week, "video_enabled", true) {
					continue
				}
			case "weekly_verse", "daily_verse":
				if !mapBool(week, "verse_enabled", true) {
					continue
				}
			case "weekly_outline":
				if !mapBool(week, "outline_enabled", true) {
					continue
				}
			default:
				continue
			}
			title := firstNonEmpty(asString(raw["title"]), todayTaskFallbackTitle(taskType))
			displayTitle := todayTaskDisplayTitle(taskType, title, asString(raw["content"]), raw["assets"])
			tasks = append(tasks, TodayTaskVO{
				ID:             todayTaskID(taskType, mapUint64(raw, "id"), title),
				Type:           taskType,
				Kind:           todayTaskKind(taskType),
				Title:          displayTitle,
				Summary:        todayTaskSummary(taskType),
				TaskID:         mapUint64(raw, "id"),
				WeekID:         weekID,
				Part:           todayTaskPart(taskType, title),
				Detail:         title,
				Content:        taskContentURL(raw),
				ReadingContent: asString(raw["content"]),
				Required:       true,
				Status:         "pending",
				Assets:         todayTaskAssets(raw["assets"]),
			})
		}

	}

	for index := range tasks {
		if record := matchingTodayRecord(tasks[index], records, date); record != nil {
			tasks[index].Completed = true
			tasks[index].Status = "done"
			if !isCarriedWeeklyVideoRecord(tasks[index], *record) {
				tasks[index].Record = record
			}
		}
	}
	return tasks
}

func todayTaskDisplayTitle(taskType, taskTitle, content string, rawAssets any) string {
	asset := firstTaskAsset(rawAssets)
	if asset == nil {
		return taskTitle
	}
	assetTitle := firstNonEmpty(asString(asset["title"]), asString(asset["original_name"]))
	if assetTitle == "" {
		return taskTitle
	}
	switch taskType {
	case "weekly_video":
		return assetTitle
	case "weekly_book":
		start, end, _ := readingPageRangeParts(taskTitle, content)
		if start == "" {
			return assetTitle
		}
		if end == "" || end == start {
			return fmt.Sprintf("%s %s页", assetTitle, start)
		}
		return fmt.Sprintf("%s %s-%s页", assetTitle, start, end)
	default:
		return taskTitle
	}
}

func DailyTaskEnabled(settings map[string]any) bool {
	daily, ok := nestedMap(settings, "task_sections", "daily")
	if !ok {
		return true
	}
	devotion, devotionExists := nestedMap(daily, "devotion")
	devotionEnabled := !devotionExists || mapBool(devotion, "enabled", true)
	mergedScriptures, independentScriptures := dailyScriptureEnabledItems(settings)
	return devotionEnabled || len(mergedScriptures) > 0 || len(independentScriptures) > 0
}

func todayTaskID(taskType string, taskID uint64, title string) string {
	if taskID > 0 {
		return fmt.Sprintf("%s:%d", taskType, taskID)
	}
	return fmt.Sprintf("%s:%s", taskType, strings.TrimSpace(title))
}

func todayTaskKind(taskType string) string {
	switch taskType {
	case "daily_devotion":
		return "devotion"
	case "daily_scripture":
		return "scripture"
	case "weekly_checkin":
		return "weekly"
	case "weekly_book":
		return "book"
	case "weekly_video":
		return "video"
	case "weekly_verse", "daily_verse":
		return "verse"
	case "weekly_outline":
		return "outline"
	default:
		return "activity"
	}
}

func todayTaskSummary(taskType string) string {
	switch taskType {
	case "weekly_checkin":
		return "本周任务"
	case "weekly_book":
		return "本周阅读"
	case "weekly_video":
		return "本周视频"
	case "daily_verse":
		return "每日完成"
	case "weekly_verse":
		return "整周完成一次"
	case "weekly_outline":
		return "本周大纲背诵"
	default:
		return "今日学习"
	}
}

func todayTaskFallbackTitle(taskType string) string {
	switch taskType {
	case "weekly_checkin":
		return "周任务"
	case "weekly_book":
		return "周读物"
	case "weekly_video":
		return "本周视频"
	case "daily_verse":
		return "每日背经"
	case "weekly_verse":
		return "本周背经"
	case "weekly_outline":
		return "提纲背诵"
	default:
		return "学习任务"
	}
}

func todayTaskPart(taskType, title string) string {
	if taskType == "weekly_book" {
		return strings.TrimSpace(title)
	}
	return ""
}

func todayTaskAssets(raw any) []map[string]any {
	switch items := raw.(type) {
	case []map[string]any:
		if len(items) == 0 {
			return nil
		}
		return items
	case []any:
		out := make([]map[string]any, 0, len(items))
		for _, item := range items {
			if asset, ok := item.(map[string]any); ok {
				out = append(out, asset)
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	default:
		return nil
	}
}

func matchingTodayRecord(task TodayTaskVO, records []TodayRecord, date string) *TodayRecord {
	for i := range records {
		record := &records[i]
		if record.TaskType != task.Type {
			continue
		}
		if task.Type == "weekly_book" {
			if task.TaskID > 0 && record.TaskID != nil && *record.TaskID == task.TaskID {
				return record
			}
			title := firstNonEmpty(task.Part, task.Detail, task.Title)
			if title != "" && (record.Part == title || record.Detail == title) {
				return record
			}
			if task.WeekID > 0 && record.WeekID != nil && *record.WeekID == task.WeekID &&
				record.AssetID > 0 && todayTaskHasAsset(task, record.AssetID) &&
				(reading.Covers(record.Part, record.ReadingContent, title, firstNonEmpty(task.ReadingContent, task.Content)) ||
					reading.Covers(record.Detail, record.ReadingContent, title, firstNonEmpty(task.ReadingContent, task.Content))) {
				return record
			}
			continue
		}
		if task.Type == "weekly_video" {
			if task.TaskID > 0 && record.TaskID != nil && *record.TaskID == task.TaskID {
				return record
			}
			if record.AssetID > 0 && todayTaskHasAsset(task, record.AssetID) {
				return record
			}
			if !todayTaskHasAssets(task) && task.WeekID > 0 && record.WeekID != nil && *record.WeekID == task.WeekID {
				return record
			}
			continue
		}
		if task.Type == "daily_verse" {
			matchesDate := record.LogicalDate == date
			if task.PeriodStart != "" {
				matchesDate = record.LogicalDate >= task.PeriodStart && record.LogicalDate <= task.PeriodEnd && record.Detail == task.Detail
			}
			if matchesDate && record.WeekID == nil && record.TaskID == nil {
				return record
			}
			continue
		}
		if task.Type == "weekly_verse" || task.Type == "weekly_outline" || task.Type == "weekly_checkin" {
			if task.TaskID > 0 && record.TaskID != nil && *record.TaskID == task.TaskID {
				return record
			}
			if task.WeekID > 0 && record.WeekID != nil && *record.WeekID == task.WeekID {
				return record
			}
			continue
		}
		if record.LogicalDate != date {
			continue
		}
		if task.Type == "daily_scripture" {
			if record.Part == task.Part {
				return record
			}
			continue
		}
		if task.TaskID > 0 && record.TaskID != nil && *record.TaskID == task.TaskID {
			return record
		}
		if task.Part != "" {
			if record.Part == task.Part || record.Detail == task.Detail {
				return record
			}
			continue
		}
		if record.Part == "" {
			return record
		}
	}
	return nil
}

func todayTaskHasAsset(task TodayTaskVO, assetID uint64) bool {
	for _, asset := range task.Assets {
		if mapUint64(asset, "id") == assetID {
			return true
		}
	}
	return false
}

func todayTaskHasAssets(task TodayTaskVO) bool {
	return len(task.Assets) > 0
}

func isCarriedWeeklyVideoRecord(task TodayTaskVO, record TodayRecord) bool {
	if task.Type != "weekly_video" || record.AssetID == 0 || !todayTaskHasAsset(task, record.AssetID) {
		return false
	}
	if task.TaskID > 0 && record.TaskID != nil && *record.TaskID == task.TaskID {
		return false
	}
	return true
}

func buildGroupTaskCompletions(
	date string,
	week map[string]any,
	rawTasks []map[string]any,
	settings map[string]any,
	records []TodayRecord,
) []TaskCompletionVO {
	tasks := buildTodayTasks(date, week, rawTasks, settings, nil)
	recordsByUser := make(map[uint64][]TodayRecord)
	userOrder := make([]uint64, 0)
	for _, record := range records {
		if _, exists := recordsByUser[record.UserID]; !exists {
			userOrder = append(userOrder, record.UserID)
		}
		recordsByUser[record.UserID] = append(recordsByUser[record.UserID], record)
	}

	items := make([]TaskCompletionVO, 0)
	for _, userID := range userOrder {
		userRecords := recordsByUser[userID]
		for _, task := range tasks {
			record := matchingTodayRecord(task, userRecords, date)
			if record == nil {
				continue
			}
			inherited := isCarriedWeeklyVideoRecord(task, *record)
			item := TaskCompletionVO{
				UserID:    userID,
				TaskKey:   task.ID,
				TaskID:    task.TaskID,
				WeekID:    task.WeekID,
				TaskType:  task.Type,
				Part:      task.Part,
				Completed: true,
				Inherited: inherited,
			}
			if !inherited {
				item.Record = record
			}
			items = append(items, item)
		}
	}
	return items
}

func weekVO(week Week, readings, videos []TaskBinding, outline TaskBinding) WeekVO {
	return WeekVO{
		ID:             week.ID,
		Start:          week.StartDate,
		End:            week.EndDate,
		Title:          week.Title,
		VerseRef:       week.VerseRef,
		ReciteText:     week.ReciteText,
		BookEnabled:    week.BookEnabled,
		VideoEnabled:   week.VideoEnabled,
		VerseEnabled:   week.VerseEnabled,
		VerseMode:      "weekly",
		OutlineEnabled: week.OutlineEnabled,
		Readings:       readings,
		Videos:         videos,
		Outline:        outline,
	}
}

func taskBindingFromMap(task map[string]any) TaskBinding {
	content := asString(task["content"])
	binding := TaskBinding{
		TaskID: mapUint64(task, "id"),
		Title:  asString(task["title"]),
		URL:    content,
		Type:   InferTaskBindingType(asString(task["task_type"]), content, ""),
	}
	if asset := firstTaskAsset(task["assets"]); asset != nil {
		assetID := mapUint64(asset, "id")
		if assetID > 0 {
			binding.AssetID = assetID
			binding.URL = assetDownloadURL(assetID)
		}
		if binding.Title == "" {
			binding.Title = firstNonEmpty(asString(asset["title"]), asString(asset["original_name"]))
		}
		binding.Type = InferTaskBindingType(asString(task["task_type"]), binding.URL, firstNonEmpty(asString(asset["original_name"]), asString(asset["title"])))
	}
	if asString(task["task_type"]) == "weekly_book" {
		start, end, sourceTitle := readingPageRangeParts(binding.Title, content)
		if sourceTitle != "" && !taskBindingPageRangePattern.MatchString(binding.Title) {
			binding.Title = sourceTitle
		}
		binding.PageStart = start
		binding.PageEnd = end
	}
	return binding
}

type readingPageMetadata struct {
	PageStart   int    `json:"page_start"`
	PageEnd     int    `json:"page_end"`
	SourceTitle string `json:"source_title"`
}

func readingPageRangeParts(title, content string) (string, string, string) {
	if start, end := pageRangePartsFromTitle(title); start != "" {
		return start, end, ""
	}
	metadata := readingPageMetadata{}
	raw := strings.TrimSpace(content)
	if !strings.HasPrefix(raw, "{") || json.Unmarshal([]byte(raw), &metadata) != nil {
		return "", "", ""
	}
	if start, end := pageRangePartsFromTitle(metadata.SourceTitle); start != "" {
		return start, end, strings.TrimSpace(metadata.SourceTitle)
	}
	start, end := normalizeTaskBindingPages(metadata.PageStart, metadata.PageEnd)
	if start == "" {
		return "", "", strings.TrimSpace(metadata.SourceTitle)
	}
	return start, end, strings.TrimSpace(metadata.SourceTitle)
}

func pageRangePartsFromTitle(title string) (string, string) {
	match := taskBindingPageRangePattern.FindStringSubmatch(title)
	if len(match) == 0 {
		return "", ""
	}
	start, _ := strconv.Atoi(match[1])
	end := start
	if match[2] != "" {
		parsedEnd, _ := strconv.Atoi(match[2])
		if parsedEnd > end {
			end = parsedEnd
		}
	}
	if start < 1 {
		return "", ""
	}
	return strconv.Itoa(start), strconv.Itoa(end)
}

func normalizeTaskBindingPages(startValue, endValue any) (string, string) {
	start := positivePageNumber(startValue)
	if start == 0 {
		return "", ""
	}
	end := positivePageNumber(endValue)
	if end < start {
		end = start
	}
	return strconv.Itoa(start), strconv.Itoa(end)
}

func positivePageNumber(value any) int {
	switch typed := value.(type) {
	case int:
		if typed > 0 {
			return typed
		}
	case int64:
		if typed > 0 {
			return int(typed)
		}
	case uint64:
		if typed > 0 {
			return int(typed)
		}
	case float64:
		if typed >= 1 {
			return int(typed)
		}
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err == nil && parsed > 0 {
			return parsed
		}
	}
	return 0
}

func taskContentURL(task map[string]any) string {
	if asset := firstTaskAsset(task["assets"]); asset != nil {
		if assetID := mapUint64(asset, "id"); assetID > 0 {
			return assetDownloadURL(assetID)
		}
	}
	return asString(task["content"])
}

func assetDownloadURL(assetID uint64) string {
	if assetID == 0 {
		return ""
	}
	return fmt.Sprintf("/api/assets/%d/download", assetID)
}

func firstTaskAsset(raw any) map[string]any {
	switch items := raw.(type) {
	case []map[string]any:
		if len(items) > 0 {
			return items[0]
		}
	case []any:
		if len(items) > 0 {
			if asset, ok := items[0].(map[string]any); ok {
				return asset
			}
		}
	}
	return nil
}

func InferTaskBindingType(taskType, urlValue, fileName string) string {
	value := strings.ToLower(firstNonEmpty(fileName, urlValue))
	value = strings.SplitN(strings.SplitN(value, "?", 2)[0], "#", 2)[0]
	if isAudioBinding(value) {
		return "audio"
	}
	switch taskType {
	case "weekly_video":
		return "video"
	case "weekly_outline":
		return "image"
	}
	switch {
	case strings.HasSuffix(value, ".html"), strings.HasSuffix(value, ".htm"):
		return "iframe"
	case strings.HasSuffix(value, ".md"):
		return "markdown"
	case strings.HasSuffix(value, ".mp4"), strings.HasSuffix(value, ".webm"), strings.HasSuffix(value, ".mov"), strings.HasSuffix(value, ".m4v"):
		return "video"
	case strings.HasSuffix(value, ".png"), strings.HasSuffix(value, ".jpg"), strings.HasSuffix(value, ".jpeg"), strings.HasSuffix(value, ".webp"):
		return "image"
	default:
		return "pdf"
	}
}

func isAudioBinding(value string) bool {
	value = strings.SplitN(strings.SplitN(strings.TrimSpace(value), "?", 2)[0], "#", 2)[0]
	if strings.HasPrefix(value, "audio/") {
		return true
	}
	switch filepath.Ext(value) {
	case ".aac", ".flac", ".m4a", ".ma4", ".mp3", ".ogg", ".opus", ".wav", ".weba":
		return true
	default:
		return false
	}
}

func taskAssetMaps(assets []TaskAsset) []map[string]any {
	if len(assets) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(assets))
	for _, asset := range assets {
		out = append(out, map[string]any{
			"id":            asset.ID,
			"category":      asset.Category,
			"title":         asset.Title,
			"original_name": asset.OriginalName,
			"mime_type":     asset.MimeType,
			"usage_type":    asset.UsageType,
		})
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func mapUint64(m map[string]any, key string) uint64 {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case uint64:
		return v
	case uint:
		return uint64(v)
	case int:
		if v > 0 {
			return uint64(v)
		}
	case int64:
		if v > 0 {
			return uint64(v)
		}
	case float64:
		if v > 0 {
			return uint64(v)
		}
	}
	return 0
}

func mapBool(m map[string]any, key string, fallback bool) bool {
	if m == nil {
		return fallback
	}
	switch v := m[key].(type) {
	case bool:
		return v
	case int:
		return v != 0
	case int64:
		return v != 0
	case uint64:
		return v != 0
	case float64:
		return v != 0
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "0", "false", "no", "off":
			return false
		case "1", "true", "yes", "on":
			return true
		}
	}
	return fallback
}

func nestedMap(root map[string]any, path ...string) (map[string]any, bool) {
	var current any = root
	for _, key := range path {
		values, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = values[key]
		if !ok {
			return nil, false
		}
	}
	values, ok := current.(map[string]any)
	return values, ok
}

func nestedString(root map[string]any, path []string, fallback string) string {
	var current any = root
	for _, key := range path {
		values, ok := current.(map[string]any)
		if !ok {
			return fallback
		}
		current = values[key]
	}
	if value := strings.TrimSpace(asString(current)); value != "" {
		return value
	}
	return fallback
}

func asString(v any) string {
	switch value := v.(type) {
	case string:
		return value
	default:
		return ""
	}
}

func verseModeFromTasks(tasks []map[string]any) string {
	return "weekly"
}
