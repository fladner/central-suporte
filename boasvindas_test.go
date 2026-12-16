package main

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Boas-vindas: lista do welcome.sh --listar; criar_usuarios.sh recebe os logins na ordem
// da lista (o primeiro define o computador), não na ordem do formulário.
func TestPaginaBoasVindas(t *testing.T) {
	c := novaCentral(t)
	escrever(t, c.Itens, "10-bv.desktop", "[Desktop Entry]\nName=Boas-vindas e usuários\nExec=/bin/true\nX-SEDUC-Web=boas-vindas\nX-SEDUC-Acesso=todos\n")
	d := t.TempDir()
	args := filepath.Join(d, "args")
	executavelTeste(t, filepath.Join(c.Scripts, "welcome.sh"), `if [ "$1" = --inep ]; then
  case "$2" in 23012345) echo "ESCOLA|EEM Teste";; 11111111) echo "SEMREDE";; *) echo "NAOENCONTRADA";; esac
  exit 0
fi
[ "$1" = --listar ] || exit 9
echo "SISTEMA|Xubuntu 26.04 LTS"
echo "AMBIENTE|escola|LMT|Laboratório de Matemática"
echo "AMBIENTE|escola|OUT|Outros"
echo "AMBIENTE|crede|INF|Informática"
echo "IDENT|escola|23012345||LMT|EEM Teste|23012345LMT1234"
echo "DESCRICAO|Sala de vídeo"
echo "USUARIO|aluno|Aluno|Laboratório|0"
echo "USUARIO|direcao|Direção|Núcleo gestor|1"
echo "USUARIO|secretaria|Secretaria|Núcleo gestor|0"
`)
	executavelTeste(t, filepath.Join(c.Scripts, "criar_usuarios.sh"), `printf '%s\n' "$@" > `+args+`
echo "--- Configurando"
`)
	falso := filepath.Join(d, "pkexec")
	executavelTeste(t, falso, `exec "$@"`)
	pkexec = falso
	reiniciado := false
	reiniciar = func() error { reiniciado = true; return nil }

	c.Abrir = "boas-vindas"
	w := pedir(c, "GET", "/entrar/"+c.chave, c.endereco, "", nil)
	if w.Header().Get("Location") != "/pagina/boas-vindas" {
		t.Errorf("--abrir: %q", w.Header().Get("Location"))
	}
	ck := w.Result().Cookies()[0]
	corpo := pedir(c, "GET", "/pagina/boas-vindas", c.endereco, "", ck).Body.String()
	if !strings.Contains(corpo, "<legend>Núcleo gestor</legend>") || !strings.Contains(corpo, "já existe") || !strings.Contains(corpo, "Xubuntu 26.04 LTS") {
		t.Fatalf("formulário: %s", corpo)
	}
	if !strings.Contains(corpo, `value="LMT" selected`) || !strings.Contains(corpo, "23012345LMT1234") || !strings.Contains(corpo, "CREDE 20") {
		t.Errorf("identificação no formulário: %s", corpo)
	}
	if !strings.Contains(corpo, `name="descricao_local"`) || !strings.Contains(corpo, `value="Sala de vídeo"`) {
		t.Errorf("descrição do local no formulário: %s", corpo)
	}
	// Consulta do INEP (JSON)
	if w := pedir(c, "GET", "/pagina/boas-vindas/inep?inep=2301-2345", c.endereco, "", ck); !strings.Contains(w.Body.String(), `"escola":"EEM Teste"`) {
		t.Errorf("consulta inep: %d %s", w.Code, w.Body.String())
	}
	ok := url.Values{"usuario": {"aluno"}, "confirmo": {"sim"}}
	com := func(kv ...string) url.Values {
		f := url.Values{}
		for k, v := range ok {
			f[k] = v
		}
		for i := 0; i+1 < len(kv); i += 2 {
			f.Set(kv[i], kv[i+1])
		}
		return f
	}
	for _, f := range []url.Values{
		{"confirmo": {"sim"}, "tipo": {"escola"}},
		{"usuario": {"root"}, "confirmo": {"sim"}, "tipo": {"escola"}},
		{"usuario": {"aluno"}, "tipo": {"escola"}},
		ok,                                   // sem tipo
		com("tipo", "escola", "inep", "123"), // INEP curto
		com("tipo", "escola", "inep", "23012345", "ambiente_escola", "LMT"),                                                          // sem consultar
		com("tipo", "escola", "inep", "23012345", "ambiente_escola", "INF", "inep_conferido", "23012345"),                            // ambiente da CREDE
		com("tipo", "escola", "inep", "99999999", "ambiente_escola", "LMT", "inep_conferido", "99999999"),                            // não encontrada
		com("tipo", "escola", "inep", "23012345", "ambiente_escola", "OUT", "inep_conferido", "23012345", "descricao_local", " |$ "), // Outros sem descrição
		com("tipo", "crede", "crede", "5", "ambiente_crede", "INF", "usuario_outro", "Lab 2"),                                        // outro inválido
		com("tipo", "crede", "crede", "5", "ambiente_crede", "INF", "usuario_outro", "secretaria"),                                   // outro já na lista
		{"confirmo": {"sim"}, "tipo": {"crede"}, "crede": {"5"}, "ambiente_crede": {"INF"}, "usuario_outro": {"  "}},                 // nenhum
		com("tipo", "crede", "crede", "21", "ambiente_crede", "INF"),
		com("tipo", "crede", "crede", "05", "ambiente_crede", "LMT"),
	} {
		if w := postarForm(c, "/pagina/boas-vindas/iniciar", f, ck); w.Code != 200 || !strings.Contains(w.Body.String(), `class="erro"`) {
			t.Errorf("%v aceito: %d", f, w.Code)
		}
	}
	// Escola sem internet na hora: segue só com o INEP
	w = postarForm(c, "/pagina/boas-vindas/iniciar", com("tipo", "escola", "inep", "11111111", "ambiente_escola", "LMT", "inep_conferido", "11111111"), ck)
	if w.Code != 303 {
		t.Fatalf("escola sem rede: %d %s", w.Code, w.Body.String())
	}
	esperarTarefa(t, c, ck, w.Header().Get("Location"))
	if b, _ := os.ReadFile(args); string(b) != "--id\nescola\n11111111\nLMT\n\naluno\n" {
		t.Errorf("escola sem rede: %q", b)
	}
	w = postarForm(c, "/pagina/boas-vindas/iniciar", com("tipo", "escola", "inep", "2301 2345", "ambiente_escola", "LMT", "inep_conferido", "23012345"), ck)
	esperarTarefa(t, c, ck, w.Header().Get("Location"))
	if b, _ := os.ReadFile(args); string(b) != "--id\nescola\n23012345\nLMT\nEEM Teste\naluno\n" {
		t.Errorf("escola: %q", b)
	}
	// Outros: a descrição vai limpa, numa linha e com até 60 letras
	w = postarForm(c, "/pagina/boas-vindas/iniciar", com("tipo", "escola", "inep", "23012345", "ambiente_escola", "OUT", "inep_conferido", "23012345",
		"descricao_local", "  Sala \"de\" vídeo|$x\n"+strings.Repeat("á", 70)), ck)
	esperarTarefa(t, c, ck, w.Header().Get("Location"))
	if b, _ := os.ReadFile(args); string(b) != "--id\nescola\n23012345\nOUT\nEEM Teste\n--descricao\nSala de vídeox "+strings.Repeat("á", 45)+"\naluno\n" {
		t.Errorf("outros: %q", b)
	}
	// Escola sem INEP: cria os usuários e mantém o nome do computador (ambiente ignorado)
	w = postarForm(c, "/pagina/boas-vindas/iniciar", com("tipo", "escola", "inep", " ", "ambiente_escola", "LMT"), ck)
	esperarTarefa(t, c, ck, w.Header().Get("Location"))
	if b, _ := os.ReadFile(args); string(b) != "--manter-nome\naluno\n" {
		t.Errorf("escola sem INEP: %q", b)
	}
	w = postarForm(c, "/pagina/boas-vindas/iniciar", com("tipo", "crede", "crede", "5", "ambiente_crede", "INF"), ck)
	esperarTarefa(t, c, ck, w.Header().Get("Location"))
	if b, _ := os.ReadFile(args); string(b) != "--id\ncrede\n05\nINF\n\naluno\n" {
		t.Errorf("crede: %q", b)
	}
	// Outro usuário, sozinho (CREDE) e junto com os da lista (escola)
	w = postarForm(c, "/pagina/boas-vindas/iniciar", url.Values{"confirmo": {"sim"}, "tipo": {"crede"}, "crede": {"5"}, "ambiente_crede": {"INF"}, "usuario_outro": {" Lab2 "}}, ck)
	esperarTarefa(t, c, ck, w.Header().Get("Location"))
	if b, _ := os.ReadFile(args); string(b) != "--id\ncrede\n05\nINF\n\n--outro\nlab2\n" {
		t.Errorf("outro na crede: %q", b)
	}
	w = postarForm(c, "/pagina/boas-vindas/iniciar", com("tipo", "escola", "inep", " ", "usuario_outro", "lab_3"), ck)
	esperarTarefa(t, c, ck, w.Header().Get("Location"))
	if b, _ := os.ReadFile(args); string(b) != "--manter-nome\n--outro\nlab_3\naluno\n" {
		t.Errorf("outro na escola: %q", b)
	}
	// SEDUC: não cria usuários, mesmo marcados e sem a confirmação
	w = postarForm(c, "/pagina/boas-vindas/iniciar", url.Values{"usuario": {"aluno"}, "tipo": {"seduc"}}, ck)
	esperarTarefa(t, c, ck, w.Header().Get("Location"))
	if b, _ := os.ReadFile(args); string(b) != "--seduc\n" {
		t.Errorf("seduc: %q", b)
	}
	w = postarForm(c, "/pagina/boas-vindas/iniciar", url.Values{"usuario": {"secretaria", "direcao"}, "confirmo": {"sim"}, "tipo": {"crede"}, "crede": {"5"}, "ambiente_crede": {"INF"}}, ck)
	if w.Code != 303 {
		t.Fatalf("iniciar: %d %s", w.Code, w.Body.String())
	}
	local := w.Header().Get("Location")
	e := esperarTarefa(t, c, ck, local)
	if !e.OK || !strings.Contains(e.Aviso, "Reinicie") {
		t.Fatalf("estado: %+v", e)
	}
	if b, _ := os.ReadFile(args); string(b) != "--id\ncrede\n05\nINF\n\ndirecao\nsecretaria\n" {
		t.Errorf("ordem: %q", b)
	}
	if w := postarForm(c, local+"/reiniciar", nil, ck); w.Code != 204 || !reiniciado {
		t.Errorf("reiniciar: %d %v", w.Code, reiniciado)
	}
}

