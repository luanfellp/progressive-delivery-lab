# Canary pelo Git (scripts/e2e.sh)

Saída de 24/12/2026, a partir de um clone novo do repositório, com o Argo CD lendo o GitHub e a imagem
publicada pelo CI. Pesos na ordem `estável canary`.

## Versão boa e versão ruim (50% de erro injetado)

```text
14:08:18 == bom
14:08:21 enviado ao demo: 0dd0bd2 chore(demo): entrega uma versão boa
14:08:27 Paused passo=1 pesos=80 20
14:10:00 Paused passo=4 pesos=50 50
14:11:29 Healthy passo=6 pesos=100 0
14:11:29 OK: versão boa promovida a 100%
14:11:29 == ruim
14:11:32 enviado ao demo: ae4ea97 chore(demo): injeta 50% de erro
14:11:38 Paused passo=1 pesos=80 20
14:13:06 Degraded passo=0 pesos=100 0
14:13:07 OK: versão ruim abortada, tráfego na estável
14:13:10 enviado ao demo: 8173fc9 revert(demo): remove a taxa de erro injetada
14:13:10 Degraded passo=0 pesos=100 0
14:13:15 Healthy passo=6 pesos=100 0
14:13:15 OK: git revert devolve o rollout ao estado saudável
```

## Sync e segundo commit no meio do canary

```text
14:13:17 == sync
14:13:21 enviado ao demo: dae76a2 chore(demo): entrega a primeira de duas versões
14:13:30 OK: sync manual concluído com os pesos em 80/20
14:14:57 enviado ao demo: 86eec41 chore(demo): entrega a segunda versão no meio do canary
14:15:02 OK: a revisão nova recomeçou em 20%
14:15:02 Paused passo=1 pesos=80 20
14:16:31 Paused passo=4 pesos=50 50
14:17:59 Healthy passo=6 pesos=100 0
```

Ao fim das execuções a Application `api` estava `Synced` e `Healthy`.
