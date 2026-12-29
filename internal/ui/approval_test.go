package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/explain"
	"github.com/danielmalka/palco/internal/protocol"
)

// fakeExplain splits on spaces, so that these tests are of the screen only.
func fakeExplain(t *testing.T) {
	t.Helper()
	command, dangers := explainCommand, explainDangers
	t.Cleanup(func() { explainCommand, explainDangers = command, dangers })
	explainCommand = func(line string) (parts []explain.Part, ok bool) {
		if strings.Contains(line, "$(") {
			return nil, false
		}
		for i, word := range strings.Fields(line) {
			if i > 0 {
				parts = append(parts, explain.Part{Text: " ", Kind: "espaço"})
			}
			kind, note := "desconhecida", ""
			if word == "rm" {
				kind, note = "programa", "apaga arquivos"
			}
			parts = append(parts, explain.Part{Text: word, Kind: kind, Note: note})
		}
		return parts, true
	}
	explainDangers = func(line string) []string {
		if strings.Contains(line, "rm -rf") {
			return []string{"apaga arquivos sem perguntar"}
		}
		return nil
	}
}

func waits(id string, requests, asked int) protocol.SessionInfo {
	s := needing(id, "Bash: x")
	s.Program, s.Requests, s.Asked = "claude", requests, asked
	return s
}

func command(line string) protocol.Request {
	return protocol.Request{Tool: "Bash", Kind: protocol.RequestCommand, Command: line}
}

func answer(m *model, id string, reqs ...protocol.Request) {
	m.from(protocol.Msg{Type: protocol.TypeRequest, ID: id, Requests: reqs})
}

// approving is a window on the approval screen of session A, with what was
// asked of the process taken.
func approving(t *testing.T, w, h int, reqs ...protocol.Request) (*model, *fake) {
	t.Helper()
	fakeExplain(t)
	m, f := overview(t, w, h, waits("A", len(reqs), 1))
	press(m, tea.KeyEnter, 0)
	sent := f.take()
	if m.screen != screenApproval || len(sent) != 1 || sent[0].Type != protocol.TypeRequest || sent[0].ID != "A" {
		t.Fatalf("screen %v, sent %+v", m.screen, sent)
	}
	answer(m, "A", reqs...)
	return m, f
}

func lacks(t *testing.T, m *model, unwanted ...string) {
	t.Helper()
	for _, s := range unwanted {
		if strings.Contains(screenText(m), s) {
			t.Errorf("%q is on the screen:\n%s", s, screenText(m))
		}
	}
}

func TestApprovalOfACommand(t *testing.T) {
	m, _ := approving(t, 140, 40, command("rm build"))
	wants(t, m, "quer rodar um comando", "O que vai ser feito", "...", "╭─ comando", "╰1", "╰2",
		"programa", "apaga arquivos", "desconhecida", "aprova-se na sessão", "não garante segurança")
	// Nothing dangerous by the list says nothing about safety.
	lacks(t, m, "PERIGO", "seguro", "segurança garantida", "não separei")

	m, _ = approving(t, 140, 40, command("rm -rf build"))
	wants(t, m, "▲ PERIGO: apaga arquivos sem perguntar")

	r := command("echo $(rm -rf /)")
	r.Summary = "RESUMO do agente"
	m, _ = approving(t, 140, 40, r)
	wants(t, m, "não separei o comando", "echo $(rm -rf /)", "PERIGO", "RESUMO do agente")

	r = command("ls a b c")
	r.Cut, r.Altered = true, true
	m, _ = approving(t, 140, 40, r)
	wants(t, m, "cortado: veja na sessão", "o comando tem caracteres escondidos", "ls a b c")
	lacks(t, m, "╰1")
}

