import { api } from '../api/client'
import type { components } from '../api/schema'
import { t } from '../i18n'

export type Person = components['schemas']['PersonItem']

export const personName = (person: Person) => person.name || `${t('people.unnamed')} ${person.id}`

// The server gives people in pages of this size, in the order of their ids.
const PAGE = 100

// The people after the given one, or the first page.
export async function peoplePage(after?: number) {
  const { data } = await api.GET('/people', { params: { query: { after } } })
  if (!data) throw new Error()
  return { people: data, more: data.length === PAGE }
}

// One person, or undefined if they are gone: the page that starts just before their id begins with them.
export async function findPerson(id: number) {
  const { people } = await peoplePage(id - 1)
  return people[0]?.id === id ? people[0] : undefined
}

// All of the user's people, for a choice among them. It takes a request per page, so ask only when needed.
export async function listPeople() {
  const rows: Person[] = []
  let page: Awaited<ReturnType<typeof peoplePage>>
  do {
    page = await peoplePage(rows.at(-1)?.id)
    rows.push(...page.people)
  } while (page.more)
  return rows
}
