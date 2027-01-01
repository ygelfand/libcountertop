package voice

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type french struct{}

var hourMark = regexp.MustCompile(`(\d)h`)

var frenchUnits = map[string]int{
	"zéro": 0, "zero": 0, "un": 1, "une": 1, "deux": 2, "trois": 3, "quatre": 4, "cinq": 5,
	"six": 6, "sept": 7, "huit": 8, "neuf": 9, "dix": 10, "onze": 11, "douze": 12,
	"treize": 13, "quatorze": 14, "quinze": 15, "seize": 16,
}

var frenchTens = map[string]int{
	"vingt": 20, "trente": 30, "quarante": 40, "cinquante": 50, "soixante": 60,
	"septante": 70, "huitante": 80, "nonante": 90,
}

var frenchPeriods = map[string]period{
	"am":              am,
	"pm":              pm,
	"du matin":        morning,
	"de l'après midi": afternoon,
	"de l'apres midi": afternoon,
	"du soir":         afternoon,
	"de la nuit":      night,
}

var frenchDays = map[string]time.Weekday{}

func init() {
	for d, names := range map[time.Weekday][]string{
		time.Sunday:    {"dimanche", "dim"},
		time.Monday:    {"lundi", "lun"},
		time.Tuesday:   {"mardi", "mar"},
		time.Wednesday: {"mercredi", "mer"},
		time.Thursday:  {"jeudi", "jeu"},
		time.Friday:    {"vendredi", "ven"},
		time.Saturday:  {"samedi", "sam"},
	} {
		frenchDays[names[0]] = d
		frenchDays[names[0]+"s"] = d
		frenchDays[names[1]] = d
	}
}

func frenchText(text string) string {
	text = strings.ReplaceAll(strings.ToLower(text), "’", "'")
	return hyphenated.ReplaceAllString(text, "$1 $2")
}

func (french) Numbers(words []string) []string {
	out := make([]string, 0, len(words))
	for i := 0; i < len(words); {
		n, used := frenchNumber(words[i:])
		if used == 0 || (used == 1 && n == 1) {
			out = append(out, words[i])
			i++
			continue
		}
		out = append(out, strconv.Itoa(n))
		i += used
	}
	return out
}

func frenchNumber(words []string) (value, used int) {
	if words[0] == "cent" || words[0] == "cents" {
		value, used = 100, 1
	} else {
		value, used = frenchBelowHundred(words)
		if used == 0 {
			return 0, 0
		}
		if used < len(words) && (words[used] == "cent" || words[used] == "cents") &&
			value >= 2 && value <= 9 {
			value, used = value*100, used+1
		} else {
			return value, used
		}
	}
	if used < len(words) {
		if rest, n := frenchBelowHundred(words[used:]); n > 0 {
			value, used = value+rest, used+n
		}
	}
	return value, used
}

func frenchBelowHundred(words []string) (value, used int) {
	base, ok := frenchTens[words[0]]
	i := 1
	if !ok && len(words) > 1 && words[0] == "quatre" &&
		(words[1] == "vingt" || words[1] == "vingts") {
		base, i, ok = 80, 2, true
	}
	if !ok {
		return frenchTeen(words)
	}
	rest := words[i:]
	if len(rest) > 1 && rest[0] == "et" {
		u, ok := frenchUnits[rest[1]]
		if ok && (u == 1 || (u == 11 && base == 60)) {
			return base + u, i + 2
		}
	}
	if len(rest) > 0 {
		u, n := frenchTeen(rest)
		if n > 0 && u > 0 && (u < 10 || base == 60 || base == 80) {
			return base + u, i + n
		}
	}
	return base, i
}

func frenchTeen(words []string) (value, used int) {
	u, ok := frenchUnits[words[0]]
	if !ok {
		return 0, 0
	}
	if u == 10 && len(words) > 1 {
		if v := frenchUnits[words[1]]; v >= 7 && v <= 9 {
			return 10 + v, 2
		}
	}
	return u, 1
}

func (f french) Clock(text string) (int, int, bool) {
	text = hourMark.ReplaceAllString(frenchText(text), "$1 h ")
	w := dropLeading(fields(text), "à", "a", "pour", "vers", "de", "des", "du")
	var s spoken
	w, s.at = trailingPeriod(w, frenchPeriods)
	w = f.Numbers(w)
	for i, word := range w {
		switch word {
		case "midi":
			w[i] = "12"
		case "minuit":
			w[i] = "0"
		case "un", "une":
			w[i] = "1"
		}
	}
	w = slices.DeleteFunc(w, func(x string) bool {
		return slices.Contains([]string{"heure", "heures", "h", "minute", "minutes", "le"}, x)
	})
	if len(w) == 3 && (w[1] == "et" || w[1] == "moins") {
		h, okh := digits(w[0])
		var m int
		okm := true
		switch w[2] {
		case "demie", "demi":
			m = 30
		case "quart":
			m = 15
		default:
			m, okm = digits(w[2])
		}
		if !okh || !okm {
			return 0, 0, false
		}
		s.hour, s.set = h, true
		if w[1] == "moins" {
			s.adjust = -m
		} else {
			s.minute = m
		}
		return s.resolve()
	}
	s.hour, s.minute, s.set = clockTokens(w)
	return s.resolve()
}

func (french) Days(text string) ([]time.Weekday, bool) {
	w := dropLeading(
		fields(frenchText(text)),
		"tous", "chaque", "pendant", "les", "le", "la", "en", "du", "de", "au",
	)
	switch strings.Join(w, " ") {
	case "jour", "jours":
		return everyDay, true
	case "semaine",
		"jour de semaine",
		"jours de semaine",
		"jours de la semaine",
		"jours ouvrés",
		"jours ouvrables":
		return workDays, true
	case "week end", "week ends", "weekend", "weekends", "fin de semaine", "fins de semaine":
		return weekend, true
	}
	if len(w) == 3 && (w[1] == "au" || w[1] == "à") {
		from, okf := frenchDays[w[0]]
		to, okt := frenchDays[w[2]]
		if okf && okt {
			return dayRange(from, to), true
		}
	}
	return dayList(w, frenchDays, []string{"et", "le", "les"})
}

func (french) Articles() []string { return []string{"le", "la", "les", "l'"} }

func (french) Connectors() []string { return []string{"sur", "dans"} }

func (french) Next() []string { return []string{"prochaine", "prochain"} }
