package platform

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Where the programs that tell the owner are. The paths are whole: a detached
// process has no PATH. A test puts fakes in their place.
var (
	PowerShell = "/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe"
	// WSLInterop is the socket of the init of the distribution. The one in the
	// environment of a window goes with its terminal.
	WSLInterop   = "/run/WSL/1_interop"
	NotifySend   = "/usr/bin/notify-send"
	SoundPlayers = [][]string{
		{"/usr/bin/canberra-gtk-play", "-i", "message"},
		{"/usr/bin/paplay", "/usr/share/sounds/freedesktop/stereo/message.oga"},
	}
)

// notifyWithin bounds a warning; a test changes it.
var notifyWithin = 20 * time.Second

// ErrNoNotifier is that nothing on this system can warn.
var ErrNoNotifier = errors.New("no program to warn with")

// The scripts are fixed: what they show comes on their standard input, so no
// name of a project is ever read as code. The application is PowerShell's own,
// which Windows already knows: nothing is installed or registered.
const (
	toastScript = `$ErrorActionPreference='Stop';` +
		`$body=(New-Object IO.StreamReader([Console]::OpenStandardInput(),[Text.Encoding]::UTF8)).ReadToEnd();` +
		`$null=[Windows.UI.Notifications.ToastNotificationManager,Windows.UI.Notifications,ContentType=WindowsRuntime];` +
		`$n=[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe');` +
		`if($n.Setting -ne 'Enabled'){exit 3};` +
		`$x=[Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02);` +
		`$t=$x.GetElementsByTagName('text');` +
		`$null=$t.Item(0).AppendChild($x.CreateTextNode('Palco'));` +
		`$null=$t.Item(1).AppendChild($x.CreateTextNode($body));` +
		`$n.Show([Windows.UI.Notifications.ToastNotification]::new($x));` +
		`Start-Sleep -Milliseconds 500`
	soundScript = `$ErrorActionPreference='Stop';[System.Media.SystemSounds]::Asterisk.Play();Start-Sleep -Milliseconds 1000`
)

// Notify shows a notification of the system with body.
func Notify(body string) error {
	switch {
	case present(PowerShell):
		return powershell(toastScript, body)
	case present(NotifySend):
		// The body of a notification may be read as markup, and its escapes too.
		body = strings.NewReplacer(`\`, `\\`, "&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(body)
		return warnWith(desktopEnv(), "", NotifySend, "--app-name=Palco", "--", "Palco", body)
	}
	return ErrNoNotifier
}

// Sound plays one short sound of the system.
func Sound() error {
	if present(PowerShell) {
		return powershell(soundScript, "")
	}
	err := ErrNoNotifier
	for _, p := range SoundPlayers {
		if present(p[0]) {
			if err = warnWith(desktopEnv(), "", p[0], p[1:]...); err == nil {
				return nil
			}
		}
	}
	return err
}

func present(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func powershell(script, input string) error {
	env := os.Environ()
	if _, err := os.Stat(WSLInterop); err == nil {
		env = append(env, "WSL_INTEROP="+WSLInterop) // the last one wins
	}
	run := func() error {
		return warnWith(env, input, PowerShell, "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	}
	// The first call into Windows after a while may fail on its own.
	err := run()
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		err = run()
	}
	return err
}

// desktopEnv adds where the session bus of the user is, which a detached process
// was not given.
func desktopEnv() []string {
	env := os.Environ()
	dir := "/run/user/" + strconv.Itoa(os.Getuid())
	add := func(name, value string) {
		if !slices.ContainsFunc(env, func(v string) bool { return strings.HasPrefix(v, name+"=") }) {
			env = append(env, name+"="+value)
		}
	}
	add("XDG_RUNTIME_DIR", dir)
	add("DBUS_SESSION_BUS_ADDRESS", "unix:path="+dir+"/bus")
	return env
}

// running are the groups of the warnings on their way; stopped, that no other
// starts.
var running struct {
	sync.Mutex
	groups  map[int]bool
	stopped bool
}

// StopWarnings kills what is warning and starts no other, without waiting. It is
// for a process that leaves.
func StopWarnings() {
	running.Lock()
	defer running.Unlock()
	running.stopped = true
	for group := range running.groups {
		_ = syscall.Kill(-group, syscall.SIGKILL)
	}
}

// start starts cmd and notes its group, until the function it returns is called.
func start(cmd *exec.Cmd) (func(), error) {
	running.Lock()
	defer running.Unlock()
	if running.stopped {
		return nil, errors.New("the process is leaving")
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	if running.groups == nil {
		running.groups = map[int]bool{}
	}
	group := cmd.Process.Pid
	running.groups[group] = true
	return func() {
		running.Lock()
		defer running.Unlock()
		delete(running.groups, group)
	}, nil
}

// warnWith runs a program with input on its standard input, for at most
// notifyWithin, after which it and what it started are killed.
func warnWith(env []string, input, path string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), notifyWithin)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir, cmd.Env = "/", env
	cmd.Stdin = strings.NewReader(input)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 100 * time.Millisecond
	done, err := start(cmd)
	if err != nil {
		return err
	}
	err = cmd.Wait()
	done()
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, exec.ErrWaitDelay):
		return nil // it ended well and left something holding a pipe
	}
	return err
}
