# Canary pelo Git (scripts/e2e.sh)

Saída de 24/12/2026, com o Argo CD lendo o GitHub. Pesos na ordem `estável canary`.

## Versão boa e versão ruim (50% de erro injetado)

```text
13:32:30 == bom
13:32:33 enviado ao demo: 60b50ef chore(demo): entrega uma versão boa
13:32:38 Paused passo=1 pesos=80 20
13:34:07 Paused passo=4 pesos=50 50
13:35:35 Healthy passo=6 pesos=0 100
13:35:35 OK: versão boa promovida a 100%
13:35:35 == ruim
13:35:38 enviado ao demo: 17ad8a4 chore(demo): injeta 50% de erro
13:35:44 Paused passo=1 pesos=80 20
13:37:12 Degraded passo=0 pesos=100 0
13:37:12 OK: versão ruim abortada, tráfego na estável
13:37:15 enviado ao demo: e036fe4 revert(demo): remove a taxa de erro injetada
13:37:15 Degraded passo=0 pesos=100 0
13:37:21 Healthy passo=6 pesos=100 0
13:37:21 OK: git revert devolve o rollout ao estado saudável
```

## Sync e segundo commit no meio do canary

```text
13:37:24 == sync
13:37:27 enviado ao demo: e6221b5 chore(demo): entrega a primeira de duas versões
13:37:53 OK: sync manual manteve os pesos em 80/20
13:37:56 enviado ao demo: 2604fb6 chore(demo): entrega a segunda versão no meio do canary
13:38:01 OK: a revisão nova recomeçou em 20%
13:38:01 Paused passo=1 pesos=80 20
13:39:30 Paused passo=4 pesos=50 50
13:40:59 Healthy passo=6 pesos=100 0
```

Na linha `Healthy passo=6 pesos=0 100` o rollout acabou de concluir e a rota ainda não tinha voltado
para o serviço estável. Ao fim destas execuções a Application ficou `OutOfSync`
(ver [problemas](../PROBLEMAS.md)).
