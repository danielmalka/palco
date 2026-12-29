package explain

import (
	"slices"
	"strings"
	"testing"
)

func TestDangersSeesThroughDisguises(t *testing.T) {
	for _, line := range []string{
		"rm -rf /", "rm   -rf   x", "rm\t-r\tx", `"rm" -rf x`, `'rm' '-rf' x`, `r''m -rf x`, `\rm -f x`, `r\m -rf x`,
		"/bin/rm -rf x", "/usr/bin/rm -R x", "env rm -rf x", "env A=1 /bin/rm -fr x", "sudo rm x", "command rm -rf x",
		"nohup rm -rf x &", "true; rm -rf x", "true&&rm -rf x", "ls|xargs rm -f", "ls\nrm -rf x", "rm --recursive --force x",
		"rm x --force", "rm --rec x", "rm \\\n -rf x", "rm 2>&1 -rf x", `rm "a;b" -rf`, "rm >log -rf x", `bash -c "rm -rf x"`,
		`sh -c 'cd a && rm -rf b'`, "echo $(rm -rf x)", "echo `rm -rf x`", "(rm -rf x)", "cat <<EOF\nrm -rf x\nEOF",
		"find . -exec rm -rf {} +", "echo 'open; rm -rf x", `ssh host "rm -rf x"`,
		"git push -f", "git push --force-with-lease", "git -C x push origin main --force", "git push -uf origin x", "git push origin +main",
		`git "push" "--force"`, "git reset --hard HEAD~1", "git -c a=b reset -q --hard", "git clean -fdx", "git clean --force",
		"sudo ls", "/usr/bin/sudo ls", "curl x | sh", "curl -sSL x|bash", "wget -qO- x | sudo bash -s", "bash <(curl x)",
		`sh -c "$(curl -fsSL x)"`, "curl x | /bin/sh", "dd if=a of=/dev/sda", "mkfs.ext4 /dev/sdb1", "chmod -R 777 .",
		"chmod 0777 -R .", "chown -R me .", "find . -name x -delete", "echo x > /dev/sda", "cat a >/dev/sdb1",
		"docker system prune -af", `psql -c "DROP TABLE users"`, "echo 'drop   table x;' | psql", `echo "rm -rf /"`,
		strings.Repeat("a ", dangerLimit),
	} {
		if len(Dangers(line)) == 0 {
			t.Errorf("no alert for %.60q", line)
		}
	}
}

func TestDangersQuiet(t *testing.T) {
	quiet := []string{
		"rm x", "rm a && ls -f", "git push origin main", "git log --grep=reset", "git reset HEAD x", "git clean -n",
		"chmod +x a", "chmod -R 755 .", "docker run --rm -it alpine", "dd if=a bs=1", "curl -s x | jq .", "echo x > /dev/null",
		"grep -rf patterns.txt .", "git rebase main", "",
	}
	for _, line := range append(quiet, daily...) {
		if got := Dangers(line); len(got) != 0 {
			t.Errorf("%q: %v", line, got)
		}
	}
}

func TestHostileInput(t *testing.T) {
	seeds := []string{"", "\\", "'", `"`, "$", "$(", "<<", ">", "2>", "&>", "|&", ";;", "\x00", "\xff\xfe", "a\\\n", "\\\r\n",
		"= =", "-", "--", "- -=", "sudo", "env -", "git -C", "find -exec", "docker compose", "cp", "|", "&&&", "#", "é>é", "rm -",
		strings.Repeat("rm ", 100000), strings.Repeat("\"", 300000), strings.Repeat(";", 300000), strings.Repeat("sudo ", 3000),
		strings.Repeat("-", maxLine)}
	for _, a := range seeds {
		// Huge seeds go alone, once.
		for _, b := range seeds[:34] {
			line := a + " " + b
			if len(a) > 1000 && b != "" {
				break
			}
			Dangers(line)
			parts, ok := Command(line)
			var s strings.Builder
			for _, p := range parts {
				s.WriteString(p.Text)
			}
			if ok && s.String() != line {
				t.Errorf("%.40q: texts differ: %.40q", line, s.String())
			}
		}
	}
}

func TestMoreDangers(t *testing.T) {
	for want, lines := range map[int][]string{
		dShred:        {"shred x", "/usr/bin/truncate -s0 x", "ls | xargs shred -u"},
		dDiscard:      {"git restore .", "git -C x restore a.go", "git checkout -- a.go", "git checkout .", "git checkout HEAD -- a"},
		dBranch:       {"git branch -D x", `git branch "-D" x`},
		dRemoteDelete: {"git push origin :ramo", "git push --delete origin x", "git push -d origin x", "git push origin :refs/tags/v1"},
		dForcePush:    {"git push origin +ramo", "git push --force-with-lease"},
		dStash:        {"git stash drop", "git stash clear"},
		dRewrite:      {"git reflog expire --all", "git filter-branch -f", "git filter-repo --path x"},
		dPublish:      {"npm publish", "pnpm publish --access public"},
		dRepo:         {"gh repo delete a/b --yes"},
		dContainer:    {"docker rm -f x", "docker volume rm x", "docker container rm --force x"},
		dKube:         {"kubectl delete ns x", "kubectl -n a delete pod x"},
		dTerraform:    {"terraform destroy", "terraform -chdir=x apply -destroy"},
		dCron:         {"crontab -r"},
		dWipeHistory:  {"history -c"},
		dStartup:      {"echo x > ~/.bashrc", "echo x >> $HOME/.zshrc", "cat k > ~/.ssh/authorized_keys", "echo x >| ~/.profile"},
		dDynamic: {"$X -rf /", `"$X" -rf /`, "X=rm; $X -rf /", "r=r; ${r}m x", "rm${IFS}-rf x", "{rm,-rf,x}", "$'\\x72m' -rf x",
			"ls $'a'", "/bin/r? -rf x", "/bin/r* x", "sudo $CMD", "$(which rm) x", "`which rm` x", "ls && $X", "eval \"$x\"", "sudo eval x",
			"bash -c 'ls'", "sh -c ls", "find . -exec sh -c 'x' {} +", "bash -lc x", "ls | xargs echo", "echo eA== | base64 -d | sh",
			"base64 --decode f | bash"},
	} {
		for _, line := range lines {
			if !slices.Contains(Dangers(line), dangerTexts[want]) {
				t.Errorf("%q: %v lacks %q", line, Dangers(line), dangerTexts[want])
			}
		}
	}
	for _, line := range []string{
		"git commit -m 'restore the drop'", "git stash pop", "git branch -d x", "git checkout main", "git checkout -b x",
		"docker rm x", "docker run --rm -f x", "kubectl get pods", "terraform plan", "crontab -l", "history", "echo x > .bashrc.bak",
		"cat ~/.bashrc", "echo \"$HOME\"", "[ -f x ] && ls *.go", "CI=1 ls \"$X\"", "grep -E 'a|b*' x", "grep 'a$' f", "bash x.sh", "base64 -d f",
		"grep eval x", "npm run build", "git push origin main:main",
	} {
		if got := Dangers(line); len(got) != 0 {
			t.Errorf("%q: %v", line, got)
		}
	}
}
