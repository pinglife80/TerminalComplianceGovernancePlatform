package datasource

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

// CronSchedule 是 5 字段 Cron 表达式（分 时 日 月 周）的解析结果。
// 支持 *、*/n、a-b、a-b/n、a/n 与逗号列表；周字段 0-7（7 视作周日）。
type CronSchedule struct {
	expr    string
	minutes map[int]bool
	hours   map[int]bool
	dom     map[int]bool
	months  map[int]bool
	dow     map[int]bool
	domAny  bool
	dowAny  bool
}

// ParseCron 解析并校验 5 字段 Cron 表达式。
func ParseCron(expr string) (*CronSchedule, error) {
	fields := strings.Fields(strings.TrimSpace(expr))
	if len(fields) != 5 {
		return nil, fmt.Errorf("%w: cron 必须为 5 字段（分 时 日 月 周）", ErrValidation)
	}
	minutes, _, err := parseCronField(fields[0], 0, 59)
	if err != nil {
		return nil, fmt.Errorf("%w: cron 分字段非法: %v", ErrValidation, err)
	}
	hours, _, err := parseCronField(fields[1], 0, 23)
	if err != nil {
		return nil, fmt.Errorf("%w: cron 时字段非法: %v", ErrValidation, err)
	}
	dom, domAny, err := parseCronField(fields[2], 1, 31)
	if err != nil {
		return nil, fmt.Errorf("%w: cron 日字段非法: %v", ErrValidation, err)
	}
	months, _, err := parseCronField(fields[3], 1, 12)
	if err != nil {
		return nil, fmt.Errorf("%w: cron 月字段非法: %v", ErrValidation, err)
	}
	dow, dowAny, err := parseCronField(fields[4], 0, 7)
	if err != nil {
		return nil, fmt.Errorf("%w: cron 周字段非法: %v", ErrValidation, err)
	}
	if dow[7] {
		dow[0] = true
		delete(dow, 7)
	}
	if domAny && dowAny {
		// 日与周均为 * 时表示任意日。
		dow = map[int]bool{}
	}
	return &CronSchedule{
		expr:    strings.TrimSpace(expr),
		minutes: minutes,
		hours:   hours,
		dom:     dom,
		months:  months,
		dow:     dow,
		domAny:  domAny,
		dowAny:  dowAny,
	}, nil
}

func parseCronField(field string, min, max int) (map[int]bool, bool, error) {
	if field == "*" {
		values := map[int]bool{}
		for value := min; value <= max; value++ {
			values[value] = true
		}
		return values, true, nil
	}
	values := map[int]bool{}
	parts := strings.Split(field, ",")
	for _, raw := range parts {
		part := strings.TrimSpace(raw)
		if part == "" {
			return nil, false, errors.New("空列表项")
		}
		step := 1
		base := part
		if strings.Contains(part, "/") {
			pieces := strings.Split(part, "/")
			if len(pieces) != 2 || pieces[0] == "" || pieces[1] == "" {
				return nil, false, errors.New("步长格式非法")
			}
			parsedStep, err := strconv.Atoi(pieces[1])
			if err != nil || parsedStep < 1 || parsedStep > max-min+1 {
				return nil, false, errors.New("步长必须为正整数")
			}
			step = parsedStep
			base = pieces[0]
		}
		start, end := min, max
		if base != "*" {
			if strings.Contains(base, "-") {
				pieces := strings.Split(base, "-")
				if len(pieces) != 2 {
					return nil, false, errors.New("范围格式非法")
				}
				left, err := strconv.Atoi(pieces[0])
				if err != nil {
					return nil, false, errors.New("范围起点非法")
				}
				right, err := strconv.Atoi(pieces[1])
				if err != nil {
					return nil, false, errors.New("范围终点非法")
				}
				if left < min || right > max || left > right {
					return nil, false, fmt.Errorf("取值超出 %d-%d", min, max)
				}
				start, end = left, right
			} else {
				value, err := strconv.Atoi(base)
				if err != nil || value < min || value > max {
					return nil, false, fmt.Errorf("取值超出 %d-%d", min, max)
				}
				start, end = value, value
				if step > 1 {
					end = max
				}
			}
		}
		for value := start; value <= end; value += step {
			values[value] = true
		}
	}
	if len(values) == 0 {
		return nil, false, errors.New("未匹配任何取值")
	}
	return values, false, nil
}

// Next 返回严格晚于 after 的下一次触发时间（UTC），按给定 IANA 时区解释 Cron。
func (c *CronSchedule) Next(after time.Time, location *time.Location) (time.Time, error) {
	if c == nil {
		return time.Time{}, fmt.Errorf("%w: cron 未解析", ErrValidation)
	}
	if location == nil {
		location = time.UTC
	}
	cursor := after.In(location).Truncate(time.Minute).Add(time.Minute)
	limit := cursor.AddDate(5, 0, 0)
	for cursor.Before(limit) {
		if c.match(cursor) {
			return cursor.UTC(), nil
		}
		cursor = cursor.Add(time.Minute)
	}
	return time.Time{}, fmt.Errorf("%w: cron 未来 5 年内无可执行时间", ErrValidation)
}

func (c *CronSchedule) match(at time.Time) bool {
	if !c.minutes[at.Minute()] || !c.hours[at.Hour()] || !c.months[int(at.Month())] {
		return false
	}
	domMatch := c.dom[at.Day()]
	dowMatch := c.dow[int(at.Weekday())]
	switch {
	case c.domAny && c.dowAny:
		return true
	case c.domAny:
		return dowMatch
	case c.dowAny:
		return domMatch
	default:
		return domMatch || dowMatch
	}
}

// String 返回规范化后的表达式文本。
func (c *CronSchedule) String() string {
	if c == nil {
		return ""
	}
	return c.expr
}

// LoadTimezone 校验并加载 IANA 时区；空值回退 UTC。
func LoadTimezone(raw string) (*time.Location, string, error) {
	timezone := strings.TrimSpace(raw)
	if timezone == "" {
		timezone = "UTC"
	}
	if len(timezone) > 64 {
		return nil, "", fmt.Errorf("%w: timezone 不能超过 64 字符", ErrValidation)
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return nil, "", fmt.Errorf("%w: timezone 非法: %s", ErrValidation, timezone)
	}
	return location, timezone, nil
}
