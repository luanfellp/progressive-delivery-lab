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
