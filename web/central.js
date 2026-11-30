// Central do Suporte SEDUC: sinal de vida (fechar a janela encerra a Central),
// abrir itens ainda em yad e acompanhar tarefas.
"use strict";

function postar(url) {
  return fetch(url, { method: "POST", credentials: "same-origin" });
}

setInterval(function () { postar("/sinal").catch(function () {}); }, 20000);

document.addEventListener("DOMContentLoaded", function () {
  var nota = document.getElementById("nota");

  // Copiar o texto de um campo (ex.: caminho do driver do CryptoID para a Web PKI)
  document.querySelectorAll("[data-copiar]").forEach(function (b) {
    b.addEventListener("click", function () {
      var campo = document.getElementById(b.dataset.copiar);
      if (!campo) return;
      var pronto = function () {
        b.textContent = "Copiado";
        setTimeout(function () { b.textContent = "Copiar"; }, 2500);
      };
      campo.focus();
      campo.select();
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(campo.value).then(pronto, function () {
          if (document.execCommand("copy")) pronto();
        });
      } else if (document.execCommand("copy")) {
        pronto();
      }
    });
  });

  document.querySelectorAll("[data-abrir]").forEach(function (b) {
    b.addEventListener("click", function () {
      var nome = b.querySelector(".nome").textContent;
      b.disabled = true;
      postar("/abrir/" + encodeURIComponent(b.dataset.abrir)).then(function (r) {
        if (nota) nota.textContent = r.ok ? "Abrindo " + nome + "..." : "Não foi possível abrir " + nome + ".";
      }).catch(function () {
        if (nota) nota.textContent = "Não foi possível abrir " + nome + ".";
      }).finally(function () {
        setTimeout(function () { b.disabled = false; }, 2500);
      });
    });
  });

  // Boas-vindas: nome da escola pelo INEP antes de criar os usuários
  var consulta = document.querySelector("[data-consultar-inep]");
  if (consulta) {
    var campoInep = document.getElementById("inep");
    var conferido = document.getElementById("inep_conferido");
    var achada = document.getElementById("escola-encontrada");
    campoInep.addEventListener("input", function () {
      conferido.value = "";
      achada.textContent = "";
    });
    consulta.addEventListener("click", function () {
      var codigo = campoInep.value.replace(/\D/g, "");
      conferido.value = "";
      if (codigo.length !== 8) {
        achada.textContent = "O INEP tem 8 números.";
        return;
      }
      consulta.disabled = true;
      achada.textContent = "Consultando o INEP " + codigo + "...";
      fetch(consulta.dataset.consultarInep + "?inep=" + codigo, { credentials: "same-origin" }).then(function (r) {
        return r.json();
      }).then(function (e) {
        if (e.situacao === "ESCOLA") {
          achada.textContent = "Escola encontrada: " + e.escola;
          conferido.value = codigo;
        } else if (e.situacao === "SEMREDE") {
          achada.textContent = "Não foi possível consultar o INEP agora (sem internet?). Pode continuar: o computador fica com o INEP, sem o nome da escola.";
          conferido.value = codigo;
        } else if (e.situacao === "NAOENCONTRADA") {
          achada.textContent = "Nenhuma escola encontrada com o INEP " + codigo + ". Verifique o código.";
        } else {
          achada.textContent = "O INEP informado é inválido.";
        }
      }).catch(function () {
        achada.textContent = "Não foi possível consultar o INEP.";
      }).finally(function () {
        consulta.disabled = false;
      });
    });
  }

  // Filtro de uma lista de opções (ex.: impressoras do servidor): esconde as que não têm
  // o texto no nome ou na descrição, sem acento nem maiúsculas; as marcadas continuam à vista
  var semAcento = function (t) {
    return t.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase();
  };
  document.querySelectorAll("[data-filtrar]").forEach(function (campo) {
    var lista = document.getElementById(campo.dataset.filtrar);
    if (!lista) return;
    var opcoes = Array.prototype.slice.call(lista.querySelectorAll("label.opcao"));
    var vazio = lista.querySelector("[data-filtro-vazio]");
    var total = campo.parentNode.querySelector("[data-filtro-total]");
    var filtrar = function () {
      var termos = semAcento(campo.value.trim()).split(/\s+/).filter(Boolean);
      var vistas = 0;
      opcoes.forEach(function (o) {
        var texto = semAcento(o.textContent);
        var marcada = o.querySelector("input:checked");
        var mostra = marcada || termos.every(function (t) { return texto.indexOf(t) >= 0; });
        o.hidden = !mostra;
        if (mostra) vistas++;
      });
      if (vazio) vazio.hidden = vistas > 0;
      if (total) total.textContent = termos.length ? vistas + " de " + opcoes.length : opcoes.length + " impressoras";
    };
    campo.addEventListener("input", filtrar);
    // Enter no campo não envia o formulário (instalaria as marcadas sem querer)
    campo.addEventListener("keydown", function (e) { if (e.key === "Enter") e.preventDefault(); });
    filtrar();
  });

  // Formulário de uma opção só (ex.: "Não mostrar mais ao entrar"): grava ao marcar
  document.querySelectorAll("form[data-auto] input[type=checkbox]").forEach(function (c) {
    c.addEventListener("change", function () { c.form.submit(); });
  });

  var caixa = document.querySelector("[data-tarefa]");
  if (!caixa) return;
  var id = caixa.dataset.tarefa;
  var msg = caixa.querySelector(".mensagem");
  var barra = caixa.querySelector(".barra");

  caixa.querySelectorAll("[data-acao]").forEach(function (b) {
    b.addEventListener("click", function () {
      b.disabled = true;
      postar("/tarefa/" + id + "/" + b.dataset.acao).finally(function () {
        setTimeout(function () { b.disabled = false; }, 2000);
      });
    });
  });

  function atualizar() {
    fetch("/tarefa/" + id + "/estado", { credentials: "same-origin" }).then(function (r) {
      return r.json();
    }).then(function (e) {
      msg.textContent = e.mensagem || "";
      barra.setAttribute("aria-valuenow", e.percentual);
      barra.firstElementChild.style.width = e.percentual + "%";
      // Sem percentual ainda: a faixa corre, para não parecer travado.
      barra.classList.toggle("indeterminada", !e.fim && !e.percentual);
      // Saída ao vivo (Atualizar o sistema): acompanha o fim, a não ser que a pessoa
      // tenha rolado para cima para ler.
      var saida = caixa.querySelector("[data-saida]");
      if (saida && e.saida !== undefined && saida.textContent !== e.saida) {
        var noFim = saida.scrollHeight - saida.scrollTop - saida.clientHeight < 40;
        saida.textContent = e.saida;
        if (noFim) saida.scrollTop = saida.scrollHeight;
      }
      if (!e.fim) { setTimeout(atualizar, 1000); return; }
      barra.hidden = true;
      caixa.querySelectorAll("[data-enquanto]").forEach(function (p) { p.hidden = true; });
      caixa.querySelectorAll("[data-se]").forEach(function (b) {
        b.hidden = (e.resultado || {})[b.dataset.se] !== "1";
      });
      caixa.querySelectorAll("[data-aviso]").forEach(function (a) {
        a.textContent = e.aviso || "";
        a.hidden = !e.aviso;
      });
      caixa.querySelectorAll(".relatorio").forEach(function (tab) {
        var corpo = tab.querySelector("tbody");
        corpo.textContent = "";
        (e.relatorio || []).forEach(function (l) {
          var tr = document.createElement("tr");
          l.forEach(function (v) {
            var td = document.createElement("td");
            td.textContent = v;
            tr.appendChild(td);
          });
          if (/FALHA/.test(l[1])) tr.className = "falha";
          corpo.appendChild(tr);
        });
        tab.hidden = !(e.relatorio && e.relatorio.length);
      });
      // Com relatório ou aviso, a mensagem final do script ("Concluído") e o código de
      // saída só confundem: o resultado está na tabela e o detalhe, no log.
      var temResumo = !!(e.aviso || (e.relatorio && e.relatorio.length));
      if (temResumo) msg.hidden = true;
      caixa.querySelectorAll("details").forEach(function (d) { d.hidden = temResumo; });
      if (e.ok) {
        msg.hidden = true;
        caixa.querySelectorAll("[data-campo]").forEach(function (c) {
          c.textContent = (e.resultado || {})[c.dataset.campo] || "";
        });
        caixa.querySelector(".concluido").hidden = false;
      } else {
        var registro = caixa.querySelector(".registro");
        if (registro) registro.textContent = e.registro || "";
        caixa.querySelector(".falhou").hidden = false;
      }
    }).catch(function () { setTimeout(atualizar, 1500); });
  }
  atualizar();
});
