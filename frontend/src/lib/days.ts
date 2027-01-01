// The address keeps a day as YYYY-MM-DD; the date fields work with Date.
export function asDate(day: string) {
  const date = new Date(`${day}T00:00:00`)
  return Number.isNaN(date.getTime()) ? null : date
}

export function asDay(value: unknown) {
  if (!(value instanceof Date) || Number.isNaN(value.getTime())) {
    return null
  }
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${value.getFullYear()}-${pad(value.getMonth() + 1)}-${pad(value.getDate())}`
}

// The start of a day in the browser's time zone. The end of a range is exclusive, so it takes the next day.
export function dayStart(date: string, addDays = 0) {
  const day = new Date(`${date}T00:00:00`)
  if (Number.isNaN(day.getTime())) {
    return undefined
  }
  day.setDate(day.getDate() + addDays)
  return day.toISOString()
}
