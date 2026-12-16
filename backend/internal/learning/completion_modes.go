package learning

func SeparateDailyCheckins(settings map[string]any) bool {
	return nestedString(settings, []string{"task_sections", "daily", "checkin_mode"}, "combined") == "separate"
}

func DailyTaskTypeEnabled(settings map[string]any, taskType string) bool {
	if taskType == "daily_verse" {
		config, ok := nestedMap(settings, "task_sections", "daily", "verse")
		return ok && mapBool(config, "enabled", false)
	}
	mergedScriptures, independentScriptures := dailyScriptureEnabledItems(settings)
	if !SeparateDailyCheckins(settings) {
		switch taskType {
		case "daily_devotion":
			return dailyComponentEnabled(settings, "daily_devotion") || len(mergedScriptures) > 0
		case "daily_scripture":
			return len(independentScriptures) > 0
		default:
			return false
		}
	}
	if taskType == "daily_scripture" {
		return len(mergedScriptures) > 0 || len(independentScriptures) > 0
	}
	return dailyComponentEnabled(settings, taskType)
}

func DailyTaskTypeEnabledOnDate(settings map[string]any, taskType, date string) bool {
	if taskType == "daily_verse" {
		_, ok := DailyVersePlan(settings, date)
		return ok
	}
	mergedScriptures, independentScriptures := dailyScriptureActiveItemsOnDate(settings, date)
	if !SeparateDailyCheckins(settings) {
		switch taskType {
		case "daily_devotion":
			return dailyDevotionEnabledOnDate(settings, date) || len(mergedScriptures) > 0
		case "daily_scripture":
			return len(independentScriptures) > 0
		default:
			return false
		}
	}
	if taskType == "daily_devotion" {
		return dailyDevotionEnabledOnDate(settings, date)
	}
	if taskType == "daily_scripture" {
		return len(mergedScriptures) > 0 || len(independentScriptures) > 0
	}
	return false
}

func dailyComponentEnabledOnDate(settings map[string]any, taskType, date string) bool {
	if !dailyComponentEnabled(settings, taskType) {
		return false
	}
	component := ""
	if taskType == "daily_devotion" {
		component = "devotion"
	} else if taskType == "daily_scripture" {
		component = "scripture"
	}
	config, exists := effectiveDailyComponent(settings, component, date)
	if !exists || date == "" {
		return true
	}
	if !mapBool(config, "enabled", true) {
		return false
	}
	start := asString(config["start_date"])
	if component == "devotion" {
		if numbered := asString(config["numbered_start_date"]); numbered != "" {
			start = numbered
		}
	}
	if len(start) != len("2006-01-02") {
		return true
	}
	return date >= start
}

func dailyComponentEnabled(settings map[string]any, taskType string) bool {
	component := ""
	switch taskType {
	case "daily_devotion":
		component = "devotion"
	case "daily_scripture":
		component = "scripture"
	default:
		return false
	}
	config, exists := nestedMap(settings, "task_sections", "daily", component)
	return !exists || mapBool(config, "enabled", true)
}

func dailyDevotionEnabledOnDate(settings map[string]any, date string) bool {
	if !dailyComponentEnabledOnDate(settings, "daily_devotion", date) {
		return false
	}
	config, exists := effectiveDailyComponent(settings, "devotion", date)
	if !exists || asString(config["plan_mode"]) != "custom" || date == "" {
		return true
	}
	_, found := customDailyDevotionPlan(config, date)
	return found
}

func customDailyDevotionPlan(config map[string]any, date string) (map[string]any, bool) {
	var source []any
	switch plans := config["plans"].(type) {
	case []any:
		source = plans
	case []map[string]any:
		source = make([]any, 0, len(plans))
		for _, plan := range plans {
			source = append(source, plan)
		}
	}
	var matched map[string]any
	for _, item := range source {
		plan, ok := item.(map[string]any)
		if ok && asString(plan["date"]) == date {
			matched = plan
		}
	}
	return matched, matched != nil
}

func dailyTasks(date string, settings map[string]any) []TodayTaskVO {
	var tasks []TodayTaskVO
	separate := SeparateDailyCheckins(settings)
	mergedScriptures, independentScriptures := dailyScriptureActiveItemsOnDate(settings, date)
	devotionActive := dailyDevotionEnabledOnDate(settings, date)
	scriptureLabel := nestedString(settings, []string{"task_sections", "daily", "scripture", "label"}, "每日读经")

	if (separate && devotionActive) || (!separate && (devotionActive || len(mergedScriptures) > 0)) {
		title := nestedString(settings, []string{"task_sections", "daily", "label"}, "每日灵修")
		summary := "今天的灵修与读经"
		if separate {
			title = nestedString(settings, []string{"task_sections", "daily", "devotion", "title"}, "每日灵修")
			summary = title
		}
		if config, ok := effectiveDailyComponent(settings, "devotion", date); ok {
			if plan, found := customDailyDevotionPlan(config, date); found {
				title = firstNonEmpty(asString(plan["title"]), title)
				summary = title
			}
		}
		tasks = append(tasks, TodayTaskVO{
			ID: "daily_devotion", Type: "daily_devotion", Kind: todayTaskKind("daily_devotion"),
			Title: title, Detail: title, Summary: summary,
			Required: true, Status: "pending",
		})
	}
	if separate && len(mergedScriptures) > 0 {
		tasks = append(tasks, TodayTaskVO{
			ID: "daily_scripture", Type: "daily_scripture", Kind: todayTaskKind("daily_scripture"),
			Title: scriptureLabel, Detail: scriptureLabel, Summary: scriptureLabel,
			Required: true, Status: "pending",
		})
	}
	for _, item := range independentScriptures {
		id := scriptureItemID(item)
		title := dailyScriptureItemTitle(scriptureLabel, item, date)
		tasks = append(tasks, TodayTaskVO{
			ID: "daily_scripture:" + id, Type: "daily_scripture", Kind: todayTaskKind("daily_scripture"),
			Part: id, Title: title, Detail: title, Summary: title,
			Required: true, Status: "pending",
		})
	}
	if plan, ok := DailyVersePlan(settings, date); ok {
		ref := asString(plan["verse_ref"])
		task := TodayTaskVO{
			ID: "daily_verse", Type: "daily_verse", Kind: "verse",
			Title: ref, Detail: ref, Content: asString(plan["recite_text"]),
			Summary: "每日背经", Required: true, Status: "pending",
		}
		if WeeklyVersePlan(plan) {
			task.PeriodStart, task.PeriodEnd = VersePlanRange(plan)
			task.Summary = "整周完成一次"
		}
		tasks = append(tasks, task)
	}
	return tasks
}

func hasAggregateWeeklyTask(tasks []map[string]any) bool {
	for _, task := range tasks {
		if asString(task["task_type"]) == "weekly_checkin" && mapBool(task, "enabled", true) {
			return true
		}
	}
	return false
}
