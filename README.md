# Entrega progressiva com rollback automático

Uma API em Go entregue por GitHub Actions e Argo CD, com canary de 20% → 50% → 100% e retorno
automático à versão estável quando a taxa de erro passa do limite.

> **Onde roda:** em um **GCP simulado** ([floci-gcp](https://github.com/floci-io/floci-gcp)) na máquina
> local. Não é GKE nem nuvem: há um único k3s em contêiner, e node pools, redes autorizadas e afins são
> guardados pelo emulador, não aplicados. A versão ruim é produzida por **falha injetada**
> (`ERROR_RATE`), porque um defeito comum seria barrado pelos testes antes de chegar ao canary.

Continuação do [gke-gitea-observability](https://github.com/luanfellp/gke-gitea-observability), onde o
canary foi descartado porque a aplicação tinha uma réplica e banco em disco. Aqui a API não tem estado.

## Como funciona

```text
push na main ─> testes, CodeQL, Trivy, gitleaks ─> imagem no GHCR ─> tag no branch demo

gerador de carga ─> Traefik ── HTTPRoute (pesos) ─┬─> api-stable
                                                  └─> api-canary
Argo CD (lê o Git) ─> Rollout <─ Argo Rollouts ─ consulta ─ Prometheus <─ /metrics
```

A análise aprova um passo só com **pelo menos 100 chamadas ao canary** em 60 s e **menos de 5% de 5xx**.
Sem dados, reprova.

## Reproduzir

Requisitos: Linux amd64, Docker, Terraform 1.9 ou mais novo, `git`, `curl`, `python3` e cerca de 2,5 GB
de RAM livres.

São dois ajustes na máquina, com `sudo`. **Atenção ao primeiro:** reiniciar o Docker para os contêineres
em execução, e a partir daí **todo** contêiner publicado sem endereço explícito fica acessível só pela
própria máquina. O comando sobrescreve o `daemon.json`; se o seu já existe, apenas acrescente a chave `ip`.

```bash
echo '{ "ip": "127.0.0.1" }' | sudo tee /etc/docker/daemon.json && sudo systemctl restart docker
```

```bash
echo 'fs.inotify.max_user_instances=512' | sudo tee /etc/sysctl.d/99-inotify.conf && sudo sysctl --system
```

Depois:

```bash
scripts/up.sh && scripts/platform.sh && bin/kubectl --kubeconfig .local/kubeconfig apply -f argocd/root.yaml
```

Isso já mostra o laboratório lendo este repositório. O teste de ponta a ponta envia commits ao branch
`demo`, então precisa de um fork seu:

1. Faça o fork e, na aba **Actions** dele, habilite os workflows.
2. Rode `scripts/set-repo-url.sh <dono/repositorio>`, faça commit e **push**. O push dispara o CI, que
   publica a imagem e cria o `demo`.
3. Com o CI verde, torne público o pacote da imagem nas configurações do GitHub.
4. Aplique de novo o `argocd/root.yaml`, agora apontando para o fork, e espere as Applications ficarem
   `Synced`.
5. Rode o teste:

```bash
scripts/e2e.sh
```

Para ver o painel em `http://localhost:3000`:

```bash
bin/kubectl --kubeconfig .local/kubeconfig -n monitoring port-forward svc/grafana 3000:3000
```

Para destruir tudo:

```bash
scripts/down.sh
```

**Segurança:** o emulador usa o socket do Docker, o k3s roda privilegiado e qualquer token é aceito como
administrador. Por isso `up.sh` não começa se o Docker não publicar em `127.0.0.1` por padrão, e destrói o
ambiente se a API do cluster escutar fora do loopback. Destrua o ambiente ao terminar.

## Evidências e documentação

- [Canary pelo Git](docs/evidencias/e2e.md) e [casos de reprovação](docs/evidencias/analise.md)
- [Decisões técnicas](docs/DECISOES.md)
- [Problemas encontrados](docs/PROBLEMAS.md)
- [Práticas de DevOps e SRE](docs/PRATICAS.md) e [como contribuir](CONTRIBUTING.md)
