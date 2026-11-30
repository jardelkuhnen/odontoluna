export interface ToothGroup {
  /** "Permanentes · Superior direito (11–18)". */
  label: string
  /** Códigos FDI do quadrante, do mais próximo da linha média ao mais distante. */
  teeth: string[]
}

/** Todos os dentes aceitos, agrupados por quadrante: permanentes 11–48 e decíduos 51–85. */
export function toothGroups(): ToothGroup[] {
  // Lado e arcada de cada quadrante FDI, na ordem em que o seletor lista.
  const quadrants = [
    { quadrant: 1, deciduous: false, name: 'Superior direito' },
    { quadrant: 2, deciduous: false, name: 'Superior esquerdo' },
    { quadrant: 3, deciduous: false, name: 'Inferior esquerdo' },
    { quadrant: 4, deciduous: false, name: 'Inferior direito' },
    { quadrant: 5, deciduous: true, name: 'Superior direito' },
    { quadrant: 6, deciduous: true, name: 'Superior esquerdo' },
    { quadrant: 7, deciduous: true, name: 'Inferior esquerdo' },
    { quadrant: 8, deciduous: true, name: 'Inferior direito' }
  ]
  // Dentes por quadrante: 8 permanentes (1–8) ou 5 decíduos (1–5).
  return quadrants.map(({ quadrant, deciduous, name }) => {
    const count = deciduous ? 5 : 8
    const teeth = Array.from({ length: count }, (_, i) => `${quadrant}${i + 1}`)
    return {
      label: `${deciduous ? 'Decíduos' : 'Permanentes'} · ${name} (${teeth[0]}–${teeth[count - 1]})`,
      teeth
    }
  })
}
