# Práticas de DevOps e SRE

Regras que este projeto segue. O escopo é um laboratório em GCP simulado com floci-gcp (k3s
local), com um nó e uma pessoa na operação.
Este documento define o que deve ser cumprido; ele não descreve o estado da implementação nem
resultados. Evidências de execução ficam no README.

- **Fase 1**: regra obrigatória neste laboratório.
- **Só em produção**: prática que faria sentido em ambiente real e fica fora do escopo aqui.

## 1. Portões de CI/CD

**Fase 1**

| Portão | Reprova quando |
|---|---|
| Testes da API | qualquer teste falha |
| CodeQL (SAST) | há alerta novo de severidade alta ou crítica |
| Trivy na imagem | há vulnerabilidade alta ou crítica com correção disponível |
| Trivy nos manifests | há configuração insegura alta ou crítica |
| Trivy no Terraform | há configuração insegura alta ou crítica |
| `terraform fmt -check` e `terraform validate` | há erro de formato ou de configuração |
| gitleaks | qualquer segredo é encontrado |
| Validação estática dos manifests | há manifesto inválido |

- Os portões rodam em Pull Request e na `main`. A publicação só ocorre a partir da `main`.
- A imagem é analisada antes de ser enviada ao registro.
- Um portão não é contornado com `continue-on-error`. Toda exceção é registrada no Git, com motivo e
  data de revisão.
- Execuções que escrevem no `demo` não rodam em paralelo.

**Só em produção:** ambientes de homologação, aprovação por segunda pessoa, testes de carga e DAST.

## 2. Cadeia de suprimentos

**Fase 1**

- Actions fixadas pelo SHA completo, com a versão em comentário: `uses: dono/action@<sha> # vX.Y.Z`.
- Charts, manifests de terceiros, imagens base e dependências Python com versão fixa.
- A imagem da API recebe como tag o SHA do commit. Tag publicada não é sobrescrita; `latest` é proibida.
- O workflow declara `permissions: contents: read` por padrão. Cada job amplia só o que precisa:

| Job | Permissão adicional |
|---|---|
| CodeQL | `security-events: write` |
| Publicação da imagem | `packages: write` |
| Atualização do `demo` | `contents: write` |

- O CI usa o `GITHUB_TOKEN` temporário, sem token pessoal. Segredo nunca vai para Git, imagem ou log.
- Código vindo de Pull Request não é executado com `pull_request_target`.
- Um segredo exposto é revogado primeiro; limpar o histórico vem depois.

**Só em produção:** assinatura e verificação de imagens, SBOM, atestado de proveniência, implantação por
digest e cofre de segredos.

## 3. GitOps

**Fase 1**

- `main` contém código, plataforma e manifests. `demo` contém o que o Argo CD aplica para a API.
- O `demo` só recebe: a `main` com a nova tag, gravadas pelo CI; os commits de demonstração (mudança
  inofensiva ou `ERROR_RATE`); e os `git revert` correspondentes. Código não é editado nele.
- Mudança de estado passa pelo Git. `kubectl` serve para inspeção; `apply`, `edit` ou `patch` manual nos
  recursos geridos não é permitido. A instalação inicial do Argo CD é a exceção. O cluster é criado e
  destruído somente por Terraform.
- Os pesos do `HTTPRoute` pertencem ao Argo Rollouts. O Argo CD os ignora com `ignoreDifferences` e
  `RespectIgnoreDifferences=true`.
- Forçar o *refresh* da Application é permitido: antecipa a leitura do Git, sem alterar o rollout.

**Só em produção:** repositório de configuração separado, um destino por ambiente e janelas de sync.

## 4. SLI e SLO

**Fase 1**

- **SLI de disponibilidade:** respostas não 5xx ÷ total de respostas dos endpoints de negócio.
  `/healthz`, `/readyz` e `/metrics` ficam fora da conta.
- **SLO do laboratório:** mais de 95% de respostas não 5xx na janela de execução, isto é, menos de 50
  erros a cada 1.000 chamadas. O orçamento de erro é de 5%.
- **Portão do canary:** taxa de 5xx abaixo de 5%, medida **somente nos pods do canary**. O limite
  acompanha o SLO, para que uma versão aprovada seja compatível com ele.
