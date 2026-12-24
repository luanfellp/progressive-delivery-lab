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
