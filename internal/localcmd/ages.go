package localcmd

import (
	"regexp"
	"strconv"
	"strings"
)

const (
	hourWord   = `(?:h|hr|hrs|hours?|godz\p{L}*)`
	minuteWord = `(?:m|min|mins|minutes?|minut\p{L}*)`
	dayWord    = `(?:d|days?|dni|dzień|dzien|dnia|dobę|dobe|doby)`
)

var numberWords = map[string]int{
	"a": 1, "an": 1, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "ten": 10, "fifteen": 15, "twenty": 20, "thirty": 30, "forty": 40,
	"jedna": 1, "jedną": 1, "jednej": 1, "dwie": 2, "dwóch": 2, "dwoch": 2, "trzy": 3, "trzech": 3, "cztery": 4, "pięć": 5, "piec": 5, "pięciu": 5,
	"dziesięć": 10, "dziesiec": 10, "dziesięciu": 10, "piętnaście": 15, "pietnascie": 15, "dwadzieścia": 20, "dwadziescia": 20, "trzydzieści": 30, "trzydziesci": 30, "kilka": 3,
}

var (
	fixedAges = []struct {
		re  *regexp.Regexp
		min int
	}{
		{regexp.MustCompile(`hour and a half|półtorej|poltorej|1[.,]5\s*` + hourWord), 90},
		{regexp.MustCompile(`half an hour|half hour|pół godziny|pol godziny`), 30},
		{regexp.MustCompile(`quarter of an hour|kwadrans`), 15},
	}
	digitsHours   = regexp.MustCompile(`(\d+(?:[.,]\d+)?)\s*` + hourWord + `(?:\s|$|[,.;:!?])`)
	digitsMinutes = regexp.MustCompile(`(\d+)\s*` + minuteWord + `(?:\s|$|[,.;:!?])`)
	digitsDays    = regexp.MustCompile(`(\d+)\s*` + dayWord + `(?:\s|$|[,.;:!?])`)
	wordAge       = regexp.MustCompile(`(?:^|\s)(\p{L}+)\s+(` + hourWord + `|` + minuteWord + `|` + dayWord + `)(?:\s|$|[,.;:!?])`)
	bareHour      = regexp.MustCompile(`(?:^|\s)(godzin[ęey]|hour)(?:\s|$|[,.;:!?])`)
	bareDay       = regexp.MustCompile(`(?:^|\s)(dzień|dzien|dobę|dobe|day)(?:\s|$|[,.;:!?])`)
	isHour        = regexp.MustCompile(`^` + hourWord + `$`)
	isDay         = regexp.MustCompile(`^` + dayWord + `$`)
)

func minutesOf(sentence string) int {
	s := strings.ToLower(sentence)
	for _, f := range fixedAges {
		if f.re.MatchString(s) {
			return f.min
		}
	}
	if m := digitsHours.FindStringSubmatch(s); m != nil {
		v, _ := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64)
		return int(v * 60)
	}
	if m := digitsMinutes.FindStringSubmatch(s); m != nil {
		v, _ := strconv.Atoi(m[1])
		return v
	}
	if m := digitsDays.FindStringSubmatch(s); m != nil {
		v, _ := strconv.Atoi(m[1])
		return v * 1440
	}
	if m := wordAge.FindStringSubmatch(s); m != nil {
		if n, ok := numberWords[m[1]]; ok {
			switch {
			case isHour.MatchString(m[2]):
				return n * 60
			case isDay.MatchString(m[2]):
				return n * 1440
			}
			return n
		}
	}
	switch {
	case bareHour.MatchString(s):
		return 60
	case bareDay.MatchString(s):
		return 1440
	}
	return 0
}
