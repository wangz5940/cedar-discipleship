package learning

import (
	"testing"
)

func TestMultiDailyScriptureCombinedMode(t *testing.T) {
	settings := map[string]any{
		"task_sections": map[string]any{
			"daily": map[string]any{
				"checkin_mode": "combined",
				"label":        "每日灵修",
				"devotion":     map[string]any{"enabled": true},
				"scripture": map[string]any{
					"enabled": true,
					"label":   "每日读经",
					"items": []any{
						map[string]any{
							"id":            "sc_1",
							"enabled":       true,
							"checkin_mode":  "merged",
							"schedule_mode": "chapters",
							"book":          "创世记",
							"start_date":    "2026-09-01",
						},
						map[string]any{
							"id":            "sc_2",
							"enabled":       true,
							"checkin_mode":  "independent",
							"schedule_mode": "plan",
							"plan_days":     365,
							"plan_id":       "cuv-365-balanced",
							"start_date":    "2026-09-01",
						},
					},
				},
			},
		},
	}

	tasks := dailyTasks("2026-09-20", settings)
	if len(tasks) != 2 {
		t.Fatalf("len(tasks) = %d, want 2 (%+v)", len(tasks), tasks)
	}
	if tasks[0].Type != "daily_devotion" || tasks[0].Part != "" {
		t.Fatalf("tasks[0] = %+v, want daily_devotion with empty part", tasks[0])
	}
	if tasks[1].Type != "daily_scripture" || tasks[1].Part != "sc_2" {
		t.Fatalf("tasks[1] = %+v, want daily_scripture with part sc_2", tasks[1])
	}
	if !DailyTaskEnabledOnDate(settings, "daily_devotion", "", "2026-09-20") {
		t.Fatal("expected daily_devotion enabled")
	}
	if !DailyTaskEnabledOnDate(settings, "daily_scripture", "sc_2", "2026-09-20") {
		t.Fatal("expected independent daily_scripture sc_2 enabled")
	}
	if DailyTaskEnabledOnDate(settings, "daily_scripture", "", "2026-09-20") {
		t.Fatal("combined mode must not enable empty-part daily_scripture")
	}
	if DailyTaskEnabledOnDate(settings, "daily_scripture", "sc_unknown", "2026-09-20") {
		t.Fatal("unknown scripture part must be rejected")
	}
}

func TestMultiDailyScriptureSeparateModeAndStrictPartMatching(t *testing.T) {
	settings := map[string]any{
		"task_sections": map[string]any{
			"daily": map[string]any{
				"checkin_mode": "separate",
				"devotion":     map[string]any{"enabled": true},
				"scripture": map[string]any{
					"enabled": true,
					"items": []any{
						map[string]any{"id": "sc_m1", "enabled": true, "checkin_mode": "merged", "schedule_mode": "chapters", "book": "创世记", "start_date": "2026-09-01"},
						map[string]any{"id": "sc_m2", "enabled": true, "checkin_mode": "merged", "schedule_mode": "plan", "plan_days": 180, "start_date": "2026-09-01"},
						map[string]any{"id": "sc_i1", "enabled": true, "checkin_mode": "independent", "schedule_mode": "plan", "plan_days": 365, "start_date": "2026-09-01"},
						map[string]any{"id": "sc_i2", "enabled": true, "checkin_mode": "independent", "schedule_mode": "plan", "plan_days": 365, "start_date": "2026-09-01"},
					},
				},
			},
		},
	}

	records := []TodayRecord{
		{ID: 11, UserID: 2, TaskType: "daily_scripture", Part: "sc_i1", Detail: "每日读经（365天计划）", LogicalDate: "2026-09-20"},
	}
	tasks := buildTodayTasks("2026-09-20", nil, nil, settings, records)
	if len(tasks) != 4 {
		t.Fatalf("len(tasks) = %d, want 4 (%+v)", len(tasks), tasks)
	}
	if tasks[0].Type != "daily_devotion" || tasks[1].Type != "daily_scripture" || tasks[1].Part != "" {
		t.Fatalf("unexpected primary tasks: %+v", tasks[:2])
	}
	if tasks[2].Part != "sc_i1" || !tasks[2].Completed {
		t.Fatalf("sc_i1 should be completed: %+v", tasks[2])
	}
	if tasks[3].Part != "sc_i2" || tasks[3].Completed {
		t.Fatalf("sc_i2 with identical detail must not cross-match sc_i1: %+v", tasks[3])
	}
	if tasks[1].Completed {
		t.Fatalf("merged scripture with empty part must not match sc_i1: %+v", tasks[1])
	}
}

func TestCombinedModeOnlyIndependentScriptureDisablesDevotion(t *testing.T) {
	settings := map[string]any{
		"task_sections": map[string]any{
			"daily": map[string]any{
				"checkin_mode": "combined",
				"devotion":     map[string]any{"enabled": false},
				"scripture": map[string]any{
					"enabled": true,
					"items": []any{
						map[string]any{"id": "sc_i1", "enabled": true, "checkin_mode": "independent", "schedule_mode": "plan", "plan_days": 30, "start_date": "2026-09-01"},
					},
				},
			},
		},
	}
	if DailyTaskTypeEnabledOnDate(settings, "daily_devotion", "2026-09-20") {
		t.Fatal("daily_devotion should be disabled when devotion is off and only independent scripture exists")
	}
	if !DailyTaskTypeEnabledOnDate(settings, "daily_scripture", "2026-09-20") {
		t.Fatal("daily_scripture should be enabled for independent item in combined mode")
	}
	tasks := dailyTasks("2026-09-20", settings)
	if len(tasks) != 1 || tasks[0].Type != "daily_scripture" || tasks[0].Part != "sc_i1" {
		t.Fatalf("tasks = %+v, want single independent daily_scripture", tasks)
	}
}

