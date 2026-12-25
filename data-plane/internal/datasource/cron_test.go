package datasource

import (
	"errors"
	"testing"
	"time"
)

func TestParseCronAndNext(t *testing.T) {
	loc, _, err := LoadTimezone("Asia/Shanghai")
	if err != nil {
		t.Fatalf("load timezone: %v", err)
	}
	schedule, err := ParseCron("*/15 9-10 * * 1-5")
	if err != nil {
		t.Fatalf("parse cron: %v", err)
	}
	after := time.Date(2026, 12, 24, 1, 7, 0, 0, time.UTC) // 09:07 Asia/Shanghai (Thursday)
	next, err := schedule.Next(after, loc)
	if err != nil {
		t.Fatalf("next cron: %v", err)
	}
	want := time.Date(2026, 12, 24, 1, 15, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("next=%s want=%s", next, want)
	}

	weekend := time.Date(2026, 12, 26, 1, 0, 0, 0, time.UTC) // Saturday
	next, err = schedule.Next(weekend, loc)
	if err != nil {
		t.Fatalf("next weekend: %v", err)
	}
	// 周六/周日不匹配，下一次为周一 09:00（北京），即 UTC 01:00。
	wantMonday := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)
	if !next.Equal(wantMonday) {
		t.Fatalf("next monday=%s want=%s", next, wantMonday)
	}

	domOrDow, err := ParseCron("0 0 1 * 0")
	if err != nil {
		t.Fatalf("parse dom/dow: %v", err)
	}
	next, err = domOrDow.Next(time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC), time.UTC)
	if err != nil {
		t.Fatalf("next dom/dow: %v", err)
	}
	// 2026-12-27 为周日，日期字段与周字段为 OR 语义。
	if !next.Equal(time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("dom/dow next=%s", next)
	}

	stepList, err := ParseCron("5,35 * * * *")
	if err != nil {
		t.Fatalf("parse list: %v", err)
	}
	next, err = stepList.Next(time.Date(2026, 12, 24, 10, 5, 0, 0, time.UTC), time.UTC)
	if err != nil || !next.Equal(time.Date(2026, 12, 24, 10, 35, 0, 0, time.UTC)) {
		t.Fatalf("list next=%s err=%v", next, err)
	}
}

func TestParseCronRejectsInvalidExpressions(t *testing.T) {
	cases := []string{
		"",
		"* * * *",
		"* * * * * *",
		"60 * * * *",
		"* 24 * * *",
		"* * 0 * *",
		"* * * 13 *",
		"* * * * 8",
		"*/0 * * * *",
		"1-0 * * * *",
		"1,,2 * * * *",
	}
	for _, expr := range cases {
		if _, err := ParseCron(expr); err == nil {
			t.Fatalf("expected invalid cron %q", expr)
		} else if !errors.Is(err, ErrValidation) {
			t.Fatalf("cron %q err=%v should wrap ErrValidation", expr, err)
		}
	}
}

func TestLoadTimezoneValidation(t *testing.T) {
	if _, name, err := LoadTimezone(""); err != nil || name != "UTC" {
		t.Fatalf("empty timezone should default UTC: name=%s err=%v", name, err)
	}
	if _, name, err := LoadTimezone("Asia/Shanghai"); err != nil || name != "Asia/Shanghai" {
		t.Fatalf("valid timezone failed: name=%s err=%v", name, err)
	}
	if _, _, err := LoadTimezone("Mars/Olympus"); err == nil {
		t.Fatal("invalid timezone should fail")
	}
}
