package main

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Boas-vindas e usuários: a lista de usuários da escola vem do próprio welcome.sh
// (--listar), e a criação é o mesmo criar_usuarios.sh root pelo pkexec, como no yad.
// O primeiro marcado (na ordem da lista) define o tema. O nome do computador vem da
// identificação: escola (INEP, consultado na API do NIC.br pelo welcome.sh --inep) ou
// CREDE, mais o ambiente; o identificar_computador.sh acrescenta o serial.

var logUsuarios = "/usr/local/seduc/logs/criar_usuarios.log"

type usuarioEscola struct {
	Login, Nome, Grupo string
	Existe             bool
}

type grupoUsuarios struct {
	Nome     string
	Usuarios []usuarioEscola
}

// Ambiente do computador (ambientes.conf): Tipo é "escola" ou "crede".
type ambiente struct{ Tipo, Sigla, Nome string }

// Identificação já gravada (identificacao.conf), para preencher o formulário.
type identificacao struct{ Tipo, INEP, CREDE, Ambiente, Escola, Computador, Descricao string }

type dadosBoasVindas struct {
	Live      bool
	Grupos    []grupoUsuarios
	Logins    []string
	Erro      string
	Sistema   string
	Ambientes []ambiente
	Credes    []string
	Ident     identificacao
	Oculta    bool // o administrador marcou "Não mostrar mais ao entrar"
}

// AmbientesDe: ambientes de um tipo, para a lista do formulário.
func (d dadosBoasVindas) AmbientesDe(tipo string) []ambiente {
	var r []ambiente
	for _, a := range d.Ambientes {
		if a.Tipo == tipo {
			r = append(r, a)
		}
	}
	return r
}

func (d dadosBoasVindas) ambienteValido(tipo, sigla string) bool {
	return slices.ContainsFunc(d.Ambientes, func(a ambiente) bool { return a.Tipo == tipo && a.Sigla == sigla })
}

func lerBoasVindas(c *Central) dadosBoasVindas {
	linhas, err := listarPainel(c, "welcome.sh")
	d := dadosBoasVindas{}
	for i := 1; i <= 20; i++ {
		d.Credes = append(d.Credes, fmt.Sprintf("%02d", i))
	}
	if err != nil {
		d.Erro = "Não foi possível ler a lista de usuários (welcome.sh --listar)."
		return d
	}
	for _, l := range linhas {
		switch {
		case l[0] == "LIVE":
			d.Live = true
		case l[0] == "OCULTA":
			d.Oculta = true
		case l[0] == "ERRO" && len(l) >= 2:
			d.Erro = l[1]
		case l[0] == "SISTEMA" && len(l) == 2:
			d.Sistema = l[1]
		case l[0] == "USUARIO" && len(l) == 5:
			u := usuarioEscola{Login: l[1], Nome: l[2], Grupo: l[3], Existe: l[4] == "1"}
			d.Logins = append(d.Logins, u.Login)
			if n := len(d.Grupos); n > 0 && d.Grupos[n-1].Nome == u.Grupo {
				d.Grupos[n-1].Usuarios = append(d.Grupos[n-1].Usuarios, u)
			} else {
				d.Grupos = append(d.Grupos, grupoUsuarios{Nome: u.Grupo, Usuarios: []usuarioEscola{u}})
			}
		case l[0] == "AMBIENTE" && len(l) == 4:
			d.Ambientes = append(d.Ambientes, ambiente{Tipo: l[1], Sigla: l[2], Nome: l[3]})
		case l[0] == "IDENT" && len(l) == 7:
			d.Ident = identificacao{Tipo: l[1], INEP: l[2], CREDE: l[3], Ambiente: l[4], Escola: l[5], Computador: l[6], Descricao: d.Ident.Descricao}
		case l[0] == "DESCRICAO" && len(l) == 2:
			d.Ident.Descricao = l[1]
		}
	}
	return d
}

// consultarINEP: nome da escola pelo welcome.sh --inep. situacao: ESCOLA, NAOENCONTRADA,
// INVALIDO ou SEMREDE (sem internet ou API fora do ar).
func consultarINEP(c *Central, inep string) (situacao, escola string) {
	ctx, cancelar := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancelar()
	saida, err := exec.CommandContext(ctx, filepath.Join(c.Scripts, "welcome.sh"), "--inep", inep).Output()
	if err != nil {
		return "SEMREDE", ""
	}
	linha, _, _ := strings.Cut(strings.TrimSpace(string(saida)), "\n")
	situacao, escola, _ = strings.Cut(linha, "|")
	switch situacao {
	case "ESCOLA", "NAOENCONTRADA", "INVALIDO", "SEMREDE":
		return situacao, escola
	}
	return "SEMREDE", ""
}

