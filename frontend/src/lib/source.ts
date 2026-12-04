// Where users of this server get its source, as the AGPL asks. A modified version points this to
// its own code.
export const SOURCE_URL = 'https://github.com/magellanica-app/magellanica-photos'

declare const __APP_VERSION__: string

// What this build was made from: the last release, the commits since it and the commit, as in
// v0.5.0-35-ge6f0348, or "dev" for a build that was not told.
export const APP_VERSION = __APP_VERSION__