- **Por que isolar o canary:** com 50% de erro e 20% do tráfego, a taxa global seria de cerca de 10%. Um
  canary com 20% de erro apareceria como cerca de 4% e passaria numa medição global.

| Situação | Resultado exigido |
|---|---|
| Tráfego suficiente e 5xx abaixo de 5% | aprova |
| 5xx igual ou acima de 5% | reprova |
| Tráfego suficiente e nenhuma série 5xx | erro igual a 0%: aprova |
| Sem tráfego, resultado vazio ou NaN | reprova |

- Só o numerador (erros) pode assumir zero quando a série não existe; o total, nunca.
- Amostra mínima inicial: 100 chamadas ao canary por análise. Em janela de 60 s e peso de 20%, isso
  exige cerca de 8,4 chamadas/s no total. Os valores são ajustados com medição.

**Só em produção:** SLO mais rígido (por exemplo, 99,9% em 30 dias), SLO de latência, comparação com a
versão estável e alertas por consumo do orçamento de erro.

## 5. Rollback e runbook

**Fase 1**

- Análise reprovada aborta o rollout e devolve 100% do tráfego à versão estável, sem comando manual. Se
  alguém precisar agir para o tráfego voltar, o rollback falhou.
- Depois do abort, o `demo` ainda aponta para a versão ruim. O procedimento é:
  1. Confirmar que o Rollout está abortado e que a versão estável recebe todo o tráfego.
  2. Guardar evidências: estado do Rollout, `AnalysisRun`, eventos, logs do canary e painel.
  3. Identificar o commit que causou a falha no `demo`.
  4. Executar `git revert <commit>` e `git push`, sem reescrever o histórico.
  5. Conferir no Argo CD que a aplicação está sincronizada e saudável.
- Reverter o commit da tag ou da injeção, nunca o merge da `main`: reverter o merge faria o Git omitir
  aquelas mudanças nos merges seguintes. Defeito de código é corrigido na `main`.
- Reprovação por falta de dados: verificar gerador de carga, coleta do Prometheus e rótulos, nessa ordem.

**Só em produção:** escala de plantão, comunicação de incidente e postmortem sem culpados.

## 6. Observabilidade

**Fase 1**

- Métrica HTTP com `method`, `path` (modelo da rota) e `status`. URL crua e identificadores não viram
  rótulo.
- O `rollouts-pod-template-hash` chega às métricas para separar estável de canary.
- O painel mostra tráfego e taxa de erro por versão. Logs vão para a saída padrão, sem dados sensíveis.

**Só em produção:** histograma de latência, logs centralizados, traces, retenção longa e alertas.

## 7. Recursos e segurança dos pods

**Fase 1**

- Todo contêiner próprio declara `requests` e `limits` de memória e `requests` de CPU. Nos componentes
  de terceiros, os valores são definidos sempre que o manifesto permitir.
- O laboratório inteiro cabe em 2,5 GiB de RAM. Se não couber, o Grafana é o primeiro a sair.
- A API roda sem root, sem escalada de privilégio e com readiness e liveness configuradas.
- A retenção do Prometheus é curta, suficiente para a demonstração.

- O emulador e o k3s usam o socket do Docker e um contêiner privilegiado, e aceitam credencial sem
  validar. A porta do emulador é publicada só em `127.0.0.1`, o acesso externo às portas da API do k3s
  é bloqueado, e o ambiente é destruído ao fim do uso.

**Só em produção:** vários nós, autoscaling, `PodDisruptionBudget`, políticas de rede e de admissão.

## 8. Definição de pronto

Uma mudança está pronta quando:

- [ ] todos os portões de CI passam;
- [ ] comportamento novo tem teste, e versões novas estão fixadas;
- [ ] README ou runbook foram atualizados, se o uso ou a operação mudou.

A Fase 1 está pronta quando, além disso:

- [ ] a versão boa vai de 20% a 50% e a 100% sem ação manual;
- [ ] a versão ruim é abortada e o tráfego volta à estável sem ação manual;
- [ ] a análise sem dados reprova, com evidência;
- [ ] o consumo de memória foi medido e cabe no limite;
- [ ] o laboratório foi reproduzido do zero seguindo apenas o README;
- [ ] o README informa que a validação ocorreu em GCP simulado (floci-gcp), não em GKE, o que o
  emulador não aplica e que a falha é injetada.
