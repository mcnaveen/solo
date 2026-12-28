// Makes .br and .gz copies of the files in the given folders. "solo build" runs this.
import { existsSync, readdirSync } from "node:fs"
import { readFile, writeFile } from "node:fs/promises"
import path from "node:path"
import { promisify } from "node:util"
import { brotliCompress, constants, gzip } from "node:zlib"

const text = /\.(js|mjs|css|html|json|svg|txt|xml|wasm|webmanifest|ico|ttf)$/
const files = process.argv.slice(2).filter((dir) => existsSync(dir)).flatMap((dir) =>
  readdirSync(dir, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile() && text.test(entry.name))
    .map((entry) => path.join(entry.parentPath, entry.name))
    .filter((file) => !file.split(path.sep).includes(".vite") && path.basename(file) !== "pages.json"))

const pack = async (file) => {
  const data = await readFile(file)
  if (data.length < 1024) return // the headers cost more than this saves
  const [br, gz] = await Promise.all([
    promisify(brotliCompress)(data, { params: { [constants.BROTLI_PARAM_QUALITY]: 11, [constants.BROTLI_PARAM_SIZE_HINT]: data.length } }),
    promisify(gzip)(data, { level: 9 }),
  ])
  for (const [ext, small] of [[".br", br], [".gz", gz]]) {
    // A file that the app has already in web/public stays.
    if (small.length < data.length * 0.95 && !existsSync(file + ext)) await writeFile(file + ext, small)
  }
}
// A few at a time, so many large files do not fill the memory.
const next = files.values()
await Promise.all(Array.from({ length: 4 }, async () => { for (const file of next) await pack(file) }))
