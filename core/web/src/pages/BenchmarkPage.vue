<script setup>
import { makeReport, csvCell } from '../lib/benchmark.js';
import { ref, computed, onMounted, onBeforeUnmount } from 'vue';
import { api } from '../lib/api.js';
import { fail, toast } from '../lib/toast.js';
import { fa, ms } from '../lib/format.js';
import { useRoute } from 'vue-router';
import { t, pct, fwd, isFa } from '../lib/i18n.js';
import { nodeName, cableKindText, KERNEL_MODES } from '../lib/fleet.js';
import { TRANSPORTS, trName } from '../lib/constants.js';
import PageHead from '../components/PageHead.vue';
import FormField from '../components/FormField.vue';
import AppIcon from '../components/AppIcon.vue';

// Path test: pick (or type) a server and a few TCP ports and see what gets
// through and how fast, before committing to a transport. It runs from this
// server or from one of the fleet's; a tunnel the designer built between two
// other servers is tested from the end that dials, toward the other.
const route = useRoute();
const stamp = when => new Date(when).toLocaleString(isFa() ? 'fa-IR' : 'en-US');
const requests = new AbortController();
const options = {signal:requests.signal};
onBeforeUnmount(() => {
  cancelLab.value = true;
  stopped.value = true;
  requests.abort();
});
const defaults = { tcp:45101,tls:45102,ws:45103,stealth:45104,grpc:45105,ssh:45106,kcp:45107,quic:45108,dns:45109,icmp:0,gre:45111,fou:45112,esp:45113,espudp:45114,ipsec:45115 };
const protocols = Object.keys(defaults);
const labNodes = ref([]);
const source = ref('');
const destination = ref('');
const labSize = ref(1);
const streams = ref(1);
const labPorts = ref({...defaults});
const enabled = ref([...protocols]);
const report = ref(null);
const current = ref('');
const cancelLab = ref(false);
const invalidPorts = computed(() => enabled.value.some(k => k!=='icmp' && (!Number.isInteger(labPorts.value[k]) || labPorts.value[k]<1 || labPorts.value[k]>65535)));
const labBusy = computed(()=>!!current.value);
function labName(id) { return labNodes.value.find(n=>n.id===id)?.label || id; }
async function runLab(single = '') {
  if (labBusy.value || active.value || running.value || !source.value || !destination.value || source.value===destination.value || !enabled.value.length || invalidPorts.value) return;
  const keys = single ? [single] : protocols.filter(k=>enabled.value.includes(k));
  const signature = JSON.stringify([source.value,destination.value,labSize.value,streams.value,labPorts.value,enabled.value]);
  const list = single && report.value?.signature===signature ? report.value.list.filter(x=>x.key!==single) : [];
  const label = labName(source.value)+' → '+labName(destination.value);
  const volume = [8,64,256][labSize.value-1];
  cancelLab.value=false;
  report.value=null;
  try {
    for (const [i,key] of keys.entries()) {
      if (cancelLab.value || requests.signal.aborted) break;
      const port=labPorts.value[key];
      current.value=(i+1)+' / '+keys.length+' · '+key.toUpperCase();
      const item={key,name:key.toUpperCase(),port,when:Date.now()};
      try {
        const data=await api('POST','/api/protocol-probe',{from:source.value,to:destination.value,protocol:key,port,size:labSize.value,streams:streams.value},options);
        if (![data.rtt,data.download,data.upload].every(v=>Number.isFinite(v) && v>0)) throw new Error('نتیجه ناقص');
        list.push({...item,...data});
      } catch(e) { list.push({...item,error:e.data?.error || e.message || String(e)}); }
    }
  } finally {
    current.value='';
    report.value={label,volume,signature,list,aborted:cancelLab.value,when:Date.now(),...makeReport(list)};
  }
}
function exportLab() {
  const lines=[[...['مبدأ و مقصد','زمان','حجم هر جهت (MiB)','پروتکل','پورت','پینگ ms','Streams','Idle P95 (ms)','Jitter (ms)','Upload P95 (ms)','Download P95 (ms)','Upload samples','Download samples','دانلود Mbps','آپلود Mbps','امتیاز','خطای آزمون'].map(k=>t(k))]];
  for (const r of [...report.value.ranked,...report.value.failed]) lines.push([report.value.label,stamp(r.when),report.value.volume,r.name,r.port||'',r.rtt,r.streams,r.p95_ms,r.jitter_ms,r.up_p95_ms,r.down_p95_ms,r.up_samples,r.down_samples,r.download,r.upload,r.score,t(r.error)]);
  const csv = lines.map(row => row.map(csvCell).join(',')).join('\r\n');
  const a=document.createElement('a');
  a.href=URL.createObjectURL(new Blob(['\ufeff'+csv],{type:'text/csv;charset=utf-8'}));
  a.download='midos-protocols-'+Date.now()+'.csv';
  a.click();
  setTimeout(()=>URL.revokeObjectURL(a.href),1000);
}

