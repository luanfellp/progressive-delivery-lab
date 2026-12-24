# Como contribuir

Convenções de commits, branches e conteúdo deste repositório. As regras de entrega e operação estão em
[docs/PRATICAS.md](docs/PRATICAS.md).

## Commits

As mensagens seguem o [Conventional Commits](https://www.conventionalcommits.org/pt-br/), em português:

```text
<tipo>(<escopo opcional>): <descrição>

<corpo opcional: o motivo da mudança>

<rodapé opcional: referência a issue ou BREAKING CHANGE>
```

| Tipo | Quando usar |
|---|---|
| `feat` | nova capacidade da API ou da plataforma |
| `fix` | correção de defeito |
| `docs` | somente documentação |
| `test` | somente testes |
| `refactor` | mudança interna sem alterar comportamento |
| `perf` | melhoria de desempenho |
| `build` | Dockerfile, dependências e empacotamento |
| `ci` | workflows e verificações |
| `chore` | manutenção que não se encaixa nos demais |
| `revert` | reversão de um commit |

Escopos sugeridos: `api`, `canary`, `argocd`, `observabilidade`, `carga`, `demo`.

### Regras

- Descrição no imperativo, em minúsculas, sem ponto final e com até 72 caracteres na primeira linha.
- O corpo explica o motivo; o diff já mostra o que mudou.
- Um commit trata de um assunto e deixa o projeto funcionando. Se a descrição precisa de "e", avalie
  dividir.
- Teste e código do mesmo comportamento vão no mesmo commit.
- Formatação não se mistura com mudança de comportamento.
- A mensagem só afirma o que foi feito ou verificado.
- O autor é a pessoa responsável pela mudança, com nome e e-mail configurados no Git.
- Mensagens e descrições de Pull Request não levam trailers `Co-Authored-By` de ferramentas nem
  assinaturas do tipo "gerado por".
- Única exceção de autoria: os commits de atualização de tag no `demo`, feitos pela identidade do CI.

### Exemplos

```text
feat(api): expõe a versão na resposta
fix(canary): reprova a análise quando não há tráfego
ci: fixa as actions pelo SHA do commit
docs: descreve o procedimento após um abort
revert(demo): remove a taxa de erro injetada
```

Evite `ajustes`, `wip`, `update` e mensagens que listam vários assuntos.

## Branches

| Branch | Uso |
|---|---|
| `main` | código, plataforma e manifests; sempre em estado publicável |
| `demo` | estado que o Argo CD aplica para a API |
| `<tipo>/<descricao-curta>` | trabalho em andamento, por exemplo `feat/metricas-http` |

- Branches de trabalho partem da `main`, duram pouco e voltam por Pull Request com o CI aprovado.
- O Pull Request informa o que muda, por que muda e como foi verificado.
- O `demo` recebe push direto apenas do CI, dos commits de demonstração e dos respectivos reverts.
- O histórico publicado de `main` e `demo` não é reescrito: `push --force` é proibido nas duas.
- O `demo` nunca é mesclado de volta na `main`.

## Antes de cada commit

- [ ] Ler `git status` e `git diff --staged`.
- [ ] Adicionar arquivos pelo nome, sem `git add .` às cegas.
- [ ] Executar os testes da API, se o código mudou.
- [ ] Validar os manifests alterados.
- [ ] Verificar se há segredos com o gitleaks.
- [ ] Confirmar que imagens, actions e dependências novas têm versão fixada.
- [ ] Atualizar a documentação técnica afetada.

As verificações locais antecipam os erros, mas não substituem os portões do CI.

## O que nunca vai para o Git

- **Segredos:** senhas, tokens, chaves, certificados privados, kubeconfig e arquivos `.env` com valores
  reais. Modelos como `.env.example` só contêm valores fictícios.
- **Material de trabalho:** documentos de análise, rascunhos, planos, specs, notas de sessão,
  transcrições de conversas e configurações pessoais de ferramentas.
- **Dados do ambiente pessoal:** caminhos locais, endereços internos e capturas que os revelem.
- **Arquivos gerados:** ambientes virtuais, caches, binários e relatórios locais.

Os caminhos desses arquivos constam no `.gitignore`. Se um segredo for enviado por engano,
**revogue-o imediatamente**; remover o arquivo em um novo commit não basta.

## O que pode ser publicado como documentação

Documentos técnicos úteis a quem usa, opera ou estuda o projeto: README, arquitetura, decisões técnicas,
práticas, runbooks e evidências de execução. O texto deve se sustentar sozinho, sem depender de
conversas ou de contexto pessoal, e não pode apresentar como testado algo que não foi.
