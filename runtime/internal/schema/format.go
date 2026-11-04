package schema

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// buildFormat enforces date-time and leaves every other format as the annotation it is.
func buildFormat(_ *compiler, _ source, value any) (check, error) {
	if value != "date-time" {
		return func(any, string) []Problem { return nil }, nil
	}
	return stringCheck(func(text, at string) []Problem {
		if !isDateTime(text) {
			return []Problem{{Pointer: at, Message: "is not a date-time", Value: quoted(text)}}
		}
		return nil
	}), nil
}

// The shapes ajv-formats reads: its DATE and TIME patterns, with a time zone required.
var (
	datePattern = regexp.MustCompile(`^(\d\d\d\d)-(\d\d)-(\d\d)$`)
	timePattern = regexp.MustCompile(`^(\d\d):(\d\d):(\d\d(?:\.\d+)?)(?i:z|([+-])(\d\d)(?::?(\d\d))?)$`)
)

// isDateTime matches what ajv-formats accepts: one separator that is a t in either case or white space, and a leap
// second where the time in UTC is 23:59.
func isDateTime(text string) bool {
	parts := strings.FieldsFunc(text, isSeparator)
	if strings.Count(strings.Map(separatorMark, text), "|") != 1 || len(parts) != 2 {
		return false
	}
	return isDate(parts[0]) && isTime(parts[1])
}

func isSeparator(char rune) bool {
	return char == 't' || char == 'T' || char == byteOrderMark || unicode.IsSpace(char) && char != nextLine
}

func separatorMark(char rune) rune {
	if isSeparator(char) {
		return '|'
	}
	return '-'
}

// What \s matches in JavaScript differs from unicode.IsSpace in these two.
const (
	byteOrderMark rune = 0xFEFF
	nextLine      rune = 0x85
)

func isDate(text string) bool {
	match := datePattern.FindStringSubmatch(text)
	if match == nil {
		return false
	}
	year, month, day := number(match[1]), number(match[2]), number(match[3])
	if month < 1 || month > 12 || day < 1 {
		return false
	}
	days := []int{0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}[int(month)]
	if month == 2 && isLeapYear(int(year)) {
		days = 29
	}
	return day <= float64(days)
}

func isLeapYear(year int) bool {
	return year%4 == 0 && (year%100 != 0 || year%400 == 0)
}

func isTime(text string) bool {
	match := timePattern.FindStringSubmatch(text)
	if match == nil {
		return false
	}
	hour, minute, second := number(match[1]), number(match[2]), number(match[3])
	zoneHour, zoneMinute := number(match[5]), number(match[6])
	if zoneHour > 23 || zoneMinute > 59 {
		return false
	}
	if hour <= 23 && minute <= 59 && second < 60 {
		return true
	}
	sign := 1.0
	if match[4] == "-" {
		sign = -1
	}
	return isLeapSecond(hour-zoneHour*sign, minute-zoneMinute*sign, second)
}

// isLeapSecond takes the time in UTC, before a borrowed hour.
func isLeapSecond(hour, minute, second float64) bool {
	if minute < 0 {
		hour--
	}
	return (hour == 23 || hour == -1) && (minute == 59 || minute == -1) && second < 61
}

func number(text string) float64 {
	if text == "" {
		return 0
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return -1
	}
	return value
}