const TCP_TRANSPORTS = ['tls', 'ws', 'tcp', 'stealth', 'grpc', 'ssh'];
const host = ref('');
const ports = ref([{ port: '', transport: 'tls' }]);
const pick = ref('');
const tunnels = ref([]);
const choices = ref([]);
const selected = ref([]);
const size = ref(2);
const active = ref('');
const rows = ref([]);
const stopped = ref(false);
const displayLabel = label => label.replace('تونل معکوس',t('تونل معکوس'));
const ranking = computed(() => makeReport(rows.value).ranked);
const plan = computed(() => choices.value.filter(x => selected.value.includes(x.key)).flatMap(item =>
  !item.paths?.length ? [item] : [
    ...item.paths.map((p,i)=>({...item,lane:i+1,label:item.label+' · #'+(i+1)+' · '+p.iran+' ↔ '+p.abroad})),
    ...(item.mode==='stripe' ? [{...item,lane:-1,label:item.label+' · Stripe'}] : [])
  ]));
const gains = computed(() => rows.value.filter(r=>r.lane===-1 && !r.error).map(r=>{
  const singles=rows.value.filter(s=>s.group===r.group && s.lane>0 && !s.error);
  const ratio=k=>(r[k]/Math.max(...singles.map(s=>s[k]))).toFixed(2);
  return displayLabel(r.label)+' · '+(r.paths===r.expected && singles.length===r.expected ?
    t('نسبت به بهترین مسیر هر جهت · دانلود {d}× · آپلود {u}×',{d:ratio('download'),u:ratio('upload')}) :
    t('مسیرهای فعال یا نتایج ناقص است. نسبت محاسبه نشد.'));
}));
async function compareLinks() {
  rows.value = [];
  stopped.value = false;
  try {
    for (const item of plan.value) {
      if (stopped.value || requests.signal.aborted) break;
      active.value = item.label;
      try {
        const data = await api('POST','/api/link-test',{id:item.id || '',link:item.link || '',lane:item.lane || 0,size:size.value},options);
        if (item.lane && (!data.paths || (item.lane===-1 && data.paths<2))) throw Error('پشتیبانی باندینگ را در هر دو سمت بررسی کنید');
      rows.value.push({group:item.key,lane:item.lane,expected:item.paths?.length,label:item.label+(item.lane===-1?' ('+data.paths+')':''),...data});
      } catch (e) {
        rows.value.push({label:item.label,error:e.data?.error || e.message || String(e)});
      }
    }
  } finally { active.value = ''; }
}
const from = ref('self');
const sources = ref([]); // fleet servers the test can run from
const cables = ref([]); // tunnels between two other servers
const running = ref(false);
const result = ref(null);

function fromCable(c) {
  from.value = c.from;
  host.value = c.host;
  if (c.kind === 'kernel') {
    // a kernel tunnel rides MOI/ESP, which has no handshake to time: test the
    // route and the ports a relay between the two would use
    if (!ports.value.some((p) => p.port)) ports.value = [{ port: '443', transport: 'tls' }];
    return;
  }
  ports.value = TCP_TRANSPORTS.includes(c.transport) && c.port ? [{ port:String(c.port),transport:c.transport }] : [{port:'',transport:'tcp'}];
  if (!ports.value[0].port) toast(t('برای این مسیر یک پورت TCP وارد کنید'));
}

