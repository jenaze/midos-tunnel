export function ipv4(s) {
  if (!s || s === '0.0.0.0' || s === '255.255.255.255') return false;
  const octets = s.split('.');
  return octets.length === 4 && octets.every(n => /^(0|[1-9]\d{0,2})$/.test(n) && Number(n) <= 255)
    && (+octets[0] < 224 || +octets[0] > 239);
}

export function bondError(l) {
  if (!l?.bond_mode || l.kind === 'kernel') return '';
  if (l.transport === 'icmp') return 'باندینگ با ICMP سازگار نیست';
  const paths = l.bond_paths || [];
  if (paths.length < 2 || paths.length > 8) return 'تعداد مسیرها باید بین ۲ و ۸ باشد';
  if (paths.some(p => !ipv4(p.iran) || !ipv4(p.abroad))) return 'در هر ردیف دو آدرس IPv4 معتبر وارد کنید';
  if (new Set(paths.map(p => p.iran + '/' + p.abroad)).size !== paths.length) return 'جفت IP تکراری است';
  return '';
}

export function bondSettings(l) {
  if (l.kind !== 'direct' || !l.bond_mode || l.transport === 'icmp') return {};
  const bond_paths = (l.bond_paths || []).map(({iran, abroad}) => ({iran, abroad}));
  return { bond_mode: l.bond_mode, bond_paths, carriers: bond_paths.length, mux_version: 2 };
}

export function pathRows(l, nodes) {
  if (!l?.bond_mode || l.kind !== 'direct' || l.transport === 'icmp') return [];
  const reports = [l.a,l.b].map(id => nodes[id]?.stats).filter(s => s && !s.error)
    .map(s => s.tunnels?.find(t => t.name === l.tunnel)?.paths).filter(Boolean);
  return (l.bond_paths || []).map((p,i) => {
    const id = i+1;
    const readings = reports.map(r => r[id]).filter(v => v != null);
    const status = !l.tunnel ? 'draft' : !reports.length ? 'unknown' :
      !readings.length ? 'down' : readings.length === 2 ? 'up' : 'partial';
    const times = readings.filter(v => v > 0);
    return { ...p, id, status, rtt: times.length ? times.reduce((a,b)=>a+b,0)/times.length : null };
  });
}
