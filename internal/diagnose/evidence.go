package diagnose

// Evidence é o que se sabe de uma falha. Todos os campos de texto são entrada não confiável.
type Evidence struct {
	Kind, SHA           string // Kind: "ci" ou "canary"
	PR                  int
	Context, Logs, Diff string
	DiffErr             error // por que o diff do CI ficou de fora; vai para o log, não para o modelo
}