async function fromTunnel() {
  if (!pick.value) return;
  const c = cables.value.find((x) => x.id === pick.value);
  if (c) { fromCable(c); return; }
  from.value = 'self';
  try {
    const tunnel = await api('GET', '/api/tunnels/' + encodeURIComponent(pick.value));
    const c = tunnel.config || {};
    const eps = (c.endpoints && c.endpoints.length) ? c.endpoints : (c.server ? [{ server: c.server, transport: c.transport || 'tls' }] : []);
    if (!eps.length) { toast(t('این تانل سمت سرور است؛ آدرس مقصد را دستی وارد کنید'), 'err'); return; }
    const entries = eps.filter(e=>TCP_TRANSPORTS.includes(e.transport)).map(e=>{
      const m = /^(?:\[([^\]]+)\]|([^:]+)):(\d+)$/.exec(e.server);
      return m && {host:m[1]||m[2],port:m[3],transport:e.transport};
    }).filter(Boolean);
    const first = eps[0];
    host.value = entries[0]?.host || (first.transport==='icmp' ? first.server : first.server.replace(/:\d+$/,'').replace(/^\[|\]$/g,''));
    ports.value = entries.filter(e=>e.host===host.value);
    if (!ports.value.length) {
      ports.value=[{port:'',transport:'tcp'}];
      toast(t('برای این مسیر یک پورت TCP وارد کنید'));
    }
  } catch (e) { fail(e); }
}

async function run() {
  const rows = ports.value.map((p) => ({ port: parseInt(p.port, 10) || 0, transport: p.transport })).filter((p) => p.port > 0);
  if (!host.value.trim()) { toast(t('آدرس سرور را وارد کنید'), 'err'); return; }
  if (!rows.length) { toast(t('حداقل یک پورت اضافه کنید'), 'err'); return; }
  running.value = true;
  result.value = null;
  try { result.value = await api('POST', '/api/benchmark', { host: host.value.trim(), from: from.value, ports: rows },options); }
  catch (e) { fail(e); }
  running.value = false;
}

const probes = computed(() => (result.value ? result.value.probes.slice().sort((a, b) => {
  if (a.reachable !== b.reachable) return a.reachable ? -1 : 1;
  return a.loss_pct - b.loss_pct || (a.avg_ms || 1e9) - (b.avg_ms || 1e9);
}) : []));
const maxRtt = computed(() => Math.max(1, ...probes.value.filter((p) => p.reachable).map((p) => p.avg_ms || 0)));

