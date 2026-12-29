package explain

// The fixed rules. A short note says what the program or option does; see
// program.option for the marks at the end of an option's key.
type program struct {
	note  string
	opts  opts
	args  []argument // by position, the last one repeating
	last  string     // note of the last argument, when there are two or more
	after argument   // what all that follows the first argument is
	subs  subs
	wraps bool // runs the command that follows
	// assigns: NAME=value before that command defines a variable for it.
	assigns bool
	plus    bool // "+x" is an option too
	// expression: its words are read in order, as those of find.
	expression bool
}

type argument struct{ kind, note string }

type (
	opts = map[string]string
	subs = map[string]program
)

func arg(note string) []argument  { return []argument{{"argumento", note}} }
func file(note string) []argument { return []argument{{"caminho", note}} }

func then(first, rest []argument) []argument { return append(first, rest...) }

var (
	forScript  = argument{"argumento", "passado ao script"}
	notChecked = argument{"desconhecida", unknownNote}
)

var shellProgram = program{
	note:  "roda um shell",
	plus:  true,
	opts:  opts{"-c!": "roda o texto a seguir como comandos", "-l": "como num login", "-e": "para no primeiro erro", "-x": "mostra cada comando", "-n": "pede conferência da sintaxe"},
	args:  file("o script a rodar"),
	after: forScript,
}

var python = program{
	note:  "roda código Python",
	opts:  opts{"-c!": "roda o código escrito a seguir", "-m!": "roda um módulo do Python", "-u": "não segura a saída", "--version": "mostra a versão"},
	args:  file("o script a rodar"),
	after: forScript,
}

var packages = subs{
	"install": {note: "baixa e instala pacotes", args: arg("pacote a instalar"), opts: opts{"-D": "só para desenvolvimento", "--save-dev": "só para desenvolvimento", "-g": "instala para o computador todo", "--frozen-lockfile": "pede as versões já travadas"}},
	"ci":      {note: "instala as versões travadas, do zero"},
	"test":    {note: "roda os testes do projeto", after: forScript},
	"run":     {note: "roda um script do package.json", args: arg("nome do script"), after: forScript},
	"build":   {note: "roda o script de montagem"},
	"start":   {note: "inicia o projeto"},
	"audit":   {note: "procura falhas conhecidas nos pacotes"},
}

var compose = program{
	note: "cuida de vários contêineres juntos",
	opts: opts{"-f=": "usa este arquivo de configuração"},
	subs: subs{
		"up":    {note: "cria e liga os contêineres", args: arg("serviço"), opts: opts{"-d": "deixa em segundo plano", "--build": "monta as imagens antes"}},
		"down":  {note: "desliga e remove os contêineres", opts: opts{"-v": "apaga também os dados guardados"}},
		"ps":    {note: "lista os contêineres"},
		"logs":  {note: "mostra as mensagens dos serviços", args: arg("serviço"), opts: opts{"-f": "continua mostrando", "--tail=": "só as últimas linhas"}},
		"build": {note: "monta as imagens", args: arg("serviço")},
	},
}

var finder = opts{
	"-name=": "só os com esse nome", "-iname=": "esse nome, sem ligar para maiúsculas", "-type=": "só esse tipo (f arquivo, d pasta)",
	"-maxdepth=": "desce só até essa profundidade", "-path=": "só caminhos assim", "-mtime=": "por dias desde a mudança",
	"-newer=": "mais novos que este arquivo", "-not": "inverte a condição seguinte", "-print": "mostra o que achou",
	"-delete": "APAGA o que encontrar", "-exec!": "roda um comando para cada achado", "-execdir!": "roda um comando para cada achado",
	"-ok!": "roda um comando, perguntando antes", "-okdir!": "roda um comando, perguntando antes",
}

