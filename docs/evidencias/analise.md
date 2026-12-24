# Casos em que a análise ou o rollout precisam reprovar

Executados em 24/12/2026 no cluster local, com a imagem construída na própria máquina e `kubectl apply`,
antes da entrega por Git.

| Caso | Como foi provocado | Resultado |
|---|---|---|
| Erro acima do limite | `ERROR_RATE=0.5` | `AnalysisRun` `Failed`, 40% de 5xx medidos; rollout abortado |
| Sem tráfego | gerador de carga com 0 réplicas | `Failed`, consulta vazia; rollout abortado |
| Pouca amostra | gerador com 1 requisição/s | `Failed`, consulta vazia; rollout abortado |
| Configuração inválida | `ERROR_RATE=abc` | pod em `CrashLoopBackOff`; abortado por prazo, estável respondendo 200 |

Em todos, os pesos terminaram em `100 0` (estável, canary).