onMounted(async () => {
  try {
    const ts = await api('GET', '/api/tunnels');
    choices.value = ts.filter(x => x.config?.mode === 'client' && x.config.stats_listen)
      .map(x => ({key:'local:'+x.id,id:x.id,mode:x.config.bond_mode,paths:x.config.bond_mode ? x.config.bond_paths : null,label:x.id + ' · ' + (x.config.endpoints?.[0]?.server || x.config.server || 'تونل معکوس')}));
    tunnels.value = ts.filter((t) => { const c = t.config || {}; return (c.endpoints && c.endpoints.length) || c.server; }).map((t) => t.id);
  } catch (_) { /* the picker is optional */ }
  try {
    const f = await api('GET', '/api/fleet');
    labNodes.value=f.nodes.filter(n=>n.state==='ready' || n.kind==='self').map(n=>({id:n.id,role:n.role,label:nodeName(n)}));
    source.value=(labNodes.value.find(n=>n.role==='iran') || labNodes.value[0])?.id || '';
    destination.value=(labNodes.value.find(n=>n.role==='kharej' && n.id!==source.value) || labNodes.value.find(n=>n.id!==source.value))?.id || '';
    if (labNodes.value.some(n=>n.id===route.query.source) && labNodes.value.some(n=>n.id===route.query.destination)) {
      source.value=route.query.source;
      destination.value=route.query.destination;
    }
    const byId = Object.fromEntries(f.nodes.map((n) => [n.id, n]));
    for (const l of f.links || []) {
      const a = byId[l.a], b = byId[l.b];
      if (!a || !b || !l.tunnel || l.kind !== 'direct') continue;
      const src = a.role === 'iran' || a.kind === 'iran' ? a : b;
      if (src.kind !== 'iran') continue;
      choices.value.push({key:'remote:'+l.id,link:l.id,mode:l.bond_mode,paths:l.bond_mode ? l.bond_paths : null,label:nodeName(a)+' ↔ '+nodeName(b)+' · '+l.tunnel+' · '+l.transport});
    }
    sources.value = f.nodes.filter((n) => n.kind !== 'self' && n.state === 'ready').map((n) => ({ id: n.id, name: nodeName(n) }));
    cables.value = (f.links || []).filter((l) => l.tunnel && byId[l.a] && byId[l.b] && byId[l.a].kind !== 'self' && byId[l.b].kind !== 'self')
      .map((l) => {
        const [iran, kharej] = byId[l.a].role === 'kharej' ? [byId[l.b], byId[l.a]] : [byId[l.a], byId[l.b]];
        // a reverse tunnel is dialled by the Kharej end
        const [src, dst] = l.kind === 'direct' && l.reverse ? [kharej, iran] : [iran, kharej];
        return { id: 'net:' + l.id, from: src.id, host: dst.host || dst.ip, kind: l.kind, port: l.port, transport: l.transport,
          label: nodeName(iran) + ' ' + fwd() + ' ' + nodeName(kharej) + ' · ' + cableKindText(l, KERNEL_MODES) };
      });
  } catch (_) { /* no fleet: the test runs from this server */ }
  if (route.query.compare) {
    const choice = choices.value.find(x => x.key === route.query.compare);
    if (choice) selected.value = [choice.key];
    else toast(t('تونل برای آزمون در دسترس نیست'), 'err');
    requestAnimationFrame(() => document.getElementById('compare-links')?.scrollIntoView());
  }
});
</script>

