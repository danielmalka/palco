package explain

import (
	"regexp"
	"slices"
	"strings"
)

// dangerLimit is how much of a line is searched for danger.
const dangerLimit = 512 << 10

// The fixed list of dangers, in the order they are shown.
const (
	dRemove = iota
	dForcePush
	dResetHard
	dClean
	dSudo
	dDownload
	dDisk
	dFormat
	dChmod
	dChown
	dFind
	dPrune
	dDrop
	dTooLong
	dShred
	dDiscard
	dBranch
	dRemoteDelete
	dStash
	dRewrite
	dPublish
	dRepo
	dContainer
	dKube
	dTerraform
	dCron
	dWipeHistory
	dStartup
	dDynamic
	dPath
	dGitRun
	dNet
	dVar
	dFindActs
	dCount
)

var dangerTexts = [dCount]string{
	dRemove:    "apaga arquivos sem volta (rm -r ou -f)",
	dForcePush: "reescreve o histórico no servidor (git push --force)",
	dResetHard: "descarta mudanças que não foram salvas (git reset --hard)",
	dClean:     "apaga arquivos fora do controle de versão (git clean -f)",
	dSudo:      "roda como administrador do computador (sudo)",
	dDownload:  "usa download e interpretador juntos: pode rodar o que baixou",
	dDisk:      "grava direto num disco ou destino, por cima (dd ou /dev)",
	dFormat:    "formata um disco e apaga o que há nele (mkfs)",
	dChmod:     "libera tudo para qualquer usuário (chmod -R 777)",
	dChown:     "troca o dono de muitos arquivos (chown -R)",
	dFind:      "apaga tudo que a busca encontrar (find -delete)",
	dPrune:     "apaga dados do Docker que não estão em uso",
	dDrop:      "apaga uma tabela do banco de dados (DROP TABLE)",
	dTooLong:   "comando longo demais: não procurei perigos nele todo",

	dShred:        "destrói o conteúdo de arquivos (shred, truncate)",
	dDiscard:      "descarta mudanças não salvas (git restore, checkout)",
	dBranch:       "apaga um ramo mesmo sem juntar (git branch -D)",
	dRemoteDelete: "apaga ramo ou etiqueta no servidor (git push)",
	dStash:        "apaga mudanças guardadas (git stash drop ou clear)",
	dRewrite:      "apaga ou reescreve o histórico do git",
	dPublish:      "publica o pacote para outros baixarem (npm publish)",
	dRepo:         "apaga um repositório no GitHub (gh repo delete)",
	dContainer:    "apaga contêiner ou dados do Docker",
	dKube:         "apaga recursos do Kubernetes (kubectl delete)",
	dTerraform:    "destrói a infraestrutura (terraform destroy)",
	dCron:         "apaga todas as tarefas agendadas (crontab -r)",
	dWipeHistory:  "apaga o histórico do terminal (history -c)",
	dStartup:      "grava em ~/.ssh, /etc, início do shell ou ganchos do git",
	dDynamic:      "parte do comando só é conhecida quando ele roda",
	dPath:         "troca os programas ou bibliotecas usados (PATH, LD_*)",
	dGitRun:       "configura o git para rodar outro programa",
	dNet:          "abre conexão de rede pelo shell (/dev/tcp)",
	dVar:          "muda uma variável que pode trocar o que o programa faz",
	dFindActs:     "o find apaga, sobrescreve ou altera o que achar",
}

// Dangers searches the raw line for a fixed list of patterns. An empty result
// does not say that the command is safe.
func Dangers(line string) []string {
	var found [dCount]bool
	if len(line) > dangerLimit {
		line, found[dTooLong] = line[:dangerLimit], true
	}
	read(line, &found)
	switch {
	case len(line) <= commentLimit:
		comments(line, &found, maxComments)
	case commented(line):
		found[dTooLong] = true // read as it is, and not around them
	}
	var out []string
	for i, ok := range found {
		if ok {
			out = append(out, dangerTexts[i])
		}
	}
	return out
}

// direct is the dangers of the line as it is, without the readings around what
// may be comments: enough to say which part to highlight, and cheap enough to
// ask once for each part.
func direct(line string) []string {
	var found [dCount]bool
	read(line, &found)
	var out []string
	for i, ok := range found {
		if ok {
			out = append(out, dangerTexts[i])
		}
	}
	return out
}