func TestApprovalOfAnEditAndOfOtherTools(t *testing.T) {
	edit := protocol.Request{Tool: "Edit", Kind: protocol.RequestEdit, Files: []protocol.FileChange{
		{Path: "/p/a.go", Lines: []string{" ctx", "-old line", "+new line"}, Added: 1, Removed: 1},
		{Path: "/p/b.go", Lines: []string{"+w"}, Added: 1, RemovedUnknown: true},
		{Path: "/p/gone", RemovedUnknown: true},
	}}
	m, _ := approving(t, 140, 40, edit)
	wants(t, m, "quer editar arquivos", "▾ /p/a.go  +1 -1", "- old line", "+ new line", "  ctx",
		"▾ /p/b.go  +1  removidas: sem dado", "▾ /p/gone", "linhas: sem dado")
	g := m.chrome(m.width, m.height)
	colors := map[string]bool{}
	for y := range m.height {
		row := g.buf.Line(y)
		for _, c := range row {
			if c.Content == "+" || c.Content == "-" {
				colors[fmt.Sprint(c.Content, c.Style.Bg)] = true
			}
		}
	}
	if !colors[fmt.Sprint("+", colAdd)] || !colors[fmt.Sprint("-", colDel)] {
		t.Errorf("colors %v", colors)
	}

	m, _ = approving(t, 140, 40, protocol.Request{Tool: "WebFetch", Kind: protocol.RequestOther})
	wants(t, m, "quer usar WebFetch", "WebFetch: sem dado")
}

func TestApprovalOfSeveral(t *testing.T) {
	m, _ := approving(t, 140, 40, command("first one"), command("rm -rf second"))
	wants(t, m, "2 pedidos", "a CLI pergunta um de cada vez", "pedido 1 de 2", "pedido 2 de 2", "PERIGO: apaga arquivos sem perguntar (pedido 2)")
	text := screenText(m)
	if strings.Index(text, "first") > strings.Index(text, "second") {
		t.Errorf("not oldest first:\n%s", text)
	}
}

// Every row is reached by the keyboard in a small window, and nothing typed,
// pasted or clicked there reaches the program.
func TestApprovalScrollsAndSendsNothing(t *testing.T) {
	lines := []string{}
	for i := range 3000 {
		lines = append(lines, fmt.Sprintf("+line%04d", i))
	}
	lines = append(lines, "+"+strings.Repeat("x", 500)+"TAIL")
	m, f := approving(t, 80, 24, protocol.Request{Kind: protocol.RequestEdit, Files: []protocol.FileChange{{Path: "f", Lines: lines, Added: len(lines)}}})
	wants(t, m, "line0000", "↓", "aprova-se na sessão", "não garante segurança")
	lacks(t, m, "TAIL")
	press(m, tea.KeyPgDown, 0)
	lacks(t, m, "line0000")
	press(m, tea.KeyEnd, 0)
	wants(t, m, "TAIL")
	press(m, tea.KeyHome, 0)
	wants(t, m, "line0000")
	press(m, tea.KeyDown, 0)
	press(m, tea.KeyUp, 0)
	for _, key := range []rune{'y', 'n', '1', '2', tea.KeySpace, tea.KeyTab, tea.KeyLeft, tea.KeyRight, tea.KeyBackspace} {
		press(m, key, 0)
	}
	m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	m.Update(tea.PasteMsg{Content: "1\r"})
	for y := 1; y < 24; y++ { // the tabs are of the window
		m.Update(tea.MouseWheelMsg{X: 40, Y: y, Button: tea.MouseWheelDown})
		if y != 22 { // the buttons
			m.Update(tea.MouseClickMsg{X: 40, Y: y, Button: tea.MouseLeft})
			m.Update(tea.MouseReleaseMsg{X: 40, Y: y, Button: tea.MouseLeft})
		}
		if m.screen != screenApproval {
			t.Fatalf("left at row %d", y)
		}
	}
	for _, msg := range f.take() {
		if msg.Type == protocol.TypeKey || msg.Type == protocol.TypePaste || msg.Type == protocol.TypeMouse {
			t.Errorf("sent %+v", msg)
		}
	}
	press(m, tea.KeyEscape, 0)
	if m.screen != screenOverview || m.row != (mark{"A", true}) {
		t.Errorf("screen %v row %v", m.screen, m.row)
	}
}

// Enter goes to the session, and neither it, its repeats nor what comes right
// after reaches the program.
func TestApprovalEnterGoesToTheSession(t *testing.T) {
	later := time.Now()
	defer func() { now = time.Now }()
	now = func() time.Time { return later }
	m, f := approving(t, 120, 24, command("ls"))
	later = later.Add(2 * time.Second)
	press(m, tea.KeyEnter, 0)
	press(m, tea.KeyEnter, 0)
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, IsRepeat: true})
	press(m, 'y', 0)
	m.Update(tea.PasteMsg{Content: "y"})
	if m.screen != screenSession || m.sel != "A" {
		t.Fatalf("screen %v sel %q", m.screen, m.sel)
	}
	for _, msg := range f.take() {
		if msg.Type == protocol.TypeKey || msg.Type == protocol.TypePaste {
			t.Errorf("sent %+v", msg)
		}
	}
	later = later.Add(2 * time.Second)
	press(m, 'z', 0)
	if sent := f.take(); len(sent) != 1 || sent[0].Type != protocol.TypeKey {
		t.Errorf("sent %+v", sent)
	}

	// A click on the button does the same.
	m, _ = approving(t, 120, 24, command("ls"))
	pressAt(t, m, "ir para a sessão")
	if m.screen != screenSession {
		t.Errorf("click: screen %v", m.screen)
	}
}

