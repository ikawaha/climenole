package present

import (
	"bufio"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// textLang is the language a text is written in, as far as a voice goes:
// "ja" when it has kana or kanji, "en" when it has Latin letters and none
// of those, and "" when it has neither.
func textLang(text string) string {
	latin := false
	for _, r := range text {
		switch {
		case unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Han):
			return "ja"
		case unicode.In(r, unicode.Latin):
			latin = true
		}
	}
	if latin {
		return "en"
	}
	return ""
}

// preferredVoices are the voices of a language chosen first, the ones that
// read plainly; the novelty voices (Bells, Bubbles, ...) are never chosen.
var preferredVoices = map[string][]string{
	"en": {"Samantha", "Alex", "Ava", "Allison", "Tom", "Daniel", "Karen"},
	"ja": {"Kyoko", "Otoya"},
}

// voiceLine is a line of `say -v ?`: the name, which may have spaces and
// parentheses, then the locale.
var voiceLine = regexp.MustCompile(`^(.+?)\s+([a-z]{2,3})_[A-Za-z0-9]+\s+#`)

// voiceFor is the voice to read text of lang in, from the list of `say -v ?`;
// "" when none of preferredVoices is there.
func voiceFor(list, lang string) string {
	have := map[string]bool{}
	sc := bufio.NewScanner(strings.NewReader(list))
	for sc.Scan() {
		if m := voiceLine.FindStringSubmatch(sc.Text()); m != nil && m[2] == lang {
			// "Kyoko (日本語（日本）)" is named Kyoko.
			name, _, _ := strings.Cut(m[1], " (")
			have[strings.TrimSpace(name)] = true
		}
	}
	if i := slices.IndexFunc(preferredVoices[lang], func(v string) bool { return have[v] }); i >= 0 {
		return preferredVoices[lang][i]
	}
	return ""
}

// langOf is the language of a locale such as "ja-JP" or "en_US.UTF-8".
func langOf(locale string) string {
	l, _, _ := strings.Cut(locale, "-")
	l, _, _ = strings.Cut(l, "_")
	l, _, _ = strings.Cut(l, ".")
	return strings.ToLower(strings.TrimSpace(l))
}
