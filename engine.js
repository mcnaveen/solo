// The parts of a browser that React and small libraries need. What cannot give the same
// result as a browser throws an error with advice, because a wrong page is worse.
(function (g) {
  const noop = function () {}
  const no = (what, advice) => function () { throw new Error(what + " does not work on the server. " + advice) }
  g.globalThis = g.self = g
  g.process = { env: { NODE_ENV: "production" } }
  g.console = { log: noop, info: noop, warn: noop, debug: noop, error: noop }
  g.queueMicrotask = (run) => void Promise.resolve().then(run)
  // A page is drawn in one go, so nothing waits for a timer.
  g.setTimeout = g.setInterval = g.setImmediate = () => 0
  g.clearTimeout = g.clearInterval = g.clearImmediate = noop
  g.performance = { now: () => Date.now() }
  g.fetch = no("fetch", "Load the data in Go and give it as props.")

  const format = "Format the value in Go, or put it in <ClientOnly>."
  class Formatter {
    constructor(locale, options) { this.options = options }
  }
  g.Intl = {}
  for (const name of ["DateTimeFormat", "NumberFormat", "RelativeTimeFormat", "ListFormat", "PluralRules", "Collator"]) {
    const Class = class extends Formatter {}
    for (const method of ["format", "formatToParts", "resolvedOptions", "select", "compare"]) Class.prototype[method] = no("Intl." + name, format)
    g.Intl[name] = Class
  }
  for (const method of ["toLocaleString", "toLocaleDateString", "toLocaleTimeString"]) Date.prototype[method] = no("Date." + method, format)
  Number.prototype.toLocaleString = no("Number.toLocaleString", format)

  const decode = (text) => {
    try { return decodeURIComponent(text.replace(/\+/g, " ")) } catch (e) { return text }
  }
  const encode = (text) => encodeURIComponent(text).replace(/%20/g, "+").replace(/[!'()~]/g, (c) => "%" + c.charCodeAt(0).toString(16).toUpperCase())
  g.URLSearchParams = class URLSearchParams {
    #list = []
    constructor(init) {
      if (typeof init === "string") {
        for (const part of init.replace(/^\?/, "").split("&")) {
          if (!part) continue
          const at = part.indexOf("=")
          this.#list.push(at < 0 ? [decode(part), ""] : [decode(part.slice(0, at)), decode(part.slice(at + 1))])
        }
      } else if (init) {
        const entries = typeof init[Symbol.iterator] === "function" ? init : Object.entries(init)
        for (const [key, value] of entries) this.#list.push([String(key), String(value)])
      }
    }
    get(key) { const found = this.#list.find((e) => e[0] === key); return found ? found[1] : null }
    getAll(key) { return this.#list.filter((e) => e[0] === key).map((e) => e[1]) }
    has(key) { return this.#list.some((e) => e[0] === key) }
    append(key, value) { this.#list.push([String(key), String(value)]) }
    delete(key) { this.#list = this.#list.filter((e) => e[0] !== key) }
    set(key, value) {
      const at = this.#list.findIndex((e) => e[0] === key)
      if (at < 0) return this.append(key, value)
      this.#list = this.#list.filter((e, i) => e[0] !== key || i === at)
      this.#list[at] = [String(key), String(value)]
    }
    sort() { this.#list.sort((a, b) => (a[0] < b[0] ? -1 : a[0] > b[0] ? 1 : 0)) }
    entries() { return this.#list.map((e) => [e[0], e[1]])[Symbol.iterator]() }
    [Symbol.iterator]() { return this.entries() }
    keys() { return this.#list.map((e) => e[0])[Symbol.iterator]() }
    values() { return this.#list.map((e) => e[1])[Symbol.iterator]() }
    forEach(run) { for (const [key, value] of this.#list) run(value, key, this) }
    get size() { return this.#list.length }
    toString() { return this.#list.map(([key, value]) => encode(key) + "=" + encode(value)).join("&") }
  }
  g.URL = class URL {
    #query
    #first
    constructor(url, base) {
      let parts
      try { parts = g.__soloURL(String(url), base === undefined ? "" : String(base)) } catch (e) { throw new TypeError("Invalid URL: " + url) }
      ;[this.protocol, this.hostname, this.port, this.pathname, this.#query, this.hash, this.username, this.password] = parts
      if ((this.protocol === "http:" && this.port === "80") || (this.protocol === "https:" && this.port === "443")) this.port = ""
      this.hash = this.hash && "#" + this.hash
      this.searchParams = new g.URLSearchParams(this.#query)
      this.#first = this.searchParams.toString()
    }
    get host() { return this.hostname + (this.port && ":" + this.port) }
    get origin() { return /^https?:$/.test(this.protocol) ? this.protocol + "//" + this.host : "null" }
    get search() {
      const now = this.searchParams.toString()
      const text = now === this.#first ? this.#query : now
      return text && "?" + text
    }
    get href() {
      const user = this.username && this.username + (this.password && ":" + this.password) + "@"
      return this.protocol + (this.hostname || user ? "//" + user + this.host : "") + this.pathname + this.search + this.hash
    }
    toString() { return this.href }
    toJSON() { return this.href }
    static canParse(url, base) { try { return Boolean(new g.URL(url, base)) } catch (e) { return false } }
  }

  g.MessageChannel = class MessageChannel {
    constructor() { this.port1 = {}; this.port2 = { postMessage: noop } }
  }
  g.AbortController = class AbortController {
    constructor() { this.signal = { aborted: false, addEventListener: noop, removeEventListener: noop, throwIfAborted: noop } }
    abort() { this.signal.aborted = true }
  }
  g.TextEncoder = class TextEncoder {
    encode(text) { return Uint8Array.from(unescape(encodeURIComponent(text)), (c) => c.charCodeAt(0)) }
  }
  g.TextDecoder = class TextDecoder {
    decode(bytes) {
      let text = ""
      for (const b of bytes || []) text += String.fromCharCode(b)
      return decodeURIComponent(escape(text))
    }
  }
})(this)
