import type { Directive } from 'vue'

// On a phone a wide table shows each row as a block of "heading: value" lines
// (the [data-stack-table] styles). This copies the column headings onto the cells,
// for the styles to print before each value.
function label(el: HTMLElement) {
  const headings = Array.from(el.querySelectorAll('thead th'), (th) => th.textContent?.trim() ?? '')
  for (const row of el.querySelectorAll('tbody tr')) {
    Array.from(row.children).forEach((cell, i) => {
      cell.setAttribute('data-label', headings[i] ?? '')
      cell.toggleAttribute('data-empty', !cell.textContent?.trim() && !cell.querySelector('button'))
    })
  }
}

export const vStackTable: Directive<HTMLElement> = {
  mounted(el) {
    // An attribute: Vue drops a class added by hand when the table's own classes
    // change, as they do with the theme.
    el.setAttribute('data-stack-table', '')
    label(el)
  },
  updated: label,
}
