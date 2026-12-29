# Decisões técnicas

Cada decisão registra o que foi escolhido, por quê, o que foi descartado e quando seria revista.

## D1. API em Go

- **Decisão:** a API e o gerador de carga são escritos em Go, com `net/http` da biblioteca padrão e
  `prometheus/client_golang` para as métricas.
- **Por quê:**
  - **Menor consumo de memória:** pesa em um laboratório que precisa caber em 2,5 GiB.
  - **Maior desempenho:** código compilado, sem interpretador em execução.
  - **Concorrência eficiente:** goroutines atendem muitas requisições simultâneas com baixo custo.
  - **Distribuição simples:** um binário estático, em uma imagem mínima, serve a API e gera a carga.
- **Descartado:** Python com FastAPI. Exige menos código para uma API deste tamanho, mas leva o
  interpretador e as dependências para a imagem.
- **Limite:** memória e desempenho são características esperadas da linguagem. Não foram medidos nem
  comparados neste projeto.
- **Mudaria se:** a aplicação dependesse de bibliotecas disponíveis principalmente em outra linguagem.

## D2. GCP simulado com floci-gcp

- **Decisão:** o cluster é criado por Terraform, com o provider do Google, contra o floci-gcp. Por trás há
  um k3s real em contêiner.
- **Por quê:** mantém o fluxo de infraestrutura como código do GCP sem conta nem faturamento.
- **Descartado:** kind, mais simples, mas sem a camada de Terraform.
- **Limite:** não é GKE. Node pools não criam nós, e rede privada e autoscaling não são aplicados.
- **Exige na máquina:** Docker publicando em `127.0.0.1` por padrão e
  `fs.inotify.max_user_instances` de pelo menos 512.

## D3. Gateway API do k3s e Traefik próprio

- **Decisão:** usar os CRDs que o k3s instala e o Traefik 3.8.2 pelo chart 43.3.1, entregue pelo Argo CD.
- **Por quê:** evita disputar os mesmos CRDs com o k3s.
- **Mudaria se:** o plugin do Argo Rollouts exigisse uma versão do Gateway API que o k3s não traz.

## D4. Ferramentas do CI por binário conferido

- **Decisão:** Trivy, gitleaks e kubeconform são baixados da release oficial e conferidos por checksum.
  As actions usadas são fixadas por SHA de commit.
- **Por quê:** menos código de terceiros com acesso ao repositório, e o mesmo script roda na máquina local.
- **Limite:** o checksum vem da mesma release do binário.

## D5. Redes autorizadas declaradas, não aplicadas

- **Decisão:** o Terraform declara apenas `127.0.0.1/32` como rede autorizada da API.
- **Limite:** o emulador guarda a configuração e não a aplica. A proteção efetiva é a porta publicada só
  no loopback.

## D6. Análise do canary

- **Decisão:** reprovar com 5% ou mais de 5xx nos pods do canary, ou com menos de 100 chamadas em 60 s.
- **Por quê:** medir só o canary evita que a versão estável dilua os erros, e sem amostra não há o que
  aprovar.
- **Limite:** olha apenas a taxa de erro. Latência e comparação com a estável ficam de fora.

## D7. Grafana no limite da memória

- **Decisão:** manter o Grafana, somente leitura e sem senha, acessível só por `port-forward`.
- **Medido:** entre 2,48 e 2,60 GiB no total (emulador e cluster), no limite ou um pouco acima dos
  2,5 GiB previstos para o laboratório. O
  Grafana 13.4.1 precisou de 384 Mi: com 200 Mi era encerrado por falta de memória.
- **Mudaria se:** a máquina não tivesse cerca de 3 GB livres: o Grafana é o primeiro a sair.

## D8. Diagnóstico com as chaves e a escrita em jobs separados

- **Decisão:** o job que chama o modelo só lê o repositório; o que comenta não tem chaves. Os dois usam
  o código da `main`, e falha de PR de fork não é analisada.
- **Por quê:** logs e diffs são texto não confiável e podem tentar instruir o modelo. Sem ferramentas e
  sem permissão de escrita, o pior efeito é um comentário errado.
- **Limite:** o comentário continua sendo texto de um modelo; menções, imagens e links são neutralizados.

## D9. Evidências do canary coletadas na máquina local

- **Decisão:** o laboratório não é alcançável pelo GitHub Actions, então um script coleta logs, eventos e
  diff, limpa os segredos e dispara o workflow.
- **Por quê:** não expor o cluster nem levar chaves de modelo para a máquina.
- **Limite:** os pods do canary ficam 180 s depois do abort (`abortScaleDownDelaySeconds`).
