package karigar

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Times are wall-clock "YYYY-MM-DDTHH:MM" strings, as an HTML datetime-local
// input gives them. That form sorts as text, and India has no daylight saving,
// so no zone is stored.
const (
	stampLayout  = "2006-01-02T15:04"
	recordLayout = "2006-01-02T15:04:05"
)

func parseStamp(s string) (time.Time, error) {
	t, err := time.Parse(stampLayout, strings.TrimSpace(s))
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a date and time", s)
	}
	if t.Year() < 1980 {
		return time.Time{}, fmt.Errorf("%s is too far back: check the year", showStamp(t.Format(stampLayout)))
	}
	return t, nil
}

func showStamp(s string) string { return strings.Replace(s, "T", " ", 1) }

// wall drops the zone from a clock reading, so it compares with stored stamps.
func wall(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
}

// Weights are whole milligrams. Fineness is in hundredths of a part per
// thousand, so 916.67 is 91667 and pure metal is 100000. A wastage is in
// thousandths of a percent, so 2.5% is 2500. Nothing passes through a float.
const (
	Pure       = 100_000
	maxWeight  = 100_000_000 // 100 kg on one line keeps every sum far inside int64
	hundredPct = 100_000
)

var plainNumber = regexp.MustCompile(`^(\d{1,9})(?:\.(\d+))?$`)

// parseDecimal reads a plain number to a fixed count of decimals. A comma is
// refused: 12,345 could be twelve grams or twelve kilos.
func parseDecimal(s, what string, decimals int) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("enter %s", what)
	}
	m := plainNumber.FindStringSubmatch(s)
	if m == nil {
		return 0, fmt.Errorf("%s: %q is not a plain number. Use a point for decimals and no commas or units", what, s)
	}
	if len(m[2]) > decimals {
		return 0, fmt.Errorf("%s: %q has more than %d decimals", what, s, decimals)
	}
	return strconv.ParseInt(m[1]+m[2]+strings.Repeat("0", decimals-len(m[2])), 10, 64)
}

func parseWeight(s, what string) (int64, error) {
	mg, err := parseDecimal(s, what, 3)
	if err == nil && mg > maxWeight {
		err = fmt.Errorf("%s: %s g is over 100 kg. Weights are in grams", what, s)
	}
	return mg, err
}

// parseFineness refuses what looks like carats or a percentage: 22 read as 22
// parts in 1000 would make nearly all the gold vanish.
func parseFineness(s string) (int64, error) {
	f, err := parseDecimal(s, "the purity", 2)
	switch {
	case err != nil:
		return 0, err
	case f <= 2400:
		return 0, fmt.Errorf("the purity %s looks like carats. Enter parts in 1000: 22 carat is 916 or 916.67, as you agreed with the karigar", s)
	case f <= 10_000:
		return 0, fmt.Errorf("the purity %s looks like a percentage. Enter parts in 1000: 91.6%% is 916. Metal of 100 parts or less should be melted and tested first", s)
	case f > Pure:
		return 0, fmt.Errorf("the purity %s is more than 1000 parts in 1000", s)
	}
	return f, nil
}

// divRound divides rounding half up. Both arguments are never negative.
func divRound(a, b int64) int64 { return (a + b/2) / b }

func trimZeros(whole, part int64, width int) string {
	s := strings.TrimRight(fmt.Sprintf("%d.%0*d", whole, width, part), "0")
	return strings.TrimSuffix(s, ".")
}

func showFineness(f int64) string { return trimZeros(f/100, f%100, 2) }
func showPercent(p int64) string  { return trimZeros(p/1000, p%1000, 3) + "%" }

// Grams writes milligrams as grams, always to three decimals.
func Grams(mg int64) string {
	sign := ""
	if mg < 0 {
		sign, mg = "-", -mg
	}
	return fmt.Sprintf("%s%d.%03d", sign, mg/1000, mg%1000)
}

func tidy(s string) string { return strings.Join(strings.Fields(s), " ") }

// same compares names with case, spaces and punctuation taken out, so "R. Kumar"
// and "R Kumar", or "J-1" and "j 1", are one thing and not two.
func same(a, b string) bool { x := squash(a); return x != "" && x == squash(b) }

func squash(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}