// One in the background is brought back first; nothing typed meanwhile is for
// it, also when its request is gone by then.
func TestApprovalOfOneInTheBackground(t *testing.T) {
	fakeExplain(t)
	m, f := overview(t, 120, 24, away(waits("B", 1, 1)))
	press(m, tea.KeyEnter, 0)
	answer(m, "B", command("ls"))
	press(m, 'j', 0) // past the repeats
	press(m, tea.KeyEnter, 0)
	back := waits("B", 0, 0)
	back.State = "working"
	m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	list(m, back)
	if m.screen != screenSession || m.sel != "B" {
		t.Fatalf("screen %v sel %q", m.screen, m.sel)
	}
	m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	for _, msg := range f.take() {
		if msg.Type == protocol.TypeKey {
			t.Errorf("sent %+v", msg)
		}
	}
}

// Without a request, Enter goes straight to the session; only the line of who
// waits opens the screen.
func TestApprovalOnlyWithARequest(t *testing.T) {
	fakeExplain(t)
	m, _ := overview(t, 120, 24, needing("A", "x"))
	press(m, tea.KeyEnter, 0)
	if m.screen != screenSession {
		t.Errorf("screen %v", m.screen)
	}
	m, _ = overview(t, 120, 24, waits("A", 1, 1))
	press(m, tea.KeyDown, 0) // the line among the sessions
	press(m, tea.KeyEnter, 0)
	if m.screen != screenSession {
		t.Errorf("sessions row: screen %v", m.screen)
	}
	m, _ = overview(t, 120, 24, waits("A", 1, 1))
	pressAt(t, m, "ver ▶")
	if m.screen != screenApproval {
		t.Errorf("click: screen %v", m.screen)
	}
}

// What is on the screen is of the session asked, and leaves it when answered.
func TestApprovalAnswered(t *testing.T) {
	m, f := approving(t, 120, 24, command("FIRST"))
	list(m, waits("A", 1, 1), waits("B", 1, 9))
	answer(m, "B", command("OTHER"))
	wants(t, m, "FIRST")
	lacks(t, m, "OTHER")
	if sent := f.take(); len(sent) != 0 {
		t.Errorf("nothing changed, sent %+v", sent)
	}
	// Another request in its place: asked again.
	list(m, waits("A", 1, 2))
	if sent := f.take(); len(sent) != 1 || sent[0].Type != protocol.TypeRequest {
		t.Fatalf("sent %+v", sent)
	}
	answer(m, "A", command("SECOND"))
	wants(t, m, "SECOND")
	lacks(t, m, "FIRST")

	working := waits("A", 0, 0)
	working.State = "working"
	list(m, working)
	wants(t, m, "pedido já respondido")
	lacks(t, m, "SECOND", "comando")
	// A late reply brings nothing back.
	answer(m, "A", command("SECOND"))
	lacks(t, m, "SECOND")

	m, _ = approving(t, 120, 24, command("FIRST"))
	answer(m, "A")
	wants(t, m, "pedido já respondido")
	m, _ = approving(t, 120, 24, command("FIRST"))
	list(m) // the session ended
	wants(t, m, "pedido já respondido")
	press(m, 'j', 0)
	press(m, tea.KeyEnter, 0)
	if m.screen != screenOverview && m.screen != screenSession {
		t.Errorf("screen %v", m.screen)
	}
}

