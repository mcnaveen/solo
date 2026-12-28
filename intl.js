// Numbers and dates in English (en-US), with dates in UTC. The result is the same as in Chrome
// for { locale "en-US", timeZone "UTC" }. All other settings throw an error with advice, because
// a wrong text is worse.
(function (g) {
  const no = (what) => { throw new Error(what + " does not work on the server. Format the value in Go, or put it in <ClientOnly>.") }
  const checkLocale = (locale) => {
    const first = Array.isArray(locale) ? locale[0] : locale
    if (first !== undefined && first !== "en" && first !== "en-US") no("The locale " + String(first))
  }
  // Refuses each option that this file does not know.
  const read = (name, options, known) => {
    const result = {}
    for (const key of Object.keys(options || {})) {
      const value = options[key]
      if (value === undefined || key === "localeMatcher") continue
      const values = known[key]
      if (values === undefined || (values !== null && !values.includes(value))) no("Intl." + name + " with " + key + ": " + String(value))
      result[key] = value
    }
    return result
  }
  const pad = (n) => String(n).padStart(2, "0")

  // --- numbers

  const symbols = { USD: "$", EUR: "€", GBP: "£", JPY: "¥", INR: "₹", CNY: "CN¥", KRW: "₩", CAD: "CA$", AUD: "A$", MXN: "MX$", BRL: "R$", NZD: "NZ$", HKD: "HK$", ILS: "₪", VND: "₫", TWD: "NT$", PHP: "₱" }
  const decimals = { JPY: 0, KRW: 0, VND: 0, CLP: 0, ISK: 0, PYG: 0, UGX: 0, RWF: 0, XAF: 0, XOF: 0, XPF: 0, KMF: 0, GNF: 0, DJF: 0, BIF: 0, VUV: 0, BHD: 3, IQD: 3, JOD: 3, KWD: 3, LYD: 3, OMR: 3, TND: 3 }
  const units = ["", "K", "M", "B", "T"]

  // Splits a positive number into its digits before and after the point, without an exponent.
  const split = (value) => {
    let [digits, power] = String(value).split("e")
    let [whole, part = ""] = digits.split(".")
    power = Number(power || 0)
    if (power > 0) {
      part = part.padEnd(power, "0")
      whole += part.slice(0, power)
      part = part.slice(power)
    } else if (power < 0) {
      whole = whole.padStart(1 - power, "0")
      part = whole.slice(power) + part
      whole = whole.slice(0, power)
    }
    return [whole.replace(/^0+(?=\d)/, ""), part]
  }
  // Rounds 5 up on the decimal text, as a browser does. toFixed uses the binary value.
  const round = ([whole, part], places) => {
    if (part.length <= places) return [whole, part]
    const up = part[places] >= "5"
    let digits = (whole + part.slice(0, places)).split("")
    if (up) {
      let i = digits.length - 1
      while (i >= 0 && digits[i] === "9") digits[i--] = "0"
      if (i >= 0) digits[i] = String(Number(digits[i]) + 1)
      else digits.unshift("1")
    }
    digits = digits.join("")
    return [digits.slice(0, digits.length - places), digits.slice(digits.length - places, digits.length)]
  }
  const shift = ([whole, part], by) => { // divides by 10 ** by
    const all = whole.padStart(by + 1, "0")
    return [all.slice(0, all.length - by).replace(/^0+(?=\d)/, ""), by ? all.slice(-by) + part : part]
  }

  class NumberFormat {
    #options
    constructor(locale, options) {
      checkLocale(locale)
      const o = read("NumberFormat", options, {
        style: ["decimal", "percent", "currency"], currency: null, useGrouping: [true, false, "auto", "always", "min2"], notation: ["standard", "compact"],
        compactDisplay: ["short"], minimumFractionDigits: null, maximumFractionDigits: null, minimumIntegerDigits: null, currencyDisplay: ["symbol"], signDisplay: ["auto"],
      })
      if (o.style === "currency") {
        if (o.currency === undefined) throw new TypeError("Currency code is required with currency style.")
        o.currency = String(o.currency).toUpperCase()
        if (!/^[A-Z]{3}$/.test(o.currency)) throw new RangeError("Invalid currency code : " + o.currency)
      }
      for (const [key, low, high] of [["minimumFractionDigits", 0, 100], ["maximumFractionDigits", 0, 100], ["minimumIntegerDigits", 1, 21]]) {
        if (o[key] !== undefined && !(o[key] >= low && o[key] <= high)) throw new RangeError(key + " value is out of range.")
      }
      const usual = o.style === "currency" ? (decimals[o.currency] ?? 2) : 0
      const most = o.style === "currency" ? usual : o.style === "percent" ? 0 : 3
      let min = o.minimumFractionDigits
      let max = o.maximumFractionDigits
      o.short = o.notation === "compact" && min === undefined && max === undefined
      if (o.notation === "compact" && o.style && o.style !== "decimal") no("Intl.NumberFormat with notation: compact and style: " + o.style)
      if (min === undefined) min = Math.min(o.notation === "compact" ? 0 : usual, max ?? Infinity)
      if (max === undefined) max = Math.max(most, min)
      if (min > max) throw new RangeError("maximumFractionDigits value is out of range.")
      this.#options = { ...o, min, max }
      this.format = (value) => this.#format(value)
    }
    #format(value) {
      const o = this.#options
      if (typeof value !== "bigint") value = Number(value)
      const negative = typeof value === "bigint" ? value < 0n : value < 0 || Object.is(value, -0)
      let text
      let unit = ""
      if (value !== value) text = "NaN"
      else if (value === Infinity || value === -Infinity) text = "∞"
      else {
        let parts = split(negative ? -value : value)
        if (o.style === "percent") parts = split(parts[0] + parts[1].padEnd(2, "0").slice(0, 2) + (parts[1].length > 2 ? "." + parts[1].slice(2) : ""))
        const places = (p) => (o.short ? (p[0].length === 1 ? (p[0] === "0" ? Math.max(1, p[1].search(/[1-9]/) + 2) : 1) : 0) : o.max)
        if (o.notation === "compact") {
          let step = Math.min(Math.floor((parts[0].length - 1) / 3), units.length - 1)
          let small = shift(parts, step * 3)
          let rounded = round(small, places(small))
          if (rounded[0].length > 3 && step < units.length - 1) { // 999,999 becomes 1M
            small = shift(parts, ++step * 3)
            rounded = round(small, Math.max(places(small), 0))
            if (rounded[0] === "0") rounded = ["1", ""]
          }
          parts = rounded
          unit = units[step]
        } else parts = round(parts, o.max)
        let [whole, part] = parts
        while (part.length > o.min && part.endsWith("0")) part = part.slice(0, -1)
        part = part.padEnd(o.min, "0")
        whole = whole.padStart(o.minimumIntegerDigits || 1, "0")
        const group = o.useGrouping ?? (o.notation === "compact" ? "min2" : "auto")
        if (group !== false && !(group === "min2" && whole.length < 5)) whole = whole.replace(/\B(?=(\d{3})+$)/g, ",")
        text = whole + (part && "." + part)
      }
      if (o.style === "percent") text += "%"
      if (o.style === "currency") text = (symbols[o.currency] ?? o.currency + (/^\d/.test(text) ? "\u00a0" : "")) + text
      return (negative ? "-" : "") + text + unit
    }
    formatToParts() { no("Intl.NumberFormat.formatToParts") }
    resolvedOptions() {
      const o = this.#options
      return { locale: "en-US", numberingSystem: "latn", style: o.style ?? "decimal", currency: o.currency, minimumFractionDigits: o.min, maximumFractionDigits: o.max }
    }
  }

  // --- dates

  const months = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"]
  const days = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"]
  const named = (name, size) => (size === "long" ? name : name.slice(0, size === "narrow" ? 1 : 3))
  const number = ["numeric", "2-digit"]
  const word = ["long", "short", "narrow"]
  const styles = ["full", "long", "medium", "short"]
  const dateKeys = ["weekday", "year", "month", "day"]
  const timeKeys = ["hour", "minute", "second"]
  const dateStyles = {
    full: { weekday: "long", month: "long", day: "numeric", year: "numeric" },
    long: { month: "long", day: "numeric", year: "numeric" },
    medium: { month: "short", day: "numeric", year: "numeric" },
    short: { month: "numeric", day: "numeric", year: "2-digit" },
  }

  const dateText = (d, o) => {
    const { weekday, year, month, day } = o
    const w = weekday && named(days[d.getUTCDay()], weekday)
    const y = year && (year === "2-digit" ? pad(d.getUTCFullYear() % 100) : String(d.getUTCFullYear()))
    const n = day && (day === "2-digit" ? pad(d.getUTCDate()) : String(d.getUTCDate()))
    if (!month) {
      if (w && n && !y) return n + " " + w
      if ([w, y, n].filter(Boolean).length > 1) no("A date with these parts")
      return w || y || n
    }
    if (w && !n) no("A date with a weekday and no day")
    const at = d.getUTCMonth()
    let text
    if (word.includes(month)) text = named(months[at], month) + (n ? " " + n : "") + (y ? (n ? ", " : " ") + y : "")
    else text = [month === "2-digit" ? pad(at + 1) : String(at + 1), n, y].filter(Boolean).join("/")
    return w ? w + ", " + text : text
  }
  const timeText = (d, o) => {
    const { hour, minute, second } = o
    if (!hour) return minute && second ? pad(d.getUTCMinutes()) + ":" + pad(d.getUTCSeconds()) : String(minute ? d.getUTCMinutes() : d.getUTCSeconds())
    if (second && !minute) no("A time with seconds and no minutes")
    const day = o.hour12 === undefined ? o.hourCycle === "h23" : !o.hour12
    const h = d.getUTCHours()
    const shown = day ? h : h % 12 || 12
    let text = hour === "2-digit" || day ? pad(shown) : String(shown)
    if (minute) text += ":" + pad(d.getUTCMinutes())
    if (second) text += ":" + pad(d.getUTCSeconds())
    return day ? text : text + (h < 12 ? " AM" : " PM")
  }

  class DateTimeFormat {
    #options
    constructor(locale, options, need = "any", usual = "date") {
      checkLocale(locale)
      const o = read("DateTimeFormat", options, {
        weekday: word, year: number, month: [...number, ...word], day: number, hour: number, minute: number, second: number,
        hour12: [true, false], hourCycle: ["h12", "h23"], timeZone: ["UTC", "Etc/UTC"], timeZoneName: ["short", "long"], dateStyle: styles, timeStyle: styles, calendar: ["gregory"], numberingSystem: ["latn"],
      })
      const has = (keys) => keys.some((key) => o[key])
      if (o.dateStyle || o.timeStyle) {
        if (has([...dateKeys, ...timeKeys, "timeZoneName"]) || (need === "date" && o.timeStyle) || (need === "time" && o.dateStyle)) throw new TypeError("Can't set option together with dateStyle or timeStyle")
        Object.assign(o, dateStyles[o.dateStyle])
        if (o.timeStyle) {
          Object.assign(o, { hour: "numeric", minute: "2-digit" })
          if (o.timeStyle !== "short") o.second = "2-digit"
          if (o.timeStyle === "long") o.timeZoneName = "short"
          if (o.timeStyle === "full") o.timeZoneName = "long"
        }
      } else if (!(need !== "time" && has(dateKeys)) && !(need !== "date" && has(timeKeys))) {
        if (usual !== "time") o.year = o.month = o.day = "numeric"
        if (usual !== "date") o.hour = o.minute = o.second = "numeric"
      }
      if (o.timeZoneName && !o.hour) no("A time zone name without an hour")
      if (o.weekday && !o.day && has(timeKeys)) no("A weekday with a time and no day")
      o.date = has(dateKeys)
      o.time = has(timeKeys)
      this.#options = o
      this.format = (value) => this.#format(value)
    }
    #format(value) {
      const o = this.#options
      const d = value === undefined ? new Date() : new Date(value)
      if (isNaN(d.getTime())) throw new RangeError("Invalid time value")
      if (o.year && d.getUTCFullYear() < 1) no("A date before the year 1")
      const date = o.date && dateText(d, o)
      let time = o.time && timeText(d, o)
      if (o.timeZoneName) time += o.timeZoneName === "short" ? " UTC" : " Coordinated Universal Time"
      return date && time ? date + (o.month === "long" ? " at " : ", ") + time : date || time
    }
    formatToParts() { no("Intl.DateTimeFormat.formatToParts") }
    resolvedOptions() { return { locale: "en-US", calendar: "gregory", numberingSystem: "latn", timeZone: "UTC" } }
  }

  // --- words

  class PluralRules {
    #ordinal
    constructor(locale, options) {
      checkLocale(locale)
      this.#ordinal = read("PluralRules", options, { type: ["cardinal", "ordinal"] }).type === "ordinal"
    }
    select(value) {
      const n = Math.abs(Number(value))
      if (!this.#ordinal) return n === 1 ? "one" : "other"
      if (n % 100 > 10 && n % 100 < 14) return "other"
      return { 1: "one", 2: "two", 3: "few" }[n % 10] ?? "other"
    }
    resolvedOptions() { return { locale: "en-US", type: this.#ordinal ? "ordinal" : "cardinal" } }
  }
  class ListFormat {
    #type
    constructor(locale, options) {
      checkLocale(locale)
      this.#type = read("ListFormat", options, { type: ["conjunction", "disjunction", "unit"], style: ["long"] }).type ?? "conjunction"
    }
    format(list) {
      const all = [...list]
      if (this.#type === "unit" || all.length < 2) return all.join(", ")
      const last = (this.#type === "conjunction" ? "and " : "or ") + all.pop()
      return all.length === 1 ? all[0] + " " + last : all.join(", ") + ", " + last
    }
  }
  const near = { second: [, "now"], day: ["yesterday", "today", "tomorrow"] }
  class RelativeTimeFormat {
    #auto
    #number = new NumberFormat()
    constructor(locale, options) {
      checkLocale(locale)
      this.#auto = read("RelativeTimeFormat", options, { numeric: ["always", "auto"], style: ["long"] }).numeric === "auto"
    }
    format(value, unit) {
      const n = Number(value)
      if (!Number.isFinite(n)) throw new RangeError("Invalid time value")
      unit = String(unit).replace(/s$/, "")
      if (!["second", "minute", "hour", "day", "week", "month", "quarter", "year"].includes(unit)) throw new RangeError("Invalid unit argument for format() '" + unit + "'")
      const past = n < 0 || Object.is(n, -0)
      if (this.#auto && (n === 0 || n === 1 || n === -1)) {
        const special = near[unit]?.[n + 1]
        if (special) return special
        if (n === 0) { if (["minute", "hour", "week", "month", "quarter", "year"].includes(unit)) return "this " + unit }
        else if (["week", "month", "quarter", "year"].includes(unit)) return (past ? "last " : "next ") + unit
      }
      const size = Math.abs(n)
      const text = this.#number.format(size) + " " + unit + (size === 1 ? "" : "s")
      return past ? text + " ago" : "in " + text
    }
  }
  class Collator {
    constructor() { no("Intl.Collator") }
  }

  g.Intl = {}
  for (const Class of [NumberFormat, DateTimeFormat, PluralRules, ListFormat, RelativeTimeFormat, Collator]) g.Intl[Class.name] = Class
  const date = (need, usual) => function (locale, options) {
    const format = new DateTimeFormat(locale, options, need, usual)
    return isNaN(this.getTime()) ? "Invalid Date" : format.format(this)
  }
  Date.prototype.toLocaleString = date("any", "all")
  Date.prototype.toLocaleDateString = date("date", "date")
  Date.prototype.toLocaleTimeString = date("time", "time")
  Number.prototype.toLocaleString = BigInt.prototype.toLocaleString = function (locale, options) {
    return new NumberFormat(locale, options).format(this.valueOf())
  }
})(this)