// "Não mostrar mais ao entrar": marcar chama welcome.sh --ocultar, desmarcar --mostrar,
// e a página mostra a caixa marcada quando o --listar devolve OCULTA.
func TestBoasVindasOcultar(t *testing.T) {
	c := novaCentral(t)
	escrever(t, c.Itens, "10-bv.desktop", "[Desktop Entry]\nName=Boas-vindas e usuários\nExec=/bin/true\nX-SEDUC-Web=boas-vindas\nX-SEDUC-Acesso=todos\n")
	marca := filepath.Join(t.TempDir(), "oculta")
	executavelTeste(t, filepath.Join(c.Scripts, "welcome.sh"), `case "$1" in
  --ocultar) touch `+marca+`; exit 0 ;;
  --mostrar) rm -f `+marca+`; exit 0 ;;
  --listar) [ -f `+marca+` ] && echo OCULTA; echo "USUARIO|aluno|Aluno|Laboratório|0"; exit 0 ;;
esac
exit 9
`)
	w := pedir(c, "GET", "/entrar/"+c.chave, c.endereco, "", nil)
	ck := w.Result().Cookies()[0]
	caixa := `name="oculta" value="sim" checked`
	if corpo := pedir(c, "GET", "/pagina/boas-vindas", c.endereco, "", ck).Body.String(); !strings.Contains(corpo, "Não mostrar mais ao entrar") || strings.Contains(corpo, caixa) {
		t.Fatalf("antes de marcar: %s", corpo)
	}
	if w := postarForm(c, "/pagina/boas-vindas/exibir", url.Values{"oculta": {"sim"}}, ck); w.Code != 303 {
		t.Fatalf("marcar: %d %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(marca); err != nil {
		t.Fatal("welcome.sh --ocultar não foi chamado")
	}
	if corpo := pedir(c, "GET", "/pagina/boas-vindas", c.endereco, "", ck).Body.String(); !strings.Contains(corpo, caixa) {
		t.Errorf("depois de marcar: %s", corpo)
	}
	if w := postarForm(c, "/pagina/boas-vindas/exibir", url.Values{}, ck); w.Code != 303 {
		t.Fatalf("desmarcar: %d", w.Code)
	}
	if _, err := os.Stat(marca); err == nil {
		t.Error("welcome.sh --mostrar não foi chamado")
	}
}
