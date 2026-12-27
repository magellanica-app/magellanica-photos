// Writes the license texts of the packages and fonts the web interface is built from, as their
// licenses ask of whoever hands out the build. Run in the frontend folder after pnpm install.
// Usage: node licenses-js.mjs OUT
import { execFileSync } from 'node:child_process'
import { mkdirSync, readdirSync, readFileSync, statSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'

// Published without a license file, all under MIT: the text is written here with the author their
// package names. A new package without a file stops the build until it is looked at.
const noFile = ['@vue/devtools-api', 'murmurhash-js']
const mit = `Permission is hereby granted, free of charge, to any person obtaining a copy of this software and
associated documentation files (the "Software"), to deal in the Software without restriction,
including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense,
and/or sell copies of the Software, and to permit persons to whom the Software is furnished to do so,
subject to the following conditions:

The above copyright notice and this permission notice shall be included in all copies or substantial
portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT
NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND
NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES
OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN
CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
`
// Parts of the build tools, which pnpm lists as needed by a dependency but no page is made of.
const tools = /^@rolldown\/binding-/

const listed = JSON.parse(execFileSync('pnpm', ['licenses', 'list', '--prod', '--json'], { encoding: 'utf8', maxBuffer: 1 << 26 }))
const out = []
const missing = []
for (const [license, packages] of Object.entries(listed)) {
  for (const { name, versions, paths } of packages) {
    if (tools.test(name)) continue
    paths.forEach((path, i) => {
      const files = readdirSync(path).filter((f) => /^(licen[cs]e|copying|notice)/i.test(f) && statSync(join(path, f)).isFile())
      if (!files.some((f) => !/^notice/i.test(f))) {
        if (license === 'MIT' && noFile.includes(name)) {
          const { author } = JSON.parse(readFileSync(join(path, 'package.json'), 'utf8'))
          const by = typeof author === 'string' ? author : (author?.name ?? `the authors of ${name}`)
          out.push(`==== ${name} ${versions[i]} (MIT) ====\n\nCopyright (c) ${by}\n\n${mit}`)
        } else missing.push(`${name} ${versions[i]} (${license})`)
      }
      for (const file of files) out.push(`==== ${name} ${versions[i]} (${license}): ${file} ====\n\n${readFileSync(join(path, file), 'utf8')}`)
    })
  }
}
if (!out.length || missing.length) {
  console.error('no license file in:', missing.join(', ') || 'nothing was listed')
  process.exit(1)
}
mkdirSync(dirname(process.argv[2]), { recursive: true })
writeFileSync(process.argv[2], out.sort().join('\n'))
