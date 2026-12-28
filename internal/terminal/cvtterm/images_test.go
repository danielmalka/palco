package cvtterm

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Palco shows no images: cvt may not promise, answer or draw them.
func TestActsAsATerminalWithoutImages(t *testing.T) {
	const da1 = "\x1b[?62;1;22;28c" // cvt's, without 4 (sixel)
	for name, tc := range map[string]struct{ in, reply string }{
		"kitty query":         {"\x1b_Gi=1,a=q,s=1,v=1,f=24;AAAA\x1b\\", ""},
		"kitty upload":        {"\x1b_Gi=1,a=T,s=1,v=1,f=24;AAAA\x1b\\", ""},
		"kitty bad payload":   {"\x1b_Gi=1,a=T,f=24;!!!\x1b\\", ""},
		"sixel":               {"\x1bPq#0;2;0;0;0#0~-~-~-~-~-~-~-~\x1b\\", ""},
		"sixel display mode":  {"\x1b[?80h\x1bPq#0~~~~\x1b\\\x1b[?80$p", "\x1b[?80;0$y"},
		"sixel registers":     {"\x1b[?1;1;0S", "\x1b[?1;3;0S"},
		"sixel geometry":      {"\x1b[?2;1;0S", "\x1b[?2;3;0S"},
		"status report":       {"\x1b[5n", "\x1b[0n"},
		"primary, attributes": {"\x1b[c", da1},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, 10, 3)
			// The mark comes right after the reply: nothing else was sent.
			h.write(tc.in + "\x1b[6n")
			h.expect(tc.reply + "\x1b[1;1R")
			h.wantText(10, "", "", "")
		})
	}
}

// A file the output names is not opened, and no late reply is left behind.
func TestNamedImageFileIsNotOpened(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tty-graphics-protocol")
	if err := os.WriteFile(path, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	watch, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Close(watch) }()
	if _, err := syscall.InotifyAddWatch(watch, path, syscall.IN_OPEN|syscall.IN_DELETE_SELF); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, 10, 3)
	name := base64.StdEncoding.EncodeToString([]byte(path))
	for _, medium := range []string{"f", "t"} {
		for _, action := range []string{"q", "T"} {
			h.write("\x1b_Gi=1,a=" + action + ",s=1,v=1,f=24,t=" + medium + ";" + name + "\x1b\\")
		}
	}
	time.Sleep(200 * time.Millisecond) // a check would run on its own goroutine
	if n, err := syscall.Read(watch, make([]byte, 4096)); err != syscall.EAGAIN {
		t.Errorf("the file was touched: %d bytes of events, %v", n, err)
	}
	h.write("\x1b[5n")
	h.expect("\x1b[0n")
}
