export function makeReport(list) {
  const valid = [], failed = [];
  for (const row of list) {
    const ok = !row.error && [row.rtt, row.download, row.upload].every(v => Number.isFinite(v) && v > 0);
    (ok ? valid : failed).push(row);
  }
  if (!valid.length) return { ranked: [], failed };
  const winner = (key, sign) => valid.reduce((a,b) => sign*(a[key]-b[key]) <= 0 ? a : b);
  const ping = winner('rtt',1), down = winner('download',-1), up = winner('upload',-1);
  const loaded = valid.every(r=>r.up_p95_ms>0 && r.down_p95_ms>0 && Number.isFinite(r.jitter_ms));
  const upLatency = loaded && winner('up_p95_ms',1);
  const downLatency = loaded && winner('down_p95_ms',1);
  const jitter = loaded && winner('jitter_ms',1);
  const ranked = valid.map(row => ({
    ...row, score: loaded ?
      20*ping.rtt/row.rtt + 15*upLatency.up_p95_ms/row.up_p95_ms + 15*downLatency.down_p95_ms/row.down_p95_ms +
      10*(1+jitter.jitter_ms)/(1+row.jitter_ms) + 20*row.download/down.download + 20*row.upload/up.upload :
      40*ping.rtt/row.rtt + 30*row.download/down.download + 30*row.upload/up.upload,
  })).sort((a,b) => b.score-a.score || a.rtt-b.rtt);
  return { ranked, failed, ping, down, up };
}

export function csvCell(value) {
  let s = String(value ?? '');
  if (/^\s*[=+@-]/.test(s)) s = "'" + s;
  return '"' + s.replaceAll('"','""') + '"';
}
