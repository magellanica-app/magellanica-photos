// The API writes its errors in English. The interface shows its own text for the errors it knows,
// matched by the server's message, and the server's message for the rest. Keep the patterns in step
// with the backend's messages: a changed message falls back to English rather than failing.
import { t } from '.'
import { useAuthStore } from '../stores/auth'

type Known = [RegExp, (match: RegExpMatchArray) => string]

const known: Known[] = [
  [/^wrong login or password$/, () => t('apiErrors.wrongLogin')],
  [/^the server cannot be reached$/, () => t('apiErrors.unreachable')],
  [/^the current password is wrong$/, () => t('apiErrors.wrongPassword')],
  [/^a password must be (\d+) to (\d+) characters$/, (m) => t('apiErrors.passwordLength', { min: m[1], max: m[2] })],
  [/^a login must be 2 to 64 characters/, () => t('apiErrors.loginFormat')],
  [/^this login is taken$/, () => t('apiErrors.loginTaken')],
  [/^you cannot change your own role or disable yourself$/, () => t('apiErrors.ownRole')],
  [/^disable the user first$/, () => t('apiErrors.disableFirst')],
  [/^the owner of this folder is disabled$/, () => t('apiErrors.folderOwnerDisabled')],
  [/^the login does not match$/, () => t('apiErrors.loginMismatch')],
  [/^a name is 1 to (\d+) characters/, (m) => t('apiErrors.nameLength', { max: m[1] })],
  [/^you already have a tag with this name$/, () => t('apiErrors.tagTaken')],
  [/^this folder is already linked to an album$/, () => t('apiErrors.folderLinked')],
  [/^a user can link at most (\d+) folders$/, (m) => t('apiErrors.folderLimit', { max: m[1] })],
  [/^a user can have at most (\d+) app passwords$/, (m) => t('apiErrors.appPasswordLimit', { max: m[1] })],
  [/^a user can have at most (\d+) Lightroom tokens$/, (m) => t('apiErrors.lightroomLimit', { max: m[1] })],
  [/^a user can have at most (\d+) paired phones$/, (m) => t('apiErrors.phoneLimit', { max: m[1] })],
  [/^open this page over https, or set PUBLIC_URL/, () => t('apiErrors.pairingNeedsHttps')],
  [/^the file is too large$/, () => t('apiErrors.fileTooLarge')],
  // The demo has no administrator a visitor could ask: its reset makes room.
  [/^there is not enough free disk space/, () => t(useAuthStore().user?.demo ? 'apiErrors.demoNoSpace' : 'apiErrors.noSpace')],
  [/^the demo allows at most 100 files and 300 MB for each account$/, () => t('apiErrors.demoLibraryFull')],
  [/^only JPEG, PNG, WebP(?: and HEIC|, HEIC(?:, TIFF)? and camera RAW) photos and MP4(?: and MOV|, MOV and 3GP|, MOV, 3GP, AVI, MKV and MTS) videos are supported$/, () => t('apiErrors.unsupportedFormat')],
  [/^the original in the library folder is unavailable$/, () => t('apiErrors.sourceUnavailable')],
  [/^unsupported file format$/, () => t('apiErrors.unsupportedFormat')],
  [/^a bulk action takes 1 to (\d+) photos$/, (m) => t('apiErrors.bulkLimit', { max: m[1] })],
  [/^search by description is unavailable/, () => t('apiErrors.searchUnavailable')],
  [/^the query must have 1 to (\d+) characters$/, (m) => t('apiErrors.queryLength', { max: m[1] })],
  [/^another scan is running$/, () => t('apiErrors.scanRunning')],
  [/^this scan is not running$/, () => t('apiErrors.scanNotRunning')],
  [/^no such folder in the import folder$/, () => t('apiErrors.noFolder')],
  [/^no such active user$/, () => t('apiErrors.noOwner')],
  [/^the library folder is empty, though it held files$/, () => t('apiErrors.libraryEmpty')],
  [/^the library folder is not there/, () => t('apiErrors.libraryMissing')],
  [/^the folder overlaps another library folder$/, () => t('apiErrors.libraryOverlap')],
  [/^the folder still has photos; delete them first$/, () => t('apiErrors.libraryHasPhotos')],
  [/^the library folder is not writable$/, () => t('apiErrors.libraryNotWritable')],
  [/^this folder is being scanned$/, () => t('apiErrors.libraryScanning')],
  [/^no such folder in the library folders mount$/, () => t('apiErrors.noLibraryFolder')],
  [/^choose a folder of the library folders mount$/, () => t('apiErrors.chooseLibraryFolder')],
  [/^the scan interval must be between a minute and a week$/, () => t('apiErrors.libraryInterval')],
  [/^album not found$/, () => t('apiErrors.albumNotFound')],
  [/^not found$/, () => t('apiErrors.notFound')],
  [/^administrators only$/, () => t('apiErrors.adminsOnly')],
  [/^too many attempts, try again later$/, () => t('apiErrors.tooManyAttempts')],
  [/^confirm with your provider first$/, () => t('apiErrors.confirmWithProvider')],
  [/^wrong password$/, () => t('apiErrors.wrongLinkPassword')],
  [/^an album can have at most (\d+) links$/, (m) => t('apiErrors.linkLimit', { max: m[1] })],
  [/^wrong code$/, () => t('apiErrors.wrongCode')],
  [/^the sign-in has expired, enter the password again$/, () => t('apiErrors.signInExpired')],
  [/^this is the only way to sign in to the account$/, () => t('apiErrors.onlyWayIn')],
  [/^"(.*)" is not an email address or a domain$/, (m) => t('apiErrors.allowedEntry', { entry: m[1] })],
  [/^the list is too long$/, () => t('apiErrors.listTooLong')],
  [/^internal error$/, () => t('apiErrors.internal')],
]

// The text to show for an API error, or the fallback when the request failed without one.
export function apiError(failure: { error: string } | string | undefined, fallback?: string): string {
  const message = typeof failure === 'string' ? failure : failure?.error
  if (!message) {
    return fallback ?? t('apiErrors.unknown')
  }
  for (const [pattern, text] of known) {
    const match = message.match(pattern)
    if (match) {
      return text(match)
    }
  }
  return message
}
