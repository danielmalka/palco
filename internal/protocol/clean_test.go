package protocol

import "testing"

func TestCleanKeepsEmoji(t *testing.T) {
	for _, s := range []string{
		"👩\u200d💻", "👨\u200d👩\u200d👧", "❤\ufe0f", "👍🏽", "🇧🇷",
		"\U0001F3F4\U000E0067\U000E0062\U000E0073\U000E0063\U000E0074\U000E007F", // flag of Scotland
	} {
		if got := Clean(s); got != s {
			t.Errorf("%+q: %+q", s, got)
		}
	}
	// Direction marks mislead the reading of a name; tags outside a flag hide
	// text.
	for _, r := range "\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069\x1b\x07\n\u009b\U000E0067" {
		if got := Clean("a" + string(r) + "b"); got != "a?b" {
			t.Errorf("%+q: %+q", r, got)
		}
	}
}