// On opening, every alert is in view: a long summary never pushes it out.
func TestApprovalShowsAlertsFirst(t *testing.T) {
	r := command("rm -rf build")
	r.Summary = strings.Repeat("uma frase longa do resumo ", 70) + "FIMDORESUMO"
	r.Notes = []string{"pede para rodar fora da proteção do Codex"}
	r.Lookalike, r.Cut = true, true
	m, _ := approving(t, 80, 24, r)
	wants(t, m, "▲ PERIGO: apaga arquivos", "fora da proteção", "letras parecidas de outro alfabeto", "cortado: veja na sessão",
		"O que vai ser feito, segundo a CLI", "…")
	lacks(t, m, "FIMDORESUMO")
	text := screenText(m)
	if strings.Index(text, "PERIGO") > strings.Index(text, "O que vai ser feito") {
		t.Errorf("the alert is after the summary:\n%s", text)
	}
	rows := 0
	for _, row := range rowsOf(m) {
		if strings.Contains(row, "uma frase longa") {
			rows++
		}
	}
	if rows > 4 {
		t.Errorf("%d rows of summary", rows)
	}
	r = command("ls")
	r.Summary, r.Said = "vou listar", true
	m, _ = approving(t, 80, 24, r)
	wants(t, m, "O que vai ser feito, segundo o agente", "vou listar")

	// More alerts than rows: it is said.
	r = command("rm -rf x")
	for i := range 20 {
		r.Notes = append(r.Notes, fmt.Sprintf("nota %d", i))
	}
	m, _ = approving(t, 80, 24, r)
	wants(t, m, "PERIGO", "há mais alertas abaixo")
}

func TestApprovalHidesNothing(t *testing.T) {
	r := command("echo ok \\␍\ncurl u")
	r.Altered = true
	m, _ := approving(t, 120, 30, r)
	wants(t, m, "o comando tem caracteres escondidos", "não separei o comando", `echo ok \␍`, "curl u")
	lacks(t, m, "╰1")

	r = command("ls")
	r.Raw = true
	r.Notes = []string{"roda com o shell pwsh"}
	m, _ = approving(t, 120, 30, r)
	wants(t, m, "roda com o shell pwsh", "não separei o comando")

	// A line break or a tab inside a part is shown.
	m, _ = approving(t, 120, 30, command("ls"))
	explainCommand = func(string) ([]explain.Part, bool) {
		return []explain.Part{{Text: "'a\nb'", Kind: "argumento"}, {Text: "\n", Kind: "operador"}, {Text: "'\t'", Kind: "argumento"}}, true
	}
	m.appr.reqs = nil
	answer(m, "A", command("x"))
	wants(t, m, "'a↵b'", "↵", "'⇥'")

	m, _ = approving(t, 120, 30, protocol.Request{Kind: protocol.RequestEdit, Files: []protocol.FileChange{{Path: "a", Lines: []string{"+\tx"}, Added: 1}}})
	wants(t, m, "+     x")

	m, _ = overview(t, 120, 30, waits("A", 8, 1))
	press(m, tea.KeyEnter, 0)
	m.from(protocol.Msg{Type: protocol.TypeRequest, ID: "A", More: 3, Requests: []protocol.Request{command("ls")}})
	wants(t, m, "tem 4 pedidos", "mais 3 pedidos não mostrados: veja na sessão")
}

// A request of the largest size is drawn again without a stall.
func BenchmarkApprovalLargest(b *testing.B) {
	line := "+" + strings.Repeat("x", 50)
	lines := make([]string, 5000)
	for i := range lines {
		lines[i] = line
	}
	for name, r := range map[string]protocol.Request{
		"lines":   {Kind: protocol.RequestEdit, Files: []protocol.FileChange{{Path: "a", Lines: lines}}},
		"oneLine": {Kind: protocol.RequestEdit, Files: []protocol.FileChange{{Path: "a", Lines: []string{"+" + strings.Repeat("y", 256<<10)}}}},
		"command": {Kind: protocol.RequestCommand, Command: strings.Repeat("ab ", 256<<10/3)},
		"parts":   {Kind: protocol.RequestCommand, Command: strings.Repeat("ab ", 64<<10/3-1)},
	} {
		b.Run(name, func(b *testing.B) {
			m := newModel(Config{Conn: &fake{}, Sessions: []protocol.SessionInfo{waits("A", 1, 1)}})
			m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
			m.Update(colorsTimedOut{})
			press(m, tea.KeyEnter, 0)
			answer(m, "A", r)
			b.ResetTimer()
			for b.Loop() {
				m.View()
			}
		})
	}
}

