package explain

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// withComments is a line of about n bytes with quotes, and comments on lines of
// their own, the costliest to read around.
func withComments(n, comments int) string {
	var b strings.Builder
	for i := range comments {
		b.WriteString(`curl "http://x/?a=1" | grep 'b c' ; `)
		for b.Len() < (i+1)*n/comments-20 {
			b.WriteString(`x "y z" `)
		}
		b.WriteString("# it's\n")
	}
	return b.String()
}

// around is the worst case found: the comments first, each on its line, a long
// text with quotes, and one comment at its end, so that each level reads almost
// the whole line several times.
func around(n int) string {
	head, tail := strings.Repeat("# it's\n", maxComments+4), "# \"\n"
	body := strings.Repeat(`x "y z" | 'w' ; `, (n-len(head)-len(tail))/16)
	return head + body + tail
}

// Reading around comments costs many readings: past commentLimit it is not done,
// and the line is said to be too long to check.
func TestCommentsOfALongLine(t *testing.T) {
	long := dangerTexts[dTooLong]
	plain := strings.Repeat("a ", commentLimit/2+10)
	if got := Dangers(plain); slices.Contains(got, long) {
		t.Errorf("with no comment: %v", got)
	}
	if got := Dangers(plain + "# nota"); !slices.Contains(got, long) {
		t.Errorf("with a comment: %v", got)
	}
	if got := Dangers(withComments(commentLimit-200, 20)); slices.Contains(got, long) {
		t.Errorf("under the limit: %v", got)
	}
	for _, line := range []string{withComments(commentLimit-200, 20), around(commentLimit - 20), withComments(64<<10, 20), around(64 << 10)} {
		start := time.Now()
		Dangers(line)
		took := time.Since(start)
		t.Logf("%d bytes in %v", len(line), took)
		// Far above what it takes, for a slow machine under the race detector.
		if took > 2*time.Second {
			t.Errorf("%d bytes took %v", len(line), took)
		}
	}
}
