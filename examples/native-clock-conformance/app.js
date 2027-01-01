function cacheAndSchedule(input, saved) {
  return [Date.now() - saved, new Date(input).toISOString(), new Date().toLocaleString(), new Intl.DateTimeFormat().resolvedOptions().timeZone];
}
