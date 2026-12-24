// How shooting details and places are written, in the viewer and in the list of
// the timeline.
import type { Camera, Photo } from '../api/client'
import { intlLocale, t } from '../i18n'

// One decimal place, with the decimal separator of the interface language.
export function round(n: number) {
  return (Math.round(n * 10) / 10).toLocaleString(intlLocale.value)
}

// Many cameras repeat the maker in the model, as in "Canon" and "Canon EOS R5".
export function cameraName(c: Camera) {
  if (!c.make || !c.model) {
    return c.model ?? c.make
  }
  const maker = c.make.split(' ')[0]!.toLowerCase()
  return c.model.toLowerCase().startsWith(maker) ? c.model : `${c.make} ${c.model}`
}

// Short exposures are fractions such as 1/250, longer ones decimals such as 0.8 or 2.
// Phones write exposures such as 0.002481 that are no exact fraction, and
// rounding them to a tenth of a second would show 0, so anything shorter than
// a quarter of a second is a fraction.
export function exposureTime(seconds: number) {
  const inverse = 1 / seconds
  const fraction = seconds < 0.25 || (seconds < 1 && Math.abs(inverse - Math.round(inverse)) < 0.05)
  const value = fraction ? `1/${Math.round(inverse)}` : round(seconds)
  return t('viewer.seconds', { value })
}

export function aperture(fNumber: number) {
  return `ƒ/${round(fNumber)}`
}

export function countryName(code: string) {
  return new Intl.DisplayNames([intlLocale.value], { type: 'region' }).of(code)
}

// The name of the place, once the server has one, or else the coordinates.
export function placeText(location: NonNullable<Photo['location']>) {
  const p = location.place
  return p
    ? [p.district, p.city, p.region, countryName(p.country)].filter(Boolean).join(', ')
    : `${location.latitude.toFixed(5)}, ${location.longitude.toFixed(5)}`
}