// maxComments is how many comments of a line are read around, one after
// another.
const maxComments = 16

// commentLimit is the longest line read around its comments: each comment costs
// readings of the whole, and this runs while the window waits.
const commentLimit = 4 << 10

// commented reports a "#" that starts a word.
func commented(line string) bool {
	for i := range len(line) {
		if line[i] == '#' && startsWord(line, i) {
			return true
		}
	}
	return false
}

// comments reads the line again around what may be a comment. Whether a "#" is
// one is not sure, so these readings only add to those of the line as it is:
// they never take an alert away.
func comments(line string, found *[dCount]bool, depth int) {
	first, last := -1, -1
	for i := range len(line) {
		if line[i] == '#' && startsWord(line, i) {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 || depth == 0 {
		return
	}
	// Taken out before the lines that end in "\" are joined: a comment ends at
	// its line, whatever is at the end of it.
	read(uncommented(line), found)
	read(line[:first], found)
	read(line[:last], found)
	if _, after, ok := strings.Cut(line[first:], "\n"); ok {
		read(after, found)
		comments(after, found, depth-1)
	}
}

// uncommented is the line without the comments a shell would see.
func uncommented(line string) string {
	var b strings.Builder
	var quote byte
	start := true // the next byte starts a word
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote == 0 && c == '#' && start:
			for i+1 < len(line) && line[i+1] != '\n' {
				i++
			}
			continue
		case c == '\\' && quote != '\'' && i+1 < len(line):
			b.WriteByte(c)
			i++
			b.WriteByte(line[i])
			// A joined line leaves what was before it.
			start = start && line[i] == '\n'
			continue
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		}
		start = quote == 0 && strings.IndexByte(" \t\n;&|()<>", c) >= 0
		b.WriteByte(c)
	}
	return b.String()
}