// Nothing of the requests stays once they are answered, and one is one.
func TestApprovalMoreRequests(t *testing.T) {
	m, _ := overview(t, 120, 30, waits("A", 8, 1))
	press(m, tea.KeyEnter, 0)
	m.from(protocol.Msg{Type: protocol.TypeRequest, ID: "A", More: 1, Requests: []protocol.Request{command("ls")}})
	wants(t, m, "tem 2 pedidos", "mais 1 pedido não mostrado: veja na sessão")
	lacks(t, m, "1 pedidos")
	m.from(protocol.Msg{Type: protocol.TypeRequest, ID: "A", More: 1})
	wants(t, m, "tem 1 pedido")
	lacks(t, m, "já respondido", "1 pedidos")
	working := waits("A", 0, 0)
	working.State = "working"
	list(m, working)
	wants(t, m, "pedido já respondido")
	lacks(t, m, "não mostrado")
}

func TestApprovalMarksWhatIsDangerous(t *testing.T) {
	long := "/srv/" + strings.Repeat("muito-comprido/", 8) + "FIM.txt"
	m, _ := approving(t, 120, 40, command("ls"))
	explainCommand = func(string) ([]explain.Part, bool) {
		return []explain.Part{{Text: "rm", Kind: "programa", Note: "apaga"}, {Text: "-rf", Kind: "opção", Note: "tudo", Danger: true},
			{Text: long, Kind: "caminho", Note: "será apagado"}}, true
	}
	m.appr.reqs = nil
	answer(m, "A", command("rm -rf x"))
	wants(t, m, "PERIGO    ")
	g := m.chrome(m.width, m.height)
	marked, table := false, ""
	for y := range m.height {
		var row strings.Builder
		cells := g.buf.Line(y)
		for i, c := range cells {
			row.WriteString(c.Content)
			if c.Content == "-" && i+2 < len(cells) && cells[i+1].Content == "r" && c.Style.Fg == colRed && c.Style.Underline != 0 {
				marked = true
			}
		}
		table += strings.TrimSpace(ansi.Cut(row.String(), m.left()+22, m.left()+44))
	}
	if !marked {
		t.Errorf("-rf is not red and underlined:\n%s", screenText(m))
	}
	// The path is whole in the table, over several lines.
	if !strings.Contains(table, long) {
		t.Errorf("path cut in the table: %q", table)
	}
}

func TestApprovalOfACommandTooLong(t *testing.T) {
	r := command("echo start")
	r.Cut, r.Long = true, true
	m, _ := approving(t, 80, 24, r)
	wants(t, m, "▲ comando longo demais para conferir: veja na sessão")
	g := m.chrome(m.width, m.height)
	red := false
	for y := range m.height {
		for _, c := range g.buf.Line(y) {
			red = red || c.Content == "▲" && c.Style.Bg == colRed
		}
	}
	if !red {
		t.Error("the alert is not red")
	}
	// A command that goes on below says so, and the key to see it.
	m, _ = approving(t, 80, 24, command(strings.Repeat("palavra ", 80)))
	wants(t, m, "↓ mais abaixo", "PgDn")
}

func TestApprovalSaysWhatHappensToAFile(t *testing.T) {
	edit := protocol.Request{Tool: "apply_patch", Kind: protocol.RequestEdit, Files: []protocol.FileChange{
		{Path: "/p/gone.go", Deleted: true, RemovedUnknown: true},
		{Path: "/p/also.go", Deleted: true, RemovedUnknown: true},
		{Path: "/p/fresh.go", Created: true, Lines: []string{"+x"}, Added: 1},
		{Path: "/p/old.go", MovedTo: "/p/new.go"},
	}}
	m, _ := approving(t, 120, 40, edit)
	wants(t, m, "▲ PERIGO: apaga 2 arquivos", "/p/gone.go  APAGA o arquivo", "/p/fresh.go  +1", "cria ou sobrescreve", "/p/old.go", "move para /p/new.go, por cima se existir")
	lacks(t, m, "linhas: sem dado\n", "/p/gone.go  removidas")
	g := m.chrome(m.width, m.height)
	red := false
	for y := range m.height {
		for _, c := range g.buf.Line(y) {
			red = red || c.Content == "A" && c.Style.Fg == colRed
		}
	}
	if !red {
		t.Error("the removal is not red")
	}
	m, _ = approving(t, 120, 40, protocol.Request{Kind: protocol.RequestEdit, Files: edit.Files[:1]})
	wants(t, m, "▲ PERIGO: apaga 1 arquivo")
	lacks(t, m, "1 arquivos")

	// The count is of all of them, also those cut out of the request.
	m, _ = approving(t, 120, 40, protocol.Request{Kind: protocol.RequestEdit, Files: edit.Files[:1], Deletes: 250, Cut: true})
	wants(t, m, "▲ PERIGO: apaga 250 arquivos")
}
