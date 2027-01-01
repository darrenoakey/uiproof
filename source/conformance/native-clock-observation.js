/* Actual ECMAScript clock and locale observations; producer harness provides
   explicitly deterministic time/locale and native test consumes same source. */
({
  now: Date.now(),
  constructed: new Date().toISOString(),
  epoch: new Date(0).toISOString(),
  parsed: Date.parse("2025-02-03T04:05:06.789Z"),
  timezoneOffset: new Date().getTimezoneOffset(),
  localInput:new Date("2026-01-02T03:04").toISOString(),
  localWinter:new Date("2026-07-02T03:04").toISOString(),
  defaultFormatted:new Date().toLocaleString(),
  instant: Date(),
  explicitLocale: new Intl.DateTimeFormat("en-US",{
    timeZone:"UTC",year:"numeric",month:"long",day:"numeric"
  }).format(new Date()),
  defaultLocale: new Intl.DateTimeFormat().resolvedOptions().locale,
  defaultTimezone: new Intl.DateTimeFormat().resolvedOptions().timeZone,
  explicitTimezone: new Intl.DateTimeFormat("en-US",{
    timeZone:"Australia/Sydney",hour:"2-digit",minute:"2-digit",hourCycle:"h23"
  }).format(new Date())
})
