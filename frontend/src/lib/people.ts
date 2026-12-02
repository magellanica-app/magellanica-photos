import { api } from '../api/client'
import type { components } from '../api/schema'
import { t } from '../i18n'

export type Person = components['schemas']['PersonItem']

export const personName = (person: Person) => person.name || `${t('people.unnamed')} ${person.id}`

// All of the user's people; the server gives them in pages of 100.
export async function listPeople() {
  const rows: Person[] = []
  let batch: Person[]
  do {
    const { data } = await api.GET('/people', { params: { query: { after: rows.at(-1)?.id } } })
    if (!data) throw new Error()
    batch = data
    rows.push(...batch)
  } while (batch.length === 100)
  return rows
}
