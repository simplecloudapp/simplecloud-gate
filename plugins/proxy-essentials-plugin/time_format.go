package proxyessentials

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// formatTime writes the time with a pattern of Java's DateTimeFormatter, such as "dd.MM.yyyy". Names and weeks are those
// of Java's English locale. It doesn't know the letters for time zones, for parts of the day such as "at night" (B) and
// for padding (p).
func formatTime(now time.Time, pattern string) (string, error) {
	var text strings.Builder
	chars := []rune(pattern)
	for i := 0; i < len(chars); {
		char := chars[i]
		end := i + 1
		switch {
		case char == '\'':
			for end < len(chars) && (chars[end] != '\'' || end+1 < len(chars) && chars[end+1] == '\'') {
				if chars[end] == '\'' {
					end++ // Two quotes are one quote in the text.
				}
				text.WriteRune(chars[end])
				end++
			}
			if end == len(chars) {
				return "", fmt.Errorf("the pattern %q has an open quote", pattern)
			}
			if end == i+1 {
				text.WriteRune('\'')
			}
			end++
		case unicode.IsLetter(char) && char < unicode.MaxASCII:
			for end < len(chars) && chars[end] == char {
				end++
			}
			field, ok := timeField(now, char, end-i)
			if !ok {
				return "", fmt.Errorf("the pattern %q can't use %s", pattern, string(chars[i:end]))
			}
			text.WriteString(field)
		case strings.ContainsRune("{}#", char):
			return "", fmt.Errorf("the pattern %q can't use %c", pattern, char)
		case char != '[' && char != ']': // Optional parts are always there.
			text.WriteRune(char)
		}
		i = end
	}
	return text.String(), nil
}

// timeField returns false if the letter isn't known or can't be repeated so often.
func timeField(now time.Time, letter rune, count int) (string, bool) {
	number := func(value, maxCount int) (string, bool) { return fmt.Sprintf("%0*d", count, value), count <= maxCount }
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch letter {
	case 'G':
		return named3(count, "AD", "Anno Domini", "A")
	case 'y', 'u':
		return yearText(now.Year(), count)
	case 'Y':
		year, _ := weekOf(now)
		return yearText(year, count)
	case 'M', 'L':
		if count <= 2 {
			return number(int(now.Month()), 2)
		}
		return named3(count, now.Format("Jan"), now.Format("January"), now.Format("Jan")[:1])
	case 'Q', 'q':
		quarter := (int(now.Month()) + 2) / 3
		if count <= 2 {
			return number(quarter, 2)
		}
		ordinal := []string{"1st", "2nd", "3rd", "4th"}[quarter-1]
		return named3(count, "Q"+strconv.Itoa(quarter), ordinal+" quarter", strconv.Itoa(quarter))
	case 'w':
		_, week := weekOf(now)
		return number(week, 2)
	case 'W':
		return number(weekNumber(now, now.Day()), 1)
	case 'd':
		return number(now.Day(), 2)
	case 'D':
		return number(now.YearDay(), 3)
	case 'F':
		return number((now.Day()-1)/7+1, 1)
	case 'E', 'e', 'c':
		if letter != 'E' && (count == 1 || letter == 'e' && count == 2) {
			return number(int(now.Weekday())+1, 2)
		}
		if letter == 'c' && count == 2 {
			return "", false
		}
		return named3(count, now.Format("Mon"), now.Format("Monday"), now.Format("Mon")[:1])
	case 'a':
		return now.Format("PM"), count == 1
	case 'H':
		return number(now.Hour(), 2)
	case 'k':
		return number((now.Hour()+23)%24+1, 2)
	case 'K':
		return number(now.Hour()%12, 2)
	case 'h':
		return number((now.Hour()+11)%12+1, 2)
	case 'm':
		return number(now.Minute(), 2)
	case 's':
		return number(now.Second(), 2)
	case 'S':
		return fmt.Sprintf("%09d", now.Nanosecond())[:min(count, 9)], count <= 9
	case 'n':
		return number(now.Nanosecond(), 19)
	case 'A':
		return number(int(now.Sub(midnight).Milliseconds()), 19)
	case 'N':
		return number(int(now.Sub(midnight).Nanoseconds()), 19)
	}
	return "", false
}

// named3 returns the short text for up to three letters, the full one for four and the narrow one for five.
func named3(count int, short, full, narrow string) (string, bool) {
	switch {
	case count <= 3:
		return short, true
	case count == 4:
		return full, true
	default:
		return narrow, count == 5
	}
}

func yearText(year, count int) (string, bool) {
	switch {
	case count == 2:
		return fmt.Sprintf("%02d", year%100), true
	default:
		return fmt.Sprintf("%0*d", count, year), count <= 19
	}
}

// weekOf returns the week and the year it belongs to. The first week is the one with January 1st, and it starts on Sunday.
func weekOf(now time.Time) (year, week int) {
	saturday := now.AddDate(0, 0, int(time.Saturday-now.Weekday()))
	if saturday.Year() != now.Year() {
		return saturday.Year(), 1
	}
	return now.Year(), weekNumber(now, now.YearDay())
}

// weekNumber returns the week of a month or year, of which now is the given day.
func weekNumber(now time.Time, day int) int { return (day+int(time.Saturday-now.Weekday())-1)/7 + 1 }