var unquote = strings.NewReplacer("'", "", `"`, "", `\`, "")

// read is one reading of a text for what is in the list.
func read(line string, found *[dCount]bool) {
	joined := strings.ReplaceAll(line, "\\\n", "")
	// Read twice: ignoring quotes reaches the text of bash -c "...", and
	// respecting them keeps rm "a;b" -rf in one piece. What is built at run time
	// is only looked for with quotes respected: the other reading would take a
	// pattern like "a|b*" for a program.
	quoted, open := loose(joined, true)
	plain, _ := loose(joined, false)
	// With a quote left open, or the text of a here document, the quotes may have
	// swallowed an assignment or an expansion: they are looked for without them.
	unsure := open || strings.Contains(joined, "<<")
	// "<" takes the word after it, which the readings drop: with one anywhere,
	// what seems to be the program of -exec may not be.
	redirected := strings.Contains(joined, "<")
	scan(plain, found, false, unsure, redirected)
	scan(quoted, found, true, true, redirected)
	found[dDynamic] = found[dDynamic] || expands(joined) || unsure && expands(unquote.Replace(joined))
}

// Programs that remove, overwrite or change permissions: what they are given
// must be read as written.
var destroyers = []string{"rm", "mv", "cp", "dd", "chmod", "chown", "find", "tee", "truncate", "shred", "install"}

// Programs that only read what they are given.
var readers = []string{"grep", "ls", "cat", "wc", "head", "tail", "file", "stat", "basename", "dirname"}

// Variables that change nothing of what runs.
var harmless = []string{"CI", "LANG", "TZ", "DEBUG", "NO_COLOR", "FORCE_COLOR", "NODE_ENV", "CGO_ENABLED", "GOOS", "GOARCH"}

// seen is what one command has shown so far.
type seen struct {
	rm, git, push, reset, clean, chmod, recursive, open, chown, find, dd, docker, system      bool
	gh, repo, npm, kubectl, terraform, crontab, history, shell, volume, remove, checkout, tee bool
	// destroys, copies: of the program; sets: its words may set variables.
	destroys, copies, curl, wget, sets, cp, sort bool
	// first: the next word is the program -exec runs; findRuns: it is not one
	// that only reads.
	first, findRuns bool
	dest            string // of a copy: its last word
	// sub is the git subcommand; value says the next word belongs to an option.
	sub   string
	value bool
	// running says the program of this command was already read.
	running bool
}

// Words after which the next word is still the program.
var prefixes = []string{"sudo", "doas", "env", "command", "nohup", "time", "exec", "if", "then", "else", "elif", "while", "until", "do", "!", "{"}

var startupFiles = []string{".bashrc", ".bash_profile", ".bash_login", ".bash_logout", ".profile", ".zshrc", ".zshenv", ".zprofile", ".zlogin", ".zlogout", "config.fish"}

var shells = []string{"sh", "bash", "zsh", "dash", "ksh", "fish"}

// Other programs that run what they are given; a version may follow the name.
var interpreters = []string{"python", "node", "perl", "ruby", "php"}

var (
	// An assignment that changes which programs run, or what they load.
	pathAssignment = regexp.MustCompile(`^(PATH|LD_PRELOAD|LD_LIBRARY_PATH|LD_AUDIT)\+?=`)
	// The variables and the settings of git that name a program it runs.
	gitAssignment = regexp.MustCompile(`^GIT_(EXTERNAL_DIFF|SSH|SSH_COMMAND|PAGER|EDITOR|SEQUENCE_EDITOR|ASKPASS|PROXY_COMMAND|EXEC_PATH|CONFIG[A-Z0-9_]*)=`)
	gitRunKey     = regexp.MustCompile(`(?i)^(core\.(pager|sshcommand|editor|hookspath|fsmonitor|askpass|gitproxy)|alias\..*|pager\..*|filter\..*|include(if)?\..*|sequence\.editor|diff\.(external|.*\.(command|textconv))|merge\..*\.driver|(diff|merge)tool\..*\.cmd|gpg\..*program|credential\..*helper|remote\..*\.(uploadpack|receivepack)|uploadpack\..*|protocol\..*)(=|$)`)
)

// protected reports a file whose content is obeyed: of the system, of ssh, of
// the start of a shell or a hook of git.
func protected(path string) bool {
	return path == "/etc" || strings.HasSuffix(path, "/.git/hooks") || strings.HasPrefix(path, "/etc/") || strings.Contains(path, ".ssh/") || strings.HasSuffix(path, "/.ssh") ||
		strings.Contains(path, ".git/hooks/") || slices.Contains(startupFiles, path[strings.LastIndexByte(path, '/')+1:]) ||
		path[strings.LastIndexByte(path, '/')+1:] == "authorized_keys"
}

// vars is that an assignment counts in this reading.
// redirected is that the line has a "<".
func scan(words []string, found *[dCount]bool, literal, vars, redirected bool) {
	var c seen
	var download, shell, decode, base64, piped bool
	mark := func(danger int, is bool) { found[danger] = found[danger] || is }
	prev, prevLower := "", ""
	done := func() {
		mark(dStartup, c.copies && protected(c.dest))
		mark(dDynamic, literal && c.cp && strings.ContainsAny(c.dest, "*?["))
	}
	defer done()
	for _, w := range words {
		if w == "|" { // until the next program
			piped = true
			continue
		}
		if w == ";" {
			done()
			c, prev = seen{}, w
			continue
		}
		name := w[strings.LastIndexByte(w, '/')+1:]
		// short reports a bundle of one-letter options holding any of the letters.
		short := func(letters string) bool {
			return len(w) > 1 && w[0] == '-' && w[1] != '-' && strings.ContainsAny(w[1:], letters)
		}
		// long accepts the abbreviations that GNU programs and git take.
		long := func(option string) bool { return len(w) > 3 && strings.HasPrefix(option, w) }
		force := short("f") || long("--force") || strings.HasPrefix(w, "--force")

		if (!c.running || c.sets) && prev != ">" && isAssignment(w) {
			variable, _, _ := strings.Cut(w, "=")
			variable = strings.TrimSuffix(variable, "+")
			// Inside quotes it is no assignment.
			mark(dVar, vars && !slices.Contains(harmless, variable) && !strings.HasPrefix(variable, "LC_") &&
				!pathAssignment.MatchString(w) && !gitAssignment.MatchString(w))
		}
		// Of what cp copies, a wildcard changes only which files; where it copies
		// to is another matter, see done.
		wild := strings.ContainsAny(w, "*?[")
		mark(dDynamic, literal && (c.destroys || c.push || c.reset || c.clean) && (strings.Contains(w, "$") || braces(w) || wild && !c.cp))
		// At the start of a word, a file named like an option is taken for one.
		mark(dDynamic, literal && c.cp && w != "" && strings.IndexByte("*?[", w[0]) >= 0)
		mark(dDynamic, literal && c.cp && wild && (prev == "-t" || prev == "--target-directory" ||
			strings.HasPrefix(w, "--target-directory=") || strings.HasPrefix(w, "-t")))
		switch {
		case prev == "-t" && c.copies, prev == "--target-directory" && c.copies,
			(c.curl || c.sort) && (prev == "--output" || strings.HasPrefix(prev, "-") && !strings.HasPrefix(prev, "--") && strings.HasSuffix(prev, "o")),
			c.wget && (prev == "--output-document" || strings.HasPrefix(prev, "-") && !strings.HasPrefix(prev, "--") && strings.HasSuffix(prev, "O")):
			mark(dStartup, protected(w))
		}
		for flag, is := range map[string]bool{"--target-directory=": c.copies, "--output=": c.curl || c.sort, "--output-document=": c.wget,
			"-o": c.curl || c.sort, "-O": c.wget} {
			if file, ok := strings.CutPrefix(w, flag); ok && is && file != "" {
				mark(dStartup, protected(file))
			}
		}
		// A number may be the channel of a redirection.
		if c.copies && prev != ">" && w != ">" && !strings.HasPrefix(w, "-") && !isNumber(w) {
			c.dest = w
		}
		if !c.running && prev != ">" && !isAssignment(w) && !slices.Contains(prefixes, name) && !strings.HasPrefix(w, "-") {
			c.running = true
			// A shell after a pipe runs what is written to it.
			mark(dDynamic, piped && slices.Contains(shells, name))
			piped = false
			mark(dDynamic, name == "eval" || literal && w != "[" && w != "[[" &&
				(strings.ContainsAny(w, "$`*?[") || strings.Contains(w, "{") && strings.Contains(w, ",")))
		}
		mark(dDynamic, literal && (strings.Contains(w, "$IFS") || strings.Contains(w, "${IFS") || strings.Contains(w, "$'")))
		mark(dDynamic, name == "xargs" || c.shell && short("c"))

		mark(dRemove, c.rm && (short("rRf") || long("--recursive") || long("--force")))
		mark(dForcePush, c.push && (force || long("--mirror") || len(w) > 1 && w[0] == '+'))
		mark(dRemoteDelete, c.push && (short("d") || long("--delete") || len(w) > 1 && w[0] == ':'))
		mark(dResetHard, c.reset && long("--hard"))
		mark(dClean, c.clean && force)
		c.recursive = c.recursive || (c.chmod || c.chown) && (short("R") || long("--recursive"))
		c.open = c.open || c.chmod && slices.Contains([]string{"777", "0777", "a+rwx", "ugo+rwx"}, w)
		mark(dChmod, c.recursive && c.open)
		mark(dChown, c.chown && c.recursive)
		mark(dFind, c.find && w == "-delete")
		// What find runs on each thing found, or writes on its own. Any word of
		// -exec that destroys counts, unless the program, its first word, only
		// reads: what stands before a program cannot all be known.
		mark(dFindActs, c.find && (strings.HasPrefix(w, "-fprint") || w == "-fls") ||
			c.findRuns && (slices.Contains(destroyers, name) || slices.Contains(shells, name) || name == "sed"))
		switch {
		case c.find && slices.Contains(execs, w):
			c.findRuns, c.first = false, true
		case c.first:
			c.findRuns, c.first = redirected || !slices.Contains(readers, w), false
			mark(dFindActs, c.findRuns && (slices.Contains(destroyers, name) || slices.Contains(shells, name) || name == "sed"))
		}
		mark(dDisk, c.dd && strings.HasPrefix(w, "of=") ||
			prev == ">" && (strings.HasPrefix(w, "/dev/sd") || strings.HasPrefix(w, "/dev/nvme")))
		mark(dStartup, (prev == ">" || c.tee && !strings.HasPrefix(w, "-")) && protected(w))
		mark(dNet, strings.Contains(w, "/dev/tcp/") || strings.Contains(w, "/dev/udp/"))
		mark(dPath, pathAssignment.MatchString(w))
		mark(dGitRun, gitAssignment.MatchString(w) || c.git && c.sub == "" &&
			(prev == "-c" && gitRunKey.MatchString(w) || strings.HasPrefix(w, "--config-env") || strings.HasPrefix(w, "--exec-path=")))
		mark(dPrune, c.system && w == "prune")
		mark(dContainer, c.volume && (w == "rm" || w == "prune") || c.remove && force)
		mark(dDiscard, c.sub == "restore" || c.sub == "checkout" && (w == "." || c.checkout))
		mark(dBranch, c.sub == "branch" && short("D"))
		mark(dStash, c.sub == "stash" && (w == "drop" || w == "clear"))
		mark(dRewrite, c.sub == "reflog" && (w == "expire" || w == "delete"))
		mark(dPublish, c.npm && w == "publish")
		mark(dRepo, c.repo && w == "delete")
		mark(dKube, c.kubectl && w == "delete")
		mark(dTerraform, c.terraform && (w == "destroy" || w == "-destroy" || w == "--destroy"))
		mark(dCron, c.crontab && short("r"))
		mark(dWipeHistory, c.history && short("c"))

		// The git subcommand is the first word that is not one of git's options.
		switch {
		case !c.git || c.sub != "":
		case c.value:
			c.value = false
		case w == "-C" || w == "-c" || w == "--git-dir" || w == "--work-tree":
			c.value = true
		case !strings.HasPrefix(w, "-"):
			c.sub = w
			mark(dDiscard, w == "restore")
			mark(dRewrite, w == "filter-branch" || w == "filter-repo")
		}
		c.checkout = c.checkout || c.sub == "checkout" && w == "--"

		c.rm = c.rm || name == "rm"
		c.git = c.git || name == "git"
		c.push = c.push || c.git && w == "push"
		c.reset = c.reset || c.git && w == "reset"
		c.clean = c.clean || c.git && w == "clean"
		c.chmod = c.chmod || name == "chmod"
		c.chown = c.chown || name == "chown"
		c.find = c.find || name == "find"
		c.dd = c.dd || name == "dd"
		c.docker = c.docker || name == "docker"
		c.system = c.system || c.docker && w == "system"
		c.volume = c.volume || c.docker && w == "volume"
		c.remove = c.remove || c.docker && w == "rm"
		c.gh = c.gh || name == "gh"
		c.repo = c.repo || c.gh && w == "repo"
		c.npm = c.npm || name == "npm" || name == "pnpm" || name == "yarn"
		c.kubectl = c.kubectl || name == "kubectl"
		c.terraform = c.terraform || name == "terraform"
		c.crontab = c.crontab || name == "crontab"
		c.history = c.history || name == "history"
		c.shell = c.shell || slices.Contains(shells, name)
		c.tee = c.tee || name == "tee"
		c.destroys = c.destroys || slices.Contains(destroyers, name)
		c.copies = c.copies || name == "cp" || name == "mv" || name == "install"
		c.cp = c.cp || name == "cp"
		c.curl = c.curl || name == "curl"
		c.sort = c.sort || name == "sort"
		c.wget = c.wget || name == "wget"
		c.sets = c.sets || name == "export" || name == "make"

		download = download || name == "curl" || name == "wget"
		shell = shell || slices.Contains(shells, name) || slices.Contains(interpreters, strings.TrimRight(name, "0123456789."))
		base64 = base64 || name == "base64"
		decode = decode || base64 && (short("dD") || long("--decode"))
		mark(dShred, name == "shred" || name == "truncate")
		mark(dSudo, name == "sudo" || name == "doas")
		mark(dFormat, name == "mkfs" || strings.HasPrefix(name, "mkfs."))

		lower := strings.ToLower(strings.Trim(w, "\"'`;,"))
		mark(dDrop, prevLower == "drop" && lower == "table" ||
			strings.Contains(strings.Join(strings.Fields(strings.ToLower(w)), " "), "drop table"))
		prev, prevLower = w, lower
	}
	mark(dDownload, download && shell)
	mark(dDynamic, decode && shell)
}

// braces reports a brace expansion in a word.
func braces(w string) bool {
	_, rest, ok := strings.Cut(w, "{")
	return ok && strings.Contains(rest, "}") && (strings.Contains(rest, ",") || strings.Contains(rest, ".."))
}
