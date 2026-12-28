import { parentPort, workerData } from "node:worker_threads"
import { createBuilder } from "vite"

// Builds the pages for the Go server during development, and sends the code back.
const builder = await createBuilder({
  root: workerData.root,
  configFile: workerData.configFile,
  mode: "production",
  logLevel: "silent",
  define: { [workerData.flag]: "true" },
  build: { write: false },
})
const result = await builder.build(builder.environments.ssr)
const output = (Array.isArray(result) ? result : [result]).flatMap((r) => ("output" in r ? r.output : []))
const chunk = output.find((o) => o.type === "chunk" && o.isEntry)
if (chunk?.type !== "chunk") throw new Error("the server build is empty")
// The map gives the real file and line of a mistake.
const map = chunk.map ? "\n//# sourceMappingURL=data:application/json;base64," + Buffer.from(chunk.map.toString()).toString("base64") : ""
parentPort?.postMessage(chunk.code + map)