<template>
  <div>
    <PageHead :title="$t('تست مسیر')" tag="PATH TEST // REACHABILITY" />
    <section class="card link-compare lab">
      <h2>{{ $t('پیدا کردن بهترین پروتکل') }}</h2>
      <p>{{ $t('با یک کلیک، پروتکل‌های انتخابی به‌ترتیب از مبدأ به مقصد سنجیده می‌شوند. هر دو سرور باید در بخش سرورها آماده و به‌روز باشند.') }}</p>
      <div class="lab-grid">
        <label>{{ $t('مبدأ') }}
          <select v-model="source" :disabled="labBusy"><option value="">{{ $t('انتخاب مبدأ') }}</option><option v-for="n in labNodes" :key="n.id" :value="n.id">{{n.label}}</option></select>
        </label>
        <label>{{ $t('مقصد') }}
          <select v-model="destination" :disabled="labBusy"><option value="">{{ $t('انتخاب مقصد') }}</option><option v-for="n in labNodes" :key="n.id" :value="n.id" :disabled="source===n.id">{{n.label}}</option></select>
        </label>
        <label>{{ $t('جریان‌های هم‌زمان روی یک حامل') }}
          <select v-model="streams" :disabled="labBusy"><option :value="1">1</option><option :value="4">4</option></select>
        </label>
        <label>{{ $t('حجم در هر جهت') }}
          <select v-model="labSize" :disabled="labBusy"><option v-for="(n,i) in [8,64,256]" :value="i+1" :key="n">{{n}} MiB</option></select>
        </label>
      </div>
      <p v-if="labNodes.length<2">{{ $t('ابتدا دو سرور را در بخش مدیریت سرورها آماده کنید.') }}</p>
      <div class="row-wrap">
        <button class="btn" :disabled="labBusy" @click="enabled=[...protocols]">{{ $t('انتخاب همه') }}</button>
        <button class="btn" :disabled="labBusy" @click="enabled=[]">{{ $t('پاک کردن انتخاب') }}</button>
        <button class="btn" :disabled="labBusy" @click="labPorts={...defaults}">{{ $t('پورت‌های پیش‌فرض') }}</button>
      </div>
      <div class="lab-ports">
        <div v-for="k in protocols" :key="k">
          <label><input type="checkbox" v-model="enabled" :value="k" :disabled="labBusy"><bdi>{{k.toUpperCase()}}</bdi></label>
          <input v-if="k!=='icmp'" v-model.number="labPorts[k]" :aria-label="$t('پورت')+' '+k" type="number" min="1" max="65535" dir="ltr" :disabled="labBusy || !enabled.includes(k)">
          <small v-else>{{ $t('بدون پورت') }}</small>
        </div>
      </div>
      <p>{{ $t('پورت‌ها روی مقصد موقتاً استفاده می‌شوند. فایروال تغییر نمی‌کند. برای GRE، FOU، ESP، ESPUDP و IPsec پورت مربوط به آزمون TCP داخل مسیر کرنلی فعال است.') }}</p>
      <p v-if="invalidPorts">{{ $t('پورت باید عدد صحیح بین ۱ تا ۶۵۵۳۵ باشد.') }}</p>
      <div class="row-wrap">
        <button class="btn primary" :disabled="labBusy || !!active || running || !source || !destination || source===destination || invalidPorts || !enabled.length" @click="runLab()">{{ $t('آزمون ترتیبی {a} پروتکل و گزارش نهایی', { a:enabled.length }) }}</button>
        <button v-if="labBusy" class="btn" :disabled="cancelLab" @click="cancelLab=true">{{ $t('توقف بعد از این پروتکل') }}</button>
        <span aria-live="polite" v-if="labBusy">{{ $t('در حال آزمون') }} <bdi>{{current}}</bdi></span>
        <span v-else>{{ $t('حداکثر دادهٔ آزمون {a} MiB', { a:enabled.length * 2 * [8,64,256][labSize-1] }) }}</span>
      </div>
      <article v-if="report" aria-live="polite">
        <h3>{{ $t(report.aborted?'گزارش تا زمان توقف':'گزارش نهایی') }} · <bdi>{{report.label}}</bdi></h3>
        <p>{{ $t('{a} · {b} MiB در هر جهت · {c} موفق از {d}', { a:stamp(report.when), b:report.volume, c:report.ranked.length, d:report.list.length }) }}</p>
        <template v-if="report.ranked.length">
          <div class="lab-grid">
            <strong v-if="report.ranked.length>1 && !report.aborted">{{ $t('برندهٔ کلی {a} · {b} از ۱۰۰', { a:report.ranked[0].name, b:report.ranked[0].score.toFixed(1) }) }}</strong>
            <strong v-else-if="report.ranked.length>1">{{ $t('بهترین نتیجه تا زمان توقف {a}', { a:report.ranked[0].name }) }}</strong>
            <strong v-else>{{ $t('فقط {a} موفق بود؛ مقایسه کافی نیست.', { a:report.ranked[0].name }) }}</strong>
            <span>{{ $t('کمترین پینگ {a} · {b} ms', { a:report.ping.name, b:report.ping.rtt.toFixed(2) }) }}</span>
            <span>{{ $t('بهترین دانلود {a} · {b} Mbps', { a:report.down.name, b:report.down.download.toFixed(1) }) }}</span>
            <span>{{ $t('بهترین آپلود {a} · {b} Mbps', { a:report.up.name, b:report.up.upload.toFixed(1) }) }}</span>
          </div>
          <p>{{ $t('وزن امتیاز از پینگ عادی ۲۰٪، پینگ زیر بار ۳۰٪، نوسان ۱۰٪ و سرعت هر جهت ۲۰٪ است. اعداد داخل پرانتز تعداد نمونه هستند.') }} · {{report.ranked[0].streams}} × {{ $t('جریان') }}</p>
          <div class="link-scroll"><table>
            <thead><tr><th>{{ $t('رتبه') }}</th><th>{{ $t('پروتکل') }}</th><th>{{ $t('پورت') }}</th><th>{{ $t('پینگ ms') }}</th><th>P95 (ms)</th><th>{{ $t('نوسان') }} (ms)</th><th>↑ P95 (ms)</th><th>↓ P95 (ms)</th><th>{{ $t('دانلود Mbps') }}</th><th>{{ $t('آپلود Mbps') }}</th><th>{{ $t('امتیاز') }}</th></tr></thead>
            <tbody><tr v-for="(r,i) in report.ranked" :key="r.key"><td>{{i+1}}</td><td>{{r.name}}</td><td>{{r.port||'—'}}</td><td>{{r.rtt.toFixed(2)}}</td><td>{{r.p95_ms?.toFixed(2) ?? '—'}}</td><td>{{r.jitter_ms?.toFixed(2) ?? '—'}}</td><td>{{r.up_p95_ms?.toFixed(2) ?? '—'}} ({{r.up_samples}})</td><td>{{r.down_p95_ms?.toFixed(2) ?? '—'}} ({{r.down_samples}})</td><td>{{r.download.toFixed(1)}}</td><td>{{r.upload.toFixed(1)}}</td><td>{{r.score.toFixed(1)}}</td></tr></tbody>
          </table></div>
        </template>
        <p v-else>{{ $t('هیچ آزمونی کامل نشد. پورت‌ها، دسترسی و نسخهٔ دو سرور را بررسی کنید.') }}</p>
        <div v-for="r in report.failed" :key="r.key" class="row-wrap">
          <span>{{r.name}} {{r.port||''}} · {{$t(r.error)}}</span>
          <button v-if="enabled.includes(r.key) && report.signature===JSON.stringify([source,destination,labSize,streams,labPorts,enabled])" class="btn" :disabled="invalidPorts || !!active || running" @click="runLab(r.key)">{{ $t('تکرار با تنظیم فعلی') }}</button>
        </div>
        <button class="btn" @click="exportLab">{{ $t('دانلود گزارش CSV') }}</button>
      </article>
    </section>
    <section id="compare-links" class="card link-compare">
      <h2>{{ $t('مقایسهٔ واقعی تونل‌ها') }}</h2>
      <p v-if="choices.some(x=>x.paths?.length)">{{ $t('در Balance مسیرها جداگانه تست می‌شوند. در Stripe تست تجمیعی نیز اجرا می‌شود.') }}</p>
      <p v-for="g in gains" v-show="!active" :key="g">{{g}}</p>
      <p>{{ $t('تونل‌های یک جفت سرور را انتخاب کنید. هر دو سمت باید به‌روز باشند. آپلود از کلاینت به سرور است. آزمون‌ها به‌ترتیب اجرا می‌شوند و ممکن است موقتاً روی ترافیک اثر بگذارند.') }}</p>
      <p v-if="!choices.length">{{ $t('تونل کلاینت با آمار فعال یا لینک نرم‌افزاری مدیریت‌شده پیدا نشد.') }}</p>
      <label v-for="c in choices" :key="c.key">
        <input type="checkbox" v-model="selected" :disabled="!!active" :value="c.key"> <bdi>{{ displayLabel(c.label) }}</bdi>
      </label>
      <div class="row-wrap">
        <select v-model="size" :disabled="!!active" :aria-label="$t('حجم هر جهت')">
          <option v-for="(n,i) in [8,64,256]" :key="n" :value="i+1">{{ $t('{a} MiB در هر جهت', { a:n }) }}</option>
        </select>
        <button class="btn primary" :disabled="labBusy || !!active || !selected.length" @click="compareLinks">{{ $t('شروع مقایسه · {a} MiB', { a:2*[8,64,256][size-1]*plan.length }) }}</button>
        <button v-if="active" class="btn" @click="stopped=true">{{ $t('توقف بعد از این تست') }}</button>
      </div>
      <p aria-live="polite" v-if="active">{{ $t('در حال سنجش {a} …', { a:displayLabel(active) }) }}</p>
      <p v-for="r in rows.filter(x=>x.error)" :key="r.label">{{displayLabel(r.label)}} — {{$t(r.error)}}</p>
      <template v-if="ranking.length">
        <strong v-if="!active && ranking.length>1">{{ $t('بهترین نتیجهٔ موفق · {a}', { a:displayLabel(ranking[0].label) }) }}</strong>
        <p>{{ $t('امتیاز نسبی از ۱۰۰ بر اساس میانهٔ ۹ پینگ (۴۰٪)، دانلود (۳۰٪) و آپلود (۳۰٪) روی یک جریان') }}</p>
        <div class="link-scroll"><table>
          <thead><tr><th>{{ $t('تونل') }}</th><th>{{ $t('پینگ ms') }}</th><th>{{ $t('دانلود Mbps') }}</th><th>{{ $t('آپلود Mbps') }}</th><th>{{ $t('امتیاز') }}</th></tr></thead>
          <tbody><tr v-for="r in ranking" :key="r.label"><td>{{displayLabel(r.label)}}</td><td>{{r.rtt.toFixed(2)}}</td><td>{{r.download.toFixed(1)}}</td><td>{{r.upload.toFixed(1)}}</td><td>{{r.score.toFixed(1)}}</td></tr></tbody>
        </table></div>
      </template>
    </section>
    <div class="card">
      <FormField :label="$t('سرور مقصد')">
        <div class="row-wrap">
          <input v-model="host" type="text" dir="ltr" :placeholder="$t('مثلاً 203.0.113.9 یا example.com')" />
          <select v-model="pick" @change="fromTunnel"><option value="">{{ $t('انتخاب از تانل‌ها…') }}</option><option v-for="id in tunnels" :key="id" :value="id">{{ id }}</option>
            <option v-for="c in cables" :key="c.id" :value="c.id">{{ c.label }}</option></select>
        </div>
      </FormField>
      <FormField v-if="sources.length" :label="$t('تست از')">
        <select v-model="from"><option value="self">{{ $t('این سرور') }}</option><option v-for="n in sources" :key="n.id" :value="n.id">{{ n.name }}</option></select>
      </FormField>
      <FormField :label="$t('پورت‌ها (ترنسپورت‌های مبتنی بر TCP)')">
        <div v-for="(p, i) in ports" :key="i" class="port-row">
          <input v-model="p.port" type="number" min="1" max="65535" dir="ltr" />
          <select v-model="p.transport"><option v-for="k in TCP_TRANSPORTS" :key="k" :value="k">{{ TRANSPORTS[k].name }}</option></select>
          <button class="btn small icon-only" :title="$t('حذف')" @click="ports.splice(i, 1)"><AppIcon name="close" /></button>
        </div>
        <button class="btn small" @click="ports.push({ port: '', transport: 'tls' })"><AppIcon name="plus" /> {{ $t('افزودن پورت') }}</button>
      </FormField>
      <button class="btn primary"  :disabled="running || labBusy" @click="run"><span v-if="running" class="spin"></span><AppIcon v-else name="gauge" /> {{ $t('اجرای تست') }}</button>
      <p class="hint">{{ $t('KCP/QUIC/DNS روی UDP و ICMP از یک‌سو قابل زمان‌سنجی نیستند؛ این تست دسترس‌پذیری و تأخیر دست‌دادن TCP را می‌سنجد.') }}</p>
    </div>

    <div v-if="running" class="card bench-wait"><span class="spin"></span> {{ $t('در حال تست… (چند ثانیه)') }}</div>
    <template v-if="result">
      <div class="card reco" :class="{ bad: !result.recommend.ok }">
        <div class="tag">{{ $t('پیشنهاد') }}<template v-if="result.from"> · {{ $t('از «{name}»', { name: result.from }) }}</template></div>
        <div v-if="result.recommend.ok" class="reco-line">
          <AppIcon name="check" draw /> <b>{{ $t('پورت') }} <span class="num">{{ fa(result.recommend.port) }}</span></b>
          · {{ trName(result.recommend.transport) }} · <span class="faint num">{{ ms(result.recommend.avg_ms) }}</span>
        </div>
        <div v-else>{{ $t('هیچ پورتی پاسخ نداد؛ احتمالاً مسدود است یا سرویس بالا نیست.') }}</div>
      </div>
      <div class="card">
        <div class="card-head"><h3><AppIcon name="pulse" /> {{ $t('مسیر ICMP (ping)') }}</h3></div>
        <div v-if="result.icmp.error" class="muted">{{ $t('پاسخی از ping نیامد ({err}) — بسیاری از سرورها به ping جواب نمی‌دهند.', { err: result.icmp.error }) }}</div>
        <div v-else class="kv-row">
          <div class="tcell"><div class="tag">LOSS</div><div class="v num">{{ fa(result.icmp.loss_pct) }}{{ pct() }}</div></div>
          <div class="tcell"><div class="tag">RTT</div><div class="v num">{{ ms(result.icmp.avg_ms) }}</div></div>
        </div>
      </div>
      <div class="card">
        <div class="card-head"><h3><AppIcon name="gauge" /> {{ $t('پورت‌ها') }}</h3></div>
        <div class="tunnels">
          <div v-for="p in probes" :key="p.port + p.transport" class="lrow card" :class="{ off: !p.reachable }">
            <div class="tname"><i class="dot" :class="p.reachable ? 'ok' : 'bad'"></i><span class="ltr">:{{ p.port }}</span><span class="pill">{{ trName(p.transport) }}</span></div>
            <div class="tcell"><div class="tag">STATUS</div><div class="v">{{ p.reachable ? $t('باز') : (p.error || $t('بسته')) }}</div></div>
            <div class="tcell"><div class="tag">{{ $t('شکست اتصال TCP') }}</div><div class="v num">{{fa(p.loss_pct)}}{{pct()}}</div></div>
            <div class="tcell grow"><div class="tag">RTT</div>
              <div v-if="p.reachable" class="rtt-cell"><span class="num">{{ ms(p.avg_ms) }}</span><div class="ubar"><div class="ufill" :style="{ width: Math.max(2, 100 * (p.avg_ms || 0) / maxRtt) + '%' }"></div></div></div>
              <span v-else class="faint">—</span>
            </div>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>

