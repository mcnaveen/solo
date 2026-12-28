// Makes intl.json, the texts that Node.js gives for the tests of intl.js. Run: node testdata/intl.mjs
import { writeFileSync } from "node:fs"
const cases = []
const add = (code) => cases.push(code)
const dates = ["2026-01-02T15:04:05Z", "2026-11-22T00:04:05Z"]
const parts = [{}, { month: "long", day: "numeric" }, { month: "long", year: "numeric" }, { weekday: "long", month: "long", day: "numeric", year: "numeric" }, { weekday: "short", month: "short", day: "numeric" },
  { weekday: "long" }, { year: "numeric" }, { month: "narrow" }, { month: "short" }, { day: "2-digit" }, { month: "2-digit", day: "2-digit", year: "numeric" }, { weekday: "short", day: "numeric" },
  { weekday: "short", month: "numeric", day: "numeric", year: "numeric" }, { year: "2-digit", month: "short" }, { year: "2-digit", month: "numeric", day: "numeric" }, { month: "short", day: "2-digit", year: "numeric" }, { month: "numeric", year: "numeric" }, { month: "narrow", day: "numeric" }]
const times = [{}, { hour: "numeric" }, { hour: "2-digit" }, { hour: "numeric", minute: "2-digit" }, { hour: "2-digit", minute: "2-digit" }, { hour: "numeric", minute: "numeric", second: "numeric" },
  { hour: "numeric", minute: "numeric", hour12: false }, { hour: "2-digit", minute: "2-digit", hourCycle: "h23" }, { hour: "numeric", hour12: false }, { minute: "numeric", second: "numeric" }, { minute: "2-digit" }, { second: "numeric" }, { hour: "numeric", minute: "numeric", timeZoneName: "short" }]
for (const d of dates) {
  for (const p of parts) for (const t of times) {
    if (p.weekday && !p.day && (t.minute || t.hour || t.second)) continue
    for (const how of ["toLocaleString", "toLocaleDateString", "toLocaleTimeString"]) {
      if (how !== "toLocaleString" && t.hour !== "numeric") continue
      if (how === "toLocaleTimeString" && p.weekday && !p.day) continue
      add(`new Date("${d}").${how}("en-US", ${JSON.stringify({ ...p, ...t, timeZone: "UTC" })})`)
    }
  }
  for (const dateStyle of [undefined, "full", "long", "medium", "short"]) for (const timeStyle of [undefined, "full", "long", "medium", "short"]) for (const hour12 of [undefined, false])
    add(`new Intl.DateTimeFormat("en", ${JSON.stringify({ dateStyle, timeStyle, hour12, timeZone: "UTC" })}).format(new Date("${d}"))`)
}
const numbers = ["0", "-0", "1", "7", "0.5", "1.005", "2.5", "-2.5", "0.045", "0.0000001", "0.00456", "12.345", "99.95", "999", "999.5", "999.999", "1000", "1234.5", "-1234.567", "9950", "12345", "99999", "999499", "999500", "999999", "1500000", "123456789", "1e15", "1e16", "1.5e21", "NaN", "Infinity", "-Infinity", "12345678901234567890n"]
const formats = [{}, { maximumFractionDigits: 0 }, { maximumFractionDigits: 2 }, { minimumFractionDigits: 2 }, { minimumFractionDigits: 4 }, { minimumFractionDigits: 1, maximumFractionDigits: 1 }, { useGrouping: false }, { minimumIntegerDigits: 2 },
  { style: "percent" }, { style: "percent", maximumFractionDigits: 1 }, { notation: "compact" }, { notation: "compact", maximumFractionDigits: 1 }, { notation: "compact", minimumFractionDigits: 1 }, { style: "currency", currency: "USD", maximumFractionDigits: 0 }, { style: "currency", currency: "usd", minimumFractionDigits: 0 },
  ..."USD EUR GBP JPY INR CNY KRW CAD AUD MXN BRL NZD HKD ILS VND TWD PHP CHF SEK KWD PLN ZAR SGD THB TRY".split(" ").map((currency) => ({ style: "currency", currency }))]
for (const n of numbers) for (const f of formats) add(`(${n}).toLocaleString("en-US", ${JSON.stringify(f)})`)
for (const unit of ["second", "minutes", "hour", "day", "week", "month", "quarter", "years"]) for (const n of ["-2", "-1", "-0", "0", "1", "1.5", "1500"]) for (const numeric of ["auto", "always"])
  add(`new Intl.RelativeTimeFormat("en", { numeric: "${numeric}" }).format(${n}, "${unit}")`)
for (const type of ["conjunction", "disjunction", "unit"]) for (const list of [[], ["a"], ["a", "b"], ["a", "b", "c"], ["a", "b", "c", "d"]]) add(`new Intl.ListFormat("en", { type: "${type}" }).format(${JSON.stringify(list)})`)
for (const type of ["cardinal", "ordinal"]) for (const n of [0, 1, 2, 3, 4, 11, 12, 13, 21, 22, 23, 101, 111, 1.5]) add(`new Intl.PluralRules("en", { type: "${type}" }).select(${n})`)
const result = Object.fromEntries(cases.map((code) => [code, (0, eval)(code)]))
writeFileSync(new URL("intl.json", import.meta.url), JSON.stringify(result, null, 0).replaceAll('","', '",\n"') + "\n")
console.log(Object.keys(result).length, "cases")
