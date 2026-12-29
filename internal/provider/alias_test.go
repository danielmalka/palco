package provider

import (
	"errors"
	"slices"
	"testing"
)

func TestSplitAlias(t *testing.T) {
	for text, want := range map[string][]string{
		"claude":                         {"claude"},
		" claude  --model 'opus[1m]' \n": {"claude", "--model", "opus[1m]"},
		`claude --x "a; b | c" '$y' \$z`: {"claude", "--x", "a; b | c", "$y", "$z"},
		"claude ~/x ~ a~b a#b k=v":       {"claude", "/h/x", "/h", "a~b", "a#b", "k=v"},
		`\ls`:                            {"ls"},
		"":                               nil,
	} {
		got, err := SplitAlias(text, "/h")
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%q: %q, %v", text, got, err)
		}
	}
	for _, text := range []string{
		"a; b", "a | b", "a && b", "a &", "a $(b)", "a `b`", "a $HOME", `a "$HOME"`, "a \"`b`\"",
		"a > f", "a < f", "a 2>&1", "(a)", "A=1 a", "A+=1 a", `A="x" a`, "a\nb", "a \\\nb", "a *.go",
		"a f?", "a [ab]", "a {1,2}", "a # no", "=ls", "a ~root",
	} {
		if got, err := SplitAlias(text, "/h"); !errors.Is(err, ErrShellFeature) {
			t.Errorf("%q: %q, %v", text, got, err)
		}
	}
}