var programs = map[string]program{
	"rm":    {note: "apaga arquivos", args: file("será apagado"), opts: opts{"-r": "apaga pastas e tudo dentro", "-R": "apaga pastas e tudo dentro", "--recursive": "apaga pastas e tudo dentro", "-f": "não pede confirmação", "--force": "não pede confirmação", "-v": "mostra o que faz", "-i": "pede confirmação antes"}},
	"mv":    {note: "move ou renomeia", args: file("o que será movido"), last: "destino", opts: opts{"-f": "grava por cima sem perguntar", "-n": "pede para não gravar por cima", "-v": "mostra o que faz", "-i": "pede confirmação antes"}},
	"cp":    {note: "copia arquivos", args: file("o que será copiado"), last: "destino da cópia", opts: opts{"-r": "copia pastas inteiras", "-R": "copia pastas inteiras", "-a": "copia tudo, com permissões e datas", "-f": "grava por cima sem perguntar", "-n": "pede para não gravar por cima", "-v": "mostra o que faz"}},
	"mkdir": {note: "cria pastas", args: file("pasta a criar"), opts: opts{"-p": "cria as pastas do caminho que faltam"}},
	"touch": {note: "cria arquivo vazio ou atualiza a data", args: file("arquivo")},
	"cat":   {note: "mostra o conteúdo de arquivos", args: file("arquivo a ler"), opts: opts{"-n": "numera as linhas"}},
	"ls":    {note: "lista arquivos", args: file("o que listar"), opts: opts{"-l": "com detalhes", "-a": "inclui os escondidos", "-h": "tamanhos fáceis de ler", "-R": "entra nas subpastas", "-t": "os mais novos primeiro", "-r": "em ordem inversa", "-1": "um por linha"}},
	"cd":    {note: "muda de pasta", args: file("pasta para onde vai")},
	"echo":  {note: "escreve um texto na saída", args: arg("texto a escrever"), opts: opts{"-n": "sem pular linha no fim", "-e": "interpreta códigos como \\n"}},
	"head":  {note: "mostra o começo", args: file("arquivo a ler"), opts: opts{"-n=": "essa quantidade de linhas", "-c=": "essa quantidade de bytes", "-#": "essa quantidade de linhas"}},
	"tail":  {note: "mostra o final", args: file("arquivo a ler"), opts: opts{"-n=": "quantas linhas (+N: a partir da linha N)", "-f": "continua mostrando o que chegar", "-#": "essa quantidade de linhas"}},
	"grep": {note: "procura texto", args: then(arg("o texto procurado"), file("onde procurar")), opts: opts{
		"-r": "entra nas subpastas", "-R": "entra nas subpastas", "-n": "mostra o número da linha", "-i": "ignora maiúsculas",
		"-v": "mostra o que NÃO bate", "-l": "só o nome dos arquivos", "-c": "só conta", "-E": "padrão estendido", "-F": "texto exato",
		"-q": "sem saída, só o resultado", "-o": "só o trecho achado", "-w": "só palavra inteira", "-A=": "linhas depois do achado",
		"-B=": "linhas antes do achado", "-C=": "linhas em volta do achado", "--include=": "só nesses arquivos", "--exclude=": "pula esses arquivos"}},
	"rg": {note: "procura texto nos arquivos", args: then(arg("o texto procurado"), file("onde procurar")), opts: opts{
		"-n": "mostra o número da linha", "-i": "ignora maiúsculas", "-l": "só o nome dos arquivos", "-c": "só conta",
		"-F": "texto exato", "-w": "só palavra inteira", "-g=": "só nesses arquivos", "--glob=": "só nesses arquivos",
		"-t=": "só esse tipo de arquivo", "--hidden": "inclui os escondidos", "-A=": "linhas depois do achado",
		"-B=": "linhas antes do achado", "-C=": "linhas em volta do achado"}},
	"find": {note: "procura arquivos e pastas", args: file("onde procurar"), opts: finder, expression: true},
	// sed's script can write and run things, so it is not explained.
	// sort has options that write a file or run a program: those have no rule.
	"sort": {note: "ordena linhas", args: file("arquivo a ler"), opts: opts{
		"-n": "compara como números", "-r": "ordem inversa", "-u": "tira as repetidas", "-k=": "ordena por essa coluna",
		"-t=": "separador das colunas", "-h": "entende tamanhos como 2K e 1G", "-V": "ordem de versões", "-f": "ignora maiúsculas",
		"-b": "ignora espaços no começo", "-s": "mantém a ordem dos empates"}},
	"wc": {note: "conta linhas, palavras e bytes", args: file("arquivo a contar"), opts: opts{
		"-l": "conta as linhas", "-w": "conta as palavras", "-c": "conta os bytes", "-m": "conta os caracteres", "-L": "a linha mais comprida"}},
	"jq": {note: "lê e transforma JSON", args: then(arg("o filtro"), file("arquivo a ler")), opts: opts{
		"-r": "texto sem aspas", "-c": "uma linha por resultado", "-s": "junta a entrada em uma lista", "-S": "ordena as chaves",
		"-e": "o resultado decide o código de saída", "-n": "não lê a entrada", "-R": "lê cada linha como texto"}},
	"sed": {note: "lê e transforma texto", args: then(arg("instrução do sed: confira o que faz"), file("arquivo de entrada")), opts: opts{"-n": "não imprime cada linha sozinho", "-i": "ALTERA os próprios arquivos", "-E": "padrão estendido", "-r": "padrão estendido"}},
	"git": {note: "controle de versões", opts: opts{"-C=": "roda dentro desta pasta", "--no-pager": "sem paginar a saída"}, subs: subs{
		"status":   {note: "mostra o que mudou", opts: opts{"--short": "resumido", "-s": "resumido", "--porcelain": "formato para programas", "-b": "mostra o ramo"}},
		"log":      {note: "mostra o histórico de commits", args: arg("ramo, commit ou arquivo"), opts: opts{"--oneline": "um commit por linha", "--stat": "arquivos mudados", "--grep=": "só mensagens com esse texto", "-n=": "essa quantidade de commits", "-#": "essa quantidade de commits", "--all": "todos os ramos"}},
		"diff":     {note: "mostra as diferenças", args: arg("ramo, commit ou arquivo"), opts: opts{"--stat": "só o resumo por arquivo", "--cached": "o que está preparado", "--staged": "o que está preparado", "--name-only": "só os nomes"}},
		"show":     {note: "mostra um commit", args: arg("commit ou ramo"), opts: opts{"--stat": "só o resumo por arquivo"}},
		"add":      {note: "prepara arquivos para o commit", args: file("arquivo a preparar"), opts: opts{"-A": "todas as mudanças", "-u": "só os que já existem", "-p": "pergunta trecho por trecho"}},
		"commit":   {note: "grava um commit", args: file("arquivo"), opts: opts{"-m=": "com esta mensagem", "-a": "inclui tudo que já é acompanhado", "--amend": "REESCREVE o último commit", "--no-verify": "PULA as verificações", "--no-edit": "mantém a mensagem"}},
		"push":     {note: "envia commits para o servidor", args: then(arg("servidor de destino"), arg("ramo a enviar")), opts: opts{"-u": "passa a acompanhar esse ramo", "-f": "SOBRESCREVE o histórico do servidor", "--force": "SOBRESCREVE o histórico do servidor", "--force-with-lease": "SOBRESCREVE o servidor, com uma conferência", "--tags": "envia as marcas", "--delete": "APAGA o ramo no servidor", "--no-verify": "PULA as verificações"}},
		"pull":     {note: "traz e junta o que há no servidor", args: then(arg("servidor"), arg("ramo")), opts: opts{"--rebase": "reaplica os seus commits por cima", "--ff-only": "pede para apenas avançar o ramo"}},
		"fetch":    {note: "baixa novidades do servidor", args: arg("servidor ou ramo"), opts: opts{"--all": "de todos os servidores", "--prune": "esquece ramos apagados lá"}},
		"checkout": {note: "troca de ramo ou restaura arquivos", args: arg("ramo ou arquivo"), opts: opts{"-b=": "cria um ramo novo com este nome", "-f": "DESCARTA mudanças locais"}},
		"switch":   {note: "troca de ramo", args: arg("ramo"), opts: opts{"-c=": "cria um ramo novo com este nome"}},
		"branch":   {note: "lista ou cuida de ramos", args: arg("ramo"), opts: opts{"-a": "inclui os do servidor", "-d": "apaga o ramo", "-D": "APAGA o ramo, juntado ou não", "--show-current": "mostra o ramo atual"}},
		"merge":    {note: "junta outro ramo neste", args: arg("ramo a juntar")},
		"rebase":   {note: "reaplica commits em outra base", args: arg("nova base"), opts: opts{"--abort": "desiste e volta ao que era", "--continue": "continua"}},
		"reset":    {note: "desfaz commits ou preparação", args: arg("commit ou arquivo"), opts: opts{"--hard": "DESCARTA as mudanças locais", "--soft": "mantém as mudanças preparadas"}},
		"clean":    {note: "apaga arquivos não acompanhados", args: file("onde limpar"), opts: opts{"-f": "apaga de verdade", "--force": "apaga de verdade", "-d": "inclui pastas", "-x": "inclui os ignorados", "-n": "pede um ensaio, listando o que apagaria"}},
		"stash":    {note: "guarda mudanças de lado", subs: subs{"pop": {note: "traz de volta o que foi guardado"}, "list": {note: "lista o que está guardado"}, "drop": {note: "APAGA o que foi guardado"}}},
	}},
	"go": {note: "ferramenta da linguagem Go", subs: subs{
		"build": {note: "compila o programa", args: file("o que compilar"), opts: opts{"-o=": "grava o programa neste arquivo", "-v": "mostra o que compila"}},
		"test":  {note: "roda os testes do Go", args: file("onde estão os testes"), opts: opts{"-run=": "só os testes com esse nome", "-count=": "repete; 1 ignora o cache", "-race": "procura acessos conflitantes", "-v": "mostra cada teste", "-timeout=": "tempo máximo", "-cover": "mede o que os testes cobrem", "-args!": "o que vem depois vai para os testes"}},
		"vet":   {note: "procura erros no código", args: file("o que conferir")},
		"run":   {note: "compila e executa", args: file("o programa"), after: forScript},
		"mod":   {note: "cuida das dependências", subs: subs{"tidy": {note: "acerta a lista de dependências"}, "download": {note: "baixa as dependências"}}},
		"fmt":   {note: "formata o código, alterando arquivos", args: file("o que formatar")},
		"get":   {note: "baixa e adiciona dependência", args: arg("pacote")},
	}},
	"npm":  {note: "gerencia pacotes do Node", subs: packages},
	"pnpm": {note: "gerencia pacotes do Node", subs: packages},
	"make": {note: "roda tarefas do Makefile", args: arg("tarefa do Makefile"), opts: opts{"-C=": "roda dentro desta pasta", "-j=": "tarefas ao mesmo tempo", "-n": "pede para listar os comandos; alguns podem rodar", "-B": "refaz tudo"}},
	"docker": {note: "cuida de contêineres", subs: subs{
		"ps":      {note: "lista os contêineres", opts: opts{"-a": "inclui os parados", "-q": "só os códigos"}},
		"images":  {note: "lista as imagens"},
		"build":   {note: "monta uma imagem", args: file("pasta com os arquivos"), opts: opts{"-t=": "dá este nome à imagem", "-f=": "usa este Dockerfile", "--no-cache": "refaz tudo"}},
		"run":     {note: "cria e liga um contêiner", args: arg("imagem a usar"), after: notChecked, opts: opts{"--rm": "remove o contêiner ao sair", "-i": "aceita o que for digitado", "-t": "abre como terminal", "-d": "deixa em segundo plano", "-v=": "dá acesso a uma pasta sua", "-p=": "liga uma porta", "-e=": "define uma variável", "--name=": "dá este nome", "--privileged": "dá acesso TOTAL ao computador"}},
		"exec":    {note: "roda um comando num contêiner", args: arg("qual contêiner"), after: notChecked, opts: opts{"-i": "aceita o que for digitado", "-t": "abre como terminal", "-d": "deixa em segundo plano"}},
		"logs":    {note: "mostra as mensagens", args: arg("qual contêiner"), opts: opts{"-f": "continua mostrando", "--tail=": "só as últimas linhas"}},
		"stop":    {note: "desliga contêineres", args: arg("qual contêiner")},
		"rm":      {note: "remove contêineres", args: arg("qual contêiner"), opts: opts{"-f": "remove mesmo ligado", "-v": "apaga também os dados sem nome"}},
		"compose": compose,
		"system":  {note: "cuida do espaço usado", subs: subs{"prune": {note: "APAGA o que não está em uso", opts: opts{"-a": "inclui todas as imagens sem uso", "-f": "não pede confirmação", "--volumes": "apaga também os dados guardados"}}, "df": {note: "mostra o espaço usado"}}},
	}},
	"gh": {note: "usa o GitHub", subs: subs{
		"pr": {note: "pull requests", subs: subs{
			"view":   {note: "mostra um pull request", args: arg("número ou ramo"), opts: opts{"--json=": "só esses campos"}},
			"list":   {note: "lista os pull requests"},
			"checks": {note: "mostra as verificações", args: arg("número ou ramo")},
			"create": {note: "abre uma nova", opts: opts{"--title=": "com este título", "--body=": "com este texto", "--base=": "para este ramo", "--draft": "como rascunho", "--fill": "texto tirado dos commits"}},
			"merge":  {note: "JUNTA no ramo de destino", args: arg("número ou ramo"), opts: opts{"--squash": "em um só commit", "--delete-branch": "apaga o ramo depois"}},
		}},
		"run": {note: "execuções do CI", subs: subs{"list": {note: "lista as execuções"}, "view": {note: "mostra uma execução", args: arg("número"), opts: opts{"--log": "mostra o registro"}}}},
		"api": {note: "fala direto com o servidor", args: arg("endereço na API: pode alterar dados")},
	}},
	"curl":    {note: "acessa um endereço da internet", args: arg("endereço"), opts: opts{"-s": "sem mensagens de andamento", "-S": "mostra os erros", "-L": "segue redirecionamentos", "-f": "falha se o servidor recusar", "-o=": "grava neste arquivo", "-I": "só os cabeçalhos", "-X=": "usa este método", "-H=": "envia este cabeçalho", "-d=": "ENVIA estes dados", "-k": "NÃO confere o certificado"}},
	"wget":    {note: "baixa da internet", args: arg("endereço"), opts: opts{"-q": "sem mensagens", "-O=": "grava neste arquivo (- é a tela)"}},
	"chmod":   {note: "muda as permissões", args: then(arg("as novas permissões"), file("onde mudar")), opts: opts{"-R": "em tudo dentro da pasta"}},
	"chown":   {note: "muda o dono de arquivos", args: then(arg("o novo dono"), file("onde mudar")), opts: opts{"-R": "em tudo dentro da pasta"}},
	"sudo":    {note: "roda como administrador", wraps: true, assigns: true, opts: opts{"-u=": "como este usuário", "-E": "mantém as variáveis", "-n": "sem pedir senha"}},
	"env":     {note: "roda com variáveis definidas", wraps: true, assigns: true, opts: opts{"-i": "começa sem variáveis", "-u=": "tira esta variável"}},
	"command": {note: "roda o programa, ignorando atalhos", wraps: true, opts: opts{"-v!": "mostra onde o programa está"}},
	"nohup":   {note: "continua mesmo se o terminal fechar", wraps: true},
	"time":    {note: "mede quanto tempo leva", wraps: true},
	"kill":    {note: "encerra processos", args: arg("número do processo"), opts: opts{"-9": "à força, sem chance de salvar", "-15": "pede para encerrar", "-TERM": "pede para encerrar", "-KILL": "à força, sem chance de salvar"}},
	"dd":      {note: "copia dados brutos", args: arg("de onde, para onde ou quanto (of= grava)")},
	"tee":     {note: "grava a entrada em arquivo e mostra", args: file("arquivo gravado"), opts: opts{"-a": "acrescenta no fim do arquivo"}},
	"xargs":   {note: "repete um comando para cada item", args: []argument{notChecked}, after: notChecked},
	"bash":    shellProgram,
	"sh":      shellProgram,
	"zsh":     shellProgram,
	"python":  python,
	"python3": python,
	"node":    {note: "roda código JavaScript", args: file("o script a rodar"), after: forScript, opts: opts{"-e!": "roda o código escrito a seguir", "-p!": "roda o código e mostra o valor", "--version": "mostra a versão", "--test": "roda os testes"}},
}
