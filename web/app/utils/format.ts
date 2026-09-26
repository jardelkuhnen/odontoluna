/**
 * Formata centavos como Real (`150000` → `R$ 1.500,00`).
 * Dinheiro trafega sempre em centavos inteiros (AGENTS.md §8).
 */
export function formatMoney(cents: number): string {
  return new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' })
    .format(cents / 100)
}
