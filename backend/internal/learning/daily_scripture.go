package learning

import (
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"
)

var ErrInvalidDailyScripture = errors.New("invalid_daily_scripture")

var supportedBiblePlanDays = map[int]string{
	30:  "cuv-30-balanced",
	60:  "cuv-60-balanced",
	90:  "cuv-90-balanced",
	180: "cuv-180-balanced",
	365: "cuv-365-balanced",
}

func supportedBiblePlanDaysForID(planID string) (int, bool) {
	trimmed := strings.TrimSpace(planID)
	for days, id := range supportedBiblePlanDays {
		if id == trimmed {
			return days, true
		}
	}
	return 0, false
}

func scripturePlanDays(config map[string]any) int {
	if config == nil {
		return 0
	}
	switch v := config["plan_days"].(type) {
	case float64:
		if v == float64(int(v)) && int(v) > 0 {
			return int(v)
		}
	case int:
		if v > 0 {
			return v
		}
	case int64:
		if v > 0 {
			return int(v)
		}
	case string:
		if parsed, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && parsed > 0 {
			return parsed
		}
	}
	if days, ok := supportedBiblePlanDaysForID(asString(config["plan_id"])); ok {
		return days
	}
	return 0
}

func scriptureRawItems(scripture map[string]any) ([]map[string]any, bool) {
	if scripture == nil {
		return nil, false
	}
	raw, exists := scripture["items"]
	if !exists || raw == nil {
		return nil, false
	}
	switch source := raw.(type) {
	case []any:
		items := make([]map[string]any, 0, len(source))
		for _, value := range source {
			if item, ok := value.(map[string]any); ok {
				items = append(items, item)
			}
		}
		return items, true
	case []map[string]any:
		items := make([]map[string]any, 0, len(source))
		for _, item := range source {
			if item != nil {
				items = append(items, item)
			}
		}
		return items, true
	default:
		return nil, false
	}
}

// dailyScriptureItems normalizes legacy single-object daily.scripture and multi-item
// daily.scripture.items into a unified slice plus the top-level master enabled switch.
func dailyScriptureItems(settings map[string]any) ([]map[string]any, bool) {
	scripture, exists := nestedMap(settings, "task_sections", "daily", "scripture")
	if !exists {
		return []map[string]any{{"id": "", "enabled": true, "checkin_mode": "merged"}}, true
	}
	masterEnabled := mapBool(scripture, "enabled", true)
	if items, hasItems := scriptureRawItems(scripture); hasItems {
		return items, masterEnabled
	}
	virtual := maps.Clone(scripture)
	virtual["id"] = ""
	if strings.TrimSpace(asString(virtual["checkin_mode"])) == "" {
		virtual["checkin_mode"] = "merged"
	}
	return []map[string]any{virtual}, masterEnabled
}

func scriptureItemCheckinMode(item map[string]any) string {
	if strings.TrimSpace(asString(item["checkin_mode"])) == "independent" {
		return "independent"
	}
	return "merged"
}

func scriptureItemID(item map[string]any) string {
	return strings.TrimSpace(asString(item["id"]))
}

func effectiveScheduleMap(config map[string]any, date string, keys []string) map[string]any {
	if config == nil || date == "" {
		return config
	}
	var selected, earliest map[string]any
	var selectedStart, earliestStart string
	consider := func(version map[string]any) {
		start := scheduleStartDate(version, keys)
		if start == "" {
			return
		}
		if earliest == nil || start < earliestStart {
			earliest, earliestStart = version, start
		}
		if start <= date && (selected == nil || start >= selectedStart) {
			selected, selectedStart = version, start
		}
	}
	switch history := config[scheduleHistoryKey].(type) {
	case []any:
		for _, value := range history {
			if version, ok := value.(map[string]any); ok {
				consider(version)
			}
		}
	case []map[string]any:
		for _, version := range history {
			consider(version)
		}
	}
	consider(config)
	if selected == nil {
		selected = earliest
	}
	if selected == nil {
		return config
	}
	effective := maps.Clone(config)
	maps.Copy(effective, selected)
	return effective
}

func dailyScriptureItemEnabled(item map[string]any) bool {
	return mapBool(item, "enabled", true)
}

func dailyScriptureItemEnabledOnDate(item map[string]any, date string) bool {
	if !dailyScriptureItemEnabled(item) {
		return false
	}
	if date == "" {
		return true
	}
	effective := effectiveScheduleMap(item, date, []string{"start_date"})
	if !mapBool(effective, "enabled", true) {
		return false
	}
	start := strings.TrimSpace(asString(effective["start_date"]))
	if len(start) != len("2006-01-02") {
		return true
	}
	return date >= start
}