// Ambiente "Outros" (ambientes.conf): pede a descrição do local, em texto livre.
const ambienteOutros = "OUT"

// descricaoLocal: descrição do local em Outros, numa linha, sem os caracteres que o
// identificacao.conf e a saída do welcome.sh não aceitam, com até 60 letras.
func descricaoLocal(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '"' || r == '$' || r == '`' || r == '\\' || r == '|':
			return -1
		case unicode.IsControl(r):
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 60 {
		s = strings.TrimSpace(string(r[:60]))
	}
	return s
}

func soDigitos(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// argumentosIdentificacao confere a escola/CREDE e o ambiente do formulário e devolve
// os argumentos --id do criar_usuarios.sh (a SEDUC, sem usuários, sai antes, com --seduc).
func argumentosIdentificacao(c *Central, d dadosBoasVindas, r *http.Request) ([]string, error) {
	switch r.PostFormValue("tipo") {
	case "seduc":
		return nil, nil
	case "escola":
		inep := soDigitos(r.PostFormValue("inep"))
		if inep == "" {
			// Sem INEP: cria os usuários e o computador fica com o nome que já tem; o
			// ambiente e a descrição não são usados (a página os esconde)
			if strings.TrimSpace(r.PostFormValue("inep")) != "" {
				return nil, errFormulario("Informe o INEP da escola (8 números).")
			}
			return []string{"--manter-nome"}, nil
		}
		if len(inep) != 8 {
			return nil, errFormulario("Informe o INEP da escola (8 números).")
		}
		sigla := r.PostFormValue("ambiente_escola")
		if !d.ambienteValido("escola", sigla) {
			return nil, errFormulario("Escolha o ambiente do computador na escola.")
		}
		if r.PostFormValue("inep_conferido") != inep {
			return nil, errFormulario("Clique em Consultar escola e confira o nome antes de continuar.")
		}
		situacao, escola := consultarINEP(c, inep)
		switch situacao {
		case "NAOENCONTRADA":
			return nil, errFormulario("Não encontramos nenhuma escola com o INEP " + inep + ". Verifique o código.")
		case "INVALIDO":
			return nil, errFormulario("O INEP informado é inválido.")
		}
		// SEMREDE: segue só com o INEP; o nome da escola fica em branco
		args := []string{"--id", "escola", inep, sigla, escola}
		if sigla == ambienteOutros {
			desc := descricaoLocal(r.PostFormValue("descricao_local"))
			if desc == "" {
				return nil, errFormulario("Em Outros, descreva o local do computador.")
			}
			args = append(args, "--descricao", desc)
		}
		return args, nil
	case "crede":
		n, err := strconv.Atoi(r.PostFormValue("crede"))
		if err != nil || n < 1 || n > 20 {
			return nil, errFormulario("Escolha a CREDE.")
		}
		sigla := r.PostFormValue("ambiente_crede")
		if !d.ambienteValido("crede", sigla) {
			return nil, errFormulario("Escolha o setor do computador na CREDE.")
		}
		return []string{"--id", "crede", fmt.Sprintf("%02d", n), sigla, ""}, nil
	}
	return nil, errFormulario("Escolha onde o computador fica: escola, CREDE ou SEDUC.")
}

// Login do outro usuário (digitado pelo técnico), como o criar_usuarios.sh aceita;
// vazio = nenhum. O criar_usuarios.sh confere de novo e recusa o que já existe.
var loginOutroValido = regexp.MustCompile(`^[a-z][a-z0-9_-]{2,31}$`)

func loginOutro(d dadosBoasVindas, digitado string) (string, error) {
	l := strings.ToLower(strings.TrimSpace(digitado))
	if l == "" {
		return "", nil
	}
	if !loginOutroValido.MatchString(l) {
		return "", errFormulario("Login do outro usuário inválido: use de 3 a 32 letras minúsculas sem acento, números, - ou _, começando por letra.")
	}
	if slices.Contains(d.Logins, l) {
		return "", errFormulario("O login " + l + " já está na lista: marque-o lá em vez de digitar.")
	}
	return l, nil
}

func fimBoasVindas(codigo int, _ map[string]string) ([][2]string, string) {
	switch {
	case senhaRecusada(codigo):
		return nil, "A senha do administrador não foi confirmada. Nenhum usuário foi criado."
	case codigo == 0:
		return nil, "Configuração concluída com sucesso! Reinicie o computador para aplicar o nome do computador e o tema."
	case codigo == 3:
		return nil, "O outro usuário não foi criado: o login já existe neste computador. Nada foi alterado. Escolha outro login."
	}
	return nil, "Erro durante a configuração. Detalhes em " + logUsuarios + "."
}

var paginaBoasVindas = &Pagina{
	Titulo: "Boas-vindas e usuários",
	Modelo: "boas-vindas.html",
	Dados:  func(c *Central) any { return lerBoasVindas(c) },
	Iniciar: func(c *Central, r *http.Request) (Comando, error) {
		d := lerBoasVindas(c)
		if d.Erro != "" {
			return Comando{}, errFormulario(d.Erro)
		}
		if d.Live {
			return Comando{}, errFormulario("A criação de usuários não funciona no modo de teste (Live). Instale o sistema primeiro.")
		}
		// SEDUC: sem usuários locais (o login é pelo AD); só encerra a pós-instalação
		if r.PostFormValue("tipo") == "seduc" {
			argv := []string{pkexec, filepath.Join(c.Scripts, "criar_usuarios.sh"), "--seduc"}
			return Comando{Argv: argv, Limite: 5 * time.Minute, Fim: fimBoasVindas,
				Mensagem: "Concluindo a configuração do computador..."}, nil
		}
		// Na ordem da lista, não na ordem do formulário: o primeiro define o computador.
		marcados := r.PostForm["usuario"]
		for _, m := range marcados {
			if !slices.Contains(d.Logins, m) {
				return Comando{}, errFormulario("Usuário desconhecido: " + m)
			}
		}
		var logins []string
		for _, l := range d.Logins {
			if slices.Contains(marcados, l) {
				logins = append(logins, l)
			}
		}
		outro, err := loginOutro(d, r.PostFormValue("usuario_outro"))
		if err != nil {
			return Comando{}, err
		}
		if len(logins) == 0 && outro == "" {
			return Comando{}, errFormulario("Marque pelo menos um usuário ou digite outro para continuar.")
		}
		if r.PostFormValue("confirmo") != "sim" {
			return Comando{}, errFormulario("Confirme que os usuários serão criados com a senha padrão.")
		}
		ident, err := argumentosIdentificacao(c, d, r)
		if err != nil {
			return Comando{}, err
		}
		argv := append([]string{pkexec, filepath.Join(c.Scripts, "criar_usuarios.sh")}, ident...)
		if outro != "" {
			argv = append(argv, "--outro", outro)
		}
		argv = append(argv, logins...)
		return Comando{Argv: argv, Limite: 30 * time.Minute, Fim: fimBoasVindas,
			Mensagem: "Criando usuários e configurando o computador..."}, nil
	},
	Acoes: map[string]func(*Central, map[string]string) error{
		"reiniciar": func(c *Central, _ map[string]string) error { return reiniciar() },
	},
	Formularios: map[string]func(*Central, *http.Request) error{
		// "Não mostrar mais ao entrar": a marca é do próprio administrador (welcome.sh)
		"exibir": func(c *Central, r *http.Request) error {
			opcao := "--mostrar"
			if r.PostFormValue("oculta") == "sim" {
				opcao = "--ocultar"
			}
			ctx, cancelar := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancelar()
			if err := exec.CommandContext(ctx, filepath.Join(c.Scripts, "welcome.sh"), opcao).Run(); err != nil {
				return errFormulario("Não foi possível gravar a escolha.")
			}
			return nil
		},
	},
	Consultas: map[string]func(*Central, *http.Request) any{
		"inep": func(c *Central, r *http.Request) any {
			inep := soDigitos(r.URL.Query().Get("inep"))
			if len(inep) != 8 {
				return map[string]string{"situacao": "INVALIDO"}
			}
			situacao, escola := consultarINEP(c, inep)
			return map[string]string{"situacao": situacao, "escola": escola, "inep": inep}
		},
	},
}