<style>
.lab-grid,.lab-ports {display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,215px),1fr));gap:12px}
.lab-grid label {flex-direction:column;align-items:stretch!important}
.lab-ports>div,.lab-grid>span,.lab-grid>strong {display:flex;gap:8px;align-items:center;justify-content:space-between;padding:12px;border:1px solid #8794ab40;border-radius:12px}
.lab-ports input[type=number]{width:94px}
.lab article {display:grid;grid-template-columns:minmax(0,1fr);gap:14px}
.lab article .row-wrap {align-items:center;justify-content:space-between}
.lab article .btn {justify-self:start}
.lab p {line-height:1.9}

.link-compare { display:grid; gap:14px; margin-bottom:18px; min-width:0; grid-template-columns:minmax(0,1fr); }
.link-compare label { display:flex; gap:10px; align-items:center; overflow-wrap:anywhere; }
.link-compare input { width:auto; }
.link-compare strong { color:#38d9ae; }
.link-scroll { overflow:auto; }
.link-scroll table { width:100%; text-align:start; white-space:nowrap; }
.link-scroll td,.link-scroll th { padding:10px; }

.row-wrap { display: flex; gap: 8px; flex-wrap: wrap; }
.row-wrap > input { flex: 1 1 220px; }
.row-wrap > select { flex: 0 1 220px; }
.port-row { display: flex; gap: 8px; align-items: center; margin-bottom: 8px; }
.port-row input { width: 130px; }
.port-row select { width: 150px; }
.bench-wait, .reco { margin-top: 16px; }
.reco-line { font-size: 16px; margin-top: 4px; display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.reco-line .ic { color: var(--ok); font-size: 20px; }
.reco.bad { box-shadow: inset -3px 0 0 var(--bad); }
.kv-row { display: flex; gap: 28px; flex-wrap: wrap; }
.rtt-cell { display: flex; align-items: center; gap: 10px; }
.rtt-cell .ubar { flex: 1 1 auto; }
</style>