func dailyScriptureEnabledItems(settings map[string]any) (merged []map[string]any, independent []map[string]any) {
	items, masterEnabled := dailyScriptureItems(settings)
	if !masterEnabled {
		return nil, nil
	}
	for _, item := range items {
		if !dailyScriptureItemEnabled(item) {
			continue
		}
		if scriptureItemCheckinMode(item) == "independent" && scriptureItemID(item) != "" {
			independent = append(independent, item)
		} else {
			merged = append(merged, item)
		}
	}
	return merged, independent
}

func dailyScriptureActiveItemsOnDate(settings map[string]any, date string) (merged []map[string]any, independent []map[string]any) {
	items, masterEnabled := dailyScriptureItems(settings)
	if !masterEnabled {
		return nil, nil
	}
	for _, item := range items {
		if !dailyScriptureItemEnabledOnDate(item, date) {
			continue
		}
		if scriptureItemCheckinMode(item) == "independent" && scriptureItemID(item) != "" {
			independent = append(independent, item)
		} else {
			merged = append(merged, item)
		}
	}
	return merged, independent
}

func dailyScriptureItemTitle(baseLabel string, item map[string]any, date string) string {
	base := firstNonEmpty(strings.TrimSpace(asString(item["label"])), baseLabel, "每日读经")
	effective := effectiveScheduleMap(item, date, []string{"start_date"})
	if strings.TrimSpace(asString(effective["schedule_mode"])) == "plan" {
		if days := scripturePlanDays(effective); days > 0 {
			return fmt.Sprintf("%s（%d天计划）", base, days)
		}
	}
	if book := strings.TrimSpace(asString(effective["book"])); book != "" {
		return fmt.Sprintf("%s（%s）", base, book)
	}
	return base
}

func NormalizeDailyTaskPart(settings map[string]any, taskType, part string) string {
	if taskType != "daily_scripture" {
		return ""
	}
	_, independent := dailyScriptureEnabledItems(settings)
	if len(independent) == 0 {
		return ""
	}
	return strings.TrimSpace(part)
}

func DailyTaskEnabledOnDate(settings map[string]any, taskType, part, date string) bool {
	targetPart := strings.TrimSpace(part)
	if taskType != "daily_scripture" {
		targetPart = ""
	}
	for _, task := range dailyTasks(date, settings) {
		if task.Type == taskType && task.Part == targetPart {
			return true
		}
	}
	return false
}

func ValidateDailyScripture(settings map[string]any) error {
	scripture, exists := nestedMap(settings, "task_sections", "daily", "scripture")
	if !exists {
		return nil
	}
	if rawItems, hasKey := scripture["items"]; hasKey && rawItems != nil {
		items, ok := scriptureRawItems(scripture)
		if !ok {
			return ErrInvalidDailyScripture
		}
		var rawLen int
		switch source := rawItems.(type) {
		case []any:
			rawLen = len(source)
		case []map[string]any:
			rawLen = len(source)
		}
		if rawLen != len(items) {
			return ErrInvalidDailyScripture
		}
		seenIDs := make(map[string]bool, len(items))
		for _, item := range items {
			if err := validateDailyScriptureItem(item, true, seenIDs); err != nil {
				return err
			}
		}
		return nil
	}
	return validateDailyScriptureItem(scripture, false, nil)
}

func validateDailyScriptureItem(item map[string]any, multi bool, seenIDs map[string]bool) error {
	mode := strings.TrimSpace(asString(item["checkin_mode"]))
	if mode != "" && mode != "merged" && mode != "independent" {
		return ErrInvalidDailyScripture
	}
	id := scriptureItemID(item)
	if len(id) > 64 {
		return ErrInvalidDailyScripture
	}
	if mode == "independent" && id == "" {
		return ErrInvalidDailyScripture
	}
	if multi {
		if id == "" {
			return ErrInvalidDailyScripture
		}
		if seenIDs[id] {
			return ErrInvalidDailyScripture
		}
		seenIDs[id] = true
	}
	scheduleMode := strings.TrimSpace(asString(item["schedule_mode"]))
	if scheduleMode != "" && scheduleMode != "chapters" && scheduleMode != "plan" {
		return ErrInvalidDailyScripture
	}
	if scheduleMode == "plan" {
		days := scripturePlanDays(item)
		expectedID, ok := supportedBiblePlanDays[days]
		if !ok {
			return ErrInvalidDailyScripture
		}
		if planID := strings.TrimSpace(asString(item["plan_id"])); planID != "" && planID != expectedID {
			return ErrInvalidDailyScripture
		}
	}
	return nil
}
