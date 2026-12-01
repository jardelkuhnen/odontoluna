# Alvos da raiz. O backend tem o seu em api/Makefile (make -C api ...).
#
# Eval da skill security-audit (docs/security-audit-eval.md). Roda sob
# demanda, nunca na CI: gasta tokens e leva minutos.

EVAL_DIR   := evals/security-audit
EVAL_OUT   ?= $(HOME)/security-audit-skill/$(shell date -u +%Y%m%dT%H%M%SZ)
FINDINGS   ?= $(EVAL_OUT)/findings.json

.PHONY: bench eval-security eval-security-compare eval-security-test

# Atalho da raiz: o mesmo alvo que `make -C api bench`.
bench:
	$(MAKE) -C api bench

# Auditoria completa da skill sobre a fixture, saída fora do repositório.
eval-security:
	@mkdir -p "$(EVAL_OUT)"
	claude -p --add-dir "$(EVAL_OUT)" --permission-mode acceptEdits \
	  "Use a skill security-audit em modo de auditoria completa (full audit mode) sobre $(EVAL_DIR)/fixture. Escreva toda a saída, inclusive findings.json, em $(EVAL_OUT). Não altere nada dentro do repositório."
	@$(MAKE) --no-print-directory eval-security-compare FINDINGS="$(FINDINGS)" EVAL_OUT="$(EVAL_OUT)"

# Só compara um findings.json existente: make eval-security-compare FINDINGS=<caminho>
eval-security-compare:
	@test -f "$(FINDINGS)" || { echo "findings.json não encontrado: $(FINDINGS)"; exit 1; }
	node $(EVAL_DIR)/compare.mjs "$(FINDINGS)" --json "$(dir $(FINDINGS))eval-result.json" | tee "$(dir $(FINDINGS))eval-report.md"

# Testes do comparador (rápidos, sem rede).
eval-security-test:
	node --test $(EVAL_DIR)/compare.test.mjs

