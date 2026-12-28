import { createHash } from "node:crypto"
import { existsSync } from "node:fs"
import path from "node:path"
import { fileURLToPath } from "node:url"
import { Worker } from "node:worker_threads"

const here = path.dirname(fileURLToPath(import.meta.url))
const clientEntry = path.join(here, "client.ts")
const serverEntry = path.join(here, "server.ts")
const forDev = "SOLO_DEV_SSR_BUILD"

/** @returns {import("vite").Plugin} */
export default function solo() {
  /** @type {import("vite").ResolvedConfig} */
  let config
  let devBuild = false

  return {
    name: "solo",
    enforce: "pre",

    config(user) {
      devBuild = Boolean(user.define?.[forDev])
      return {
        appType: "custom",
        resolve: { dedupe: ["react", "react-dom"] },
        // This package must exist one time only, because the links and the router share state.
        optimizeDeps: { entries: ["app.tsx", "pages/**/*.tsx"], include: ["react", "react-dom/client", "react/jsx-runtime", "react/jsx-dev-runtime"], exclude: ["@mcnaveen/solo"] },
        server: { fs: { allow: [process.cwd(), here] } },
        ssr: { target: "webworker", noExternal: true, resolve: { conditions: ["worker", "browser", "module", "import", "production"] } },
        builder: {},
        environments: {
          client: { build: { outDir: "dist/client", manifest: true, rollupOptions: { input: clientEntry } } },
          ssr: {
            define: { "process.env.NODE_ENV": '"production"' },
            build: {
              outDir: "dist/ssr",
              target: "es2021",
              minify: true,
              sourcemap: "hidden",
              copyPublicDir: false,
              rollupOptions: { input: serverEntry, output: { format: "iife", codeSplitting: false, entryFileNames: "ssr.js" } },
            },
          },
        },
      }
    },

    configResolved(resolved) {
      config = resolved
    },

    // In development a picture always has its file name as address, on the server and in the
    // browser. Vite alone gives a data address or a hash, and then the two pages are not equal.
    load(id) {
      if (!(devBuild || config.command === "serve") || id.includes("?") || !config.assetsInclude(id) || !existsSync(id)) return
      const file = path.relative(config.root, id).split(path.sep).join("/")
      return `export default ${JSON.stringify(file.startsWith("..") ? "/@fs" + id : "/" + file)}`
    },

    // The program needs only the places in the map, and not the source of the app.
    generateBundle(_, bundle) {
      if (this.environment.name !== "ssr" || devBuild) return
      for (const file of Object.values(bundle)) {
        if (file.type !== "asset" || !file.fileName.endsWith(".map")) continue
        const map = JSON.parse(String(file.source))
        delete map.sourcesContent
        file.source = JSON.stringify(map)
      }
    },

    transform(code, id) {
      // Go escapes text much faster than the JavaScript engine in Go does.
      if (this.environment.name === "ssr" && id.includes("react-dom-server")) {
        // The lines stay the same, so the source map does too.
        return { code: code.replaceAll("function escapeTextForBrowser(text) {", "function escapeTextForBrowser(text) { return globalThis.__soloEscape(text);"), map: null }
      }
    },

    configureServer(server) {
      /** @type {Promise<string> | undefined} */
      let bundle
      server.watcher.on("all", () => (bundle = undefined))
      // A worker has its own NODE_ENV. Vite and React would make a development build in this process.
      const build = () =>
        new Promise((resolve, reject) => {
          const worker = new Worker(new URL("./dev-build.js", import.meta.url), {
            env: { ...process.env, NODE_ENV: "production" },
            workerData: { root: config.root, configFile: config.configFile, flag: forDev },
          })
          worker.once("message", resolve)
          worker.once("error", reject)
          worker.once("exit", () => reject(new Error("the server build stopped")))
        })
      server.middlewares.use(async (req, res, next) => {
        if (req.url === "/@solo/client") {
          res.setHeader("Content-Type", "text/javascript")
          res.end(`import ${JSON.stringify("/@fs" + (clientEntry.startsWith("/") ? "" : "/") + clientEntry.split(path.sep).join("/"))}`)
          return
        }
        if (req.url !== "/@solo/ssr.js") return next()
        try {
          const code = await (bundle ??= build())
          const tag = `"${createHash("sha256").update(code).digest("hex").slice(0, 16)}"`
          res.statusCode = req.headers["if-none-match"] === tag ? 304 : 200
          res.setHeader("ETag", tag)
          res.end(res.statusCode === 304 ? "" : code)
        } catch (error) {
          bundle = undefined
          res.statusCode = 500
          res.end(error instanceof Error ? error.message : String(error))
        }
      })
    },
  }
}
