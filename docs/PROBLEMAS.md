# Problemas encontrados

Somente problemas que ocorreram, com sintoma, causa e correção.

## Imagem oficial do floci-gcp não inicia

- **Sintoma:** o contêiner sai com código 127 e a mensagem `CPU ISA level is lower than required`.
- **Causa:** a imagem oficial é um binário nativo que exige AVX2. A máquina virtual expõe uma CPU
  genérica do QEMU, sem AVX.
- **Correção:** `scripts/build-emulator.sh` compila a variante em Java da mesma versão quando a CPU não
  tem AVX2.
- **Resolvido na origem:** com o tipo de CPU da VM alterado para `host`, a imagem oficial inicia.

## Sem BuildKit, o Dockerfile do emulador falha

- **Sintoma:** `the --chmod option requires BuildKit`.
- **Correção:** o script troca `COPY --chmod` por um `RUN chmod` antes de compilar.

## API do cluster exposta em todas as interfaces

- **Sintoma:** a porta 6550 do k3s escuta em `0.0.0.0`, e o emulador aceita qualquer token como
  administrador.
- **Causa:** o contêiner do k3s nasce na rede `bridge` padrão e só depois é ligado à rede do
  laboratório. A opção `host_binding_ipv4` da rede do laboratório não se aplica.
- **Correção:** definir `{ "ip": "127.0.0.1" }` em `/etc/docker/daemon.json` e reiniciar o Docker, o que
  muda o padrão da rede `bridge` para todos os contêineres da máquina. Verificado com um contêiner de
  teste na mesma disposição de redes; falta confirmar com o cluster.
- **Proteção:** `scripts/up.sh` detecta a exposição e destrói o ambiente.

## k3s encerra com `too many open files`

- **Sintoma:** o contêiner do cluster sai com código 1 segundos depois de o Terraform concluir, e o log
  mostra `inotify_init: too many open files`.
- **Causa:** `fs.inotify.max_user_instances=128`, limite já dividido com outro cluster kind na máquina.
- **Correção:** elevar o limite para 512 com `sysctl`. `scripts/up.sh` verifica o valor antes de começar.

## CRDs do Gateway API em conflito

- **Sintoma:** `kubectl apply --server-side` dos CRDs do Gateway API falha com conflito de campos.
- **Causa:** o k3s 1.37 já instala os CRDs padrão (v1.6.3), mesmo com o Traefik embutido desligado.
- **Correção:** usar os CRDs do k3s. O Traefik 3.8.2 aceitou o `GatewayClass` e programou o `Gateway`.

## Chart do Traefik recusa `service.type`

- **Sintoma:** a Application fica `Unknown`, com `additional properties 'type' not allowed`.
- **Correção:** o chart 43.3.1 usa `service.spec.type`.

## Nó fantasma após reiniciar o emulador

- **Sintoma:** o cluster recriado aparece com dois nós.
- **Causa:** o emulador guarda o estado em memória e reaproveita o volume do k3s anterior.
- **Correção:** `up.sh` e `down.sh` removem o contêiner e o volume antigos.

## Primeiro envio ao GHCR recusado

- **Sintoma:** no primeiro run, as camadas sobem e o envio do manifesto termina em `denied`.
- **Causa:** não determinada. O job tinha `packages: write`.
- **Correção:** reexecutar os jobs que falharam (`gh run rerun --failed`) publicou a imagem.

## Application `api` fica `OutOfSync` depois de um canary

- **Sintoma:** após os rollouts, o `HTTPRoute` aparece divergente, embora os pesos estejam ignorados.
- **Causa:** o Kubernetes preenche `group`, `kind` e `matches`, que o Git não declarava.
- **Correção:** declarar os três em `deploy/app/httproute.yaml`; `scripts/e2e.sh` passou a exigir
  `Synced` depois de cada caso.

## Grafana reinicia com `OOMKilled`

- **Sintoma:** readiness falhando e reinícios com limite de 200 Mi.
- **Correção:** limite de 384 Mi.

## `scripts/kubeconfig.sh` fora do Git

- **Sintoma:** em um clone novo, `up.sh` cria o cluster e termina com `No such file or directory`.
- **Causa:** o padrão `kubeconfig*` do `.gitignore` também casava com o script.
- **Correção:** exceção no `.gitignore` e `scripts/repo_test.sh` no CI.

## Falhas encontradas em revisão dos scripts

Nenhuma foi observada em execução; todas foram reproduzidas ou demonstradas por teste antes da correção.

- Um run antigo do CI, reexecutado, voltava a tag da imagem no `demo` (`promote_test.sh`).
- O teste de ponta a ponta revertia o último commit do `demo`, que podia ser o do CI, e deixava a falha
  injetada (`e2e_test.sh`).
- A checagem de porta exposta considerava seguro um erro do `docker port` (`guard_test.sh`).

## Trivy não avalia o pod do `Rollout`

- **Sintoma:** com `readOnlyRootFilesystem: false` no `Rollout`, a checagem passa; a mesma mudança num
  `Deployment` reprova.
- **Causa:** o Trivy não aplica as regras de pod a esse recurso personalizado.
- **Situação:** aberto. O pod da API não é coberto por essa checagem.

## gitleaks reprova chaves falsas de teste

- **Sintoma:** o `validate` acusa chaves privadas nos testes da limpeza de segredos.
- **Causa:** as chaves são falsas, mas têm o formato verdadeiro, e a busca percorre o histórico.
- **Correção:** `.gitleaksignore` com as três ocorrências. Elas citam o commit, então o histórico não
  pode ser reescrito sem atualizar o arquivo.

## Documentos ocupavam o espaço do código no pedido ao modelo

- **Sintoma:** num diff grande, ordenado por caminho, `docs/` e `go.sum` vinham antes de `internal/` e o
  corte descartava o código. Encontrado em revisão, antes de qualquer execução.
- **Correção:** documentos e `go.sum` vão para o fim do diff, e o contexto do canary avisa quando há
  corte.