func TestValidateDailyScripture(t *testing.T) {
	for _, days := range []int{30, 60, 90, 180, 365} {
		settings := map[string]any{
			"task_sections": map[string]any{
				"daily": map[string]any{
					"scripture": map[string]any{
						"enabled": true,
						"items": []any{
							map[string]any{
								"id":            "sc_1",
								"checkin_mode":  "independent",
								"schedule_mode": "plan",
								"plan_days":     days,
							},
						},
					},
				},
			},
		}
		if err := ValidateDailyScripture(settings); err != nil {
			t.Fatalf("ValidateDailyScripture(%d days) = %v, want nil", days, err)
		}
	}

	invalidCases := []struct {
		name      string
		scripture map[string]any
	}{
		{
			name: "unsupported plan days",
			scripture: map[string]any{
				"items": []any{
					map[string]any{"id": "sc_1", "schedule_mode": "plan", "plan_days": 45},
				},
			},
		},
		{
			name: "mismatched plan id",
			scripture: map[string]any{
				"items": []any{
					map[string]any{"id": "sc_1", "schedule_mode": "plan", "plan_days": 365, "plan_id": "cuv-180-balanced"},
				},
			},
		},
		{
			name: "duplicate item id",
			scripture: map[string]any{
				"items": []any{
					map[string]any{"id": "sc_1", "checkin_mode": "merged"},
					map[string]any{"id": "sc_1", "checkin_mode": "independent"},
				},
			},
		},
		{
			name: "missing item id",
			scripture: map[string]any{
				"items": []any{
					map[string]any{"checkin_mode": "independent"},
				},
			},
		},
		{
			name: "invalid checkin mode",
			scripture: map[string]any{
				"items": []any{
					map[string]any{"id": "sc_1", "checkin_mode": "split"},
				},
			},
		},
	}
	for _, tc := range invalidCases {
		settings := map[string]any{"task_sections": map[string]any{"daily": map[string]any{"scripture": tc.scripture}}}
		if err := ValidateDailyScripture(settings); err != ErrInvalidDailyScripture {
			t.Fatalf("%s: ValidateDailyScripture = %v, want ErrInvalidDailyScripture", tc.name, err)
		}
	}
}

func TestPreserveDailyScheduleHistoryForScriptureItems(t *testing.T) {
	existingLegacy := map[string]any{
		"task_sections": map[string]any{
			"daily": map[string]any{
				"scripture": map[string]any{
					"enabled":    true,
					"book":       "创世记",
					"start_date": "2026-05-01",
				},
			},
		},
	}
	nextMulti := map[string]any{
		"task_sections": map[string]any{
			"daily": map[string]any{
				"scripture": map[string]any{
					"enabled": true,
					"items": []any{
						map[string]any{
							"id":            "sc_1",
							"checkin_mode":  "merged",
							"schedule_mode": "chapters",
							"book":          "路加福音",
							"start_date":    "2026-09-01",
						},
						map[string]any{
							"id":            "sc_2",
							"checkin_mode":  "independent",
							"schedule_mode": "plan",
							"plan_days":     365,
							"start_date":    "2026-09-01",
						},
					},
				},
			},
		},
	}
	if err := preserveDailyScheduleHistory(existingLegacy, nextMulti); err != nil {
		t.Fatalf("preserveDailyScheduleHistory = %v", err)
	}
	items, _ := scriptureRawItems(nextMulti["task_sections"].(map[string]any)["daily"].(map[string]any)["scripture"].(map[string]any))
	if !dailyScriptureItemEnabledOnDate(items[0], "2026-06-01") {
		t.Fatal("migrated item 0 should preserve historical schedule from legacy top-level scripture")
	}
	if dailyScriptureItemEnabledOnDate(items[1], "2026-06-01") {
		t.Fatal("new item 1 should not be enabled before its start_date")
	}
}

func TestNormalizeDailyTaskPartPreservesLegacyAndIndependentSemantics(t *testing.T) {
	legacySeparate := map[string]any{
		"task_sections": map[string]any{
			"daily": map[string]any{
				"checkin_mode": "separate",
				"devotion":     map[string]any{"enabled": false},
				"scripture":    map[string]any{"enabled": true, "type": "checkin"},
			},
		},
	}
	if got := NormalizeDailyTaskPart(legacySeparate, "daily_scripture", "ignore"); got != "" {
		t.Fatalf("legacy daily_scripture part = %q, want empty", got)
	}
	multiIndependent := map[string]any{
		"task_sections": map[string]any{
			"daily": map[string]any{
				"checkin_mode": "separate",
				"scripture": map[string]any{
					"enabled": true,
					"items": []any{
						map[string]any{"id": "sc_1", "checkin_mode": "merged"},
						map[string]any{"id": "sc_2", "checkin_mode": "independent"},
					},
				},
			},
		},
	}
	if got := NormalizeDailyTaskPart(multiIndependent, "daily_scripture", " sc_2 "); got != "sc_2" {
		t.Fatalf("independent daily_scripture part = %q, want sc_2", got)
	}
	if got := NormalizeDailyTaskPart(multiIndependent, "daily_scripture", "unknown"); got != "unknown" {
		t.Fatalf("unknown part when independent configured = %q, want unknown", got)
	}
	if got := NormalizeDailyTaskPart(multiIndependent, "daily_devotion", "ignore"); got != "" {
		t.Fatalf("daily_devotion part = %q, want empty", got)
	}
}
