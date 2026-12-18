<script setup>
import { computed, ref } from 'vue';
import { api } from '../lib/api.js';
import { nodeName } from '../lib/fleet.js';
import { t } from '../lib/i18n.js';
import AppIcon from './AppIcon.vue';
import GlassWindow from './GlassWindow.vue';

const props = defineProps({ cable:String, local:String, kernel:Boolean });
const emit = defineEmits(['refresh']);
const visible = ref(false), loading = ref(false), running = ref(false), complete = ref(false);
const error = ref(''), results = ref([]), standby = ref(false), choices = ref([]), selected = ref('');
const link = computed(()=>choices.value.find(l=>l.id===selected.value));
const label = computed(()=>t(props.cable?'ری‌استارت دو سمت':'ری‌استارت محلی'));
const roles = {iran:'ایران',kharej:'خارج',standby:'پشتیبان',local:'میزبان پنل'};
async function show() {
  error.value = '';
  results.value = [];
  choices.value = [];
  standby.value = complete.value = false;
  visible.value = true;
  if (!props.cable) return;
  loading.value = true;
  try {
    const f = await api('GET','/api/fleet');
    const name = id => {
      const n = f.nodes.find(v=>v.id===id);
      return n ? nodeName(n) : id;
    };
    choices.value = f.links.filter(l=>l.tunnel && (props.kernel
      ? l.kind==='kernel' && [l.a,l.b].includes('self')
      : l.id===props.cable)).map(l=>({...l, ends:name(l.a)+' ↔ '+name(l.b),
        backup:l.fallback?.node ? name(l.fallback.node) : t('همان سرور خارج')}));
    selected.value = props.cable;
    if (!link.value) error.value = t('این کابل پیدا نشد؛ صفحه را تازه کنید');
  } catch(e) { error.value=e.message; }
  finally { loading.value=false; }
}
async function restart() {
  if (running.value || complete.value || loading.value || error.value) return;
  running.value=true;
  const l = link.value;
  try {
    if (props.cable) {
      const r=await api('POST','/api/fleet/restart',{id:l.id,tunnel:l.tunnel,standby:!!l.fallback && standby.value});
      results.value=r.results;
    } else {
      await api('POST',props.kernel?'/api/kernel/action':'/api/tunnels/'+encodeURIComponent(props.local)+'/action',{action:'restart'});
      results.value=[{role:'local',host:props.local,ok:true}];
    }
  } catch(e) {
    results.value=e.data?.results || [];
    error.value=e.message;
  } finally {
    running.value=false;
    complete.value=true;
    emit('refresh');
  }
}
</script>

<template>
  <button type="button" class="btn small restart-trigger" :title="label" :aria-label="label" @click.stop.prevent="show">
    <AppIcon name="redo"/>{{ label }}
  </button>
  <GlassWindow v-if="visible" :title="label" icon="redo" :width="540" :closable="!running" @close="visible=false">
    <div class="restart-info" aria-live="polite">
      <span v-if="loading" class="spin"></span>
      <template v-else-if="!complete && !error">
        <select v-if="choices.length>1" v-model="selected" :aria-label="$t('انتخاب کابل')">
          <option v-for="l in choices" :key="l.id" :value="l.id">{{ l.ends }}</option>
        </select>
        <strong dir="auto">{{ link ? link.ends : local }}</strong>
        <div v-if="link" dir="ltr">{{ link.tunnel }}</div>
        <p>{{ $t(cable?'فقط سرویس تانل روی هر دو سرور دوباره اجرا می‌شود. اتصال‌های فعال قطع می‌شوند. تنظیمات و کلیدها حفظ می‌شوند.':'فقط سرویس روی میزبان پنل دوباره اجرا می‌شود. اتصال‌های فعال قطع می‌شوند.') }}</p>
        <p v-if="kernel || link?.kind==='kernel'" class="hint warn">{{ $t('ری‌استارت هاب کرنلی روی ارتباط همهٔ همتاهای آن اثر می‌گذارد.') }}</p>
        <label v-if="link?.fallback" class="check">
          <input type="checkbox" v-model="standby" :disabled="running"/>
          {{ $t('سرویس پشتیبان هم ری‌استارت شود') }} · {{ link.backup }}
        </label>
      </template>
      <p v-if="error" role="alert" class="warn">{{ error }}</p>
      <div v-for="r in results" :key="r.role" class="restart-result">
        <b>{{ $t(roles[r.role]) }} · <bdi>{{ r.host }}</bdi></b>
        <span :class="r.ok?'ok':'warn'">{{ $t(r.ok?'ری‌استارت شد':'ناموفق') }}</span>
        <pre v-if="r.error" class="logs">{{ r.error }}</pre>
      </div>
      <p v-if="complete && !error" class="hint">{{ $t('پس از اتصال مجدد، وضعیت حامل‌ها را بررسی کنید.') }}</p>
    </div>
    <template #foot>
      <button v-if="!complete && !error" type="button" class="btn primary restart-submit" :disabled="loading || running" @click="restart">
        <span v-if="running" class="spin"></span>{{ $t(running?'در حال ری‌استارت…':'تأیید ری‌استارت') }}
      </button>
      <button type="button" class="btn restart-close" :disabled="running" @click="visible=false">{{ $t(complete || error?'بستن':'انصراف') }}</button>
    </template>
  </GlassWindow>
</template>

<style>
.restart-info{display:grid;gap:12px;overflow-wrap:anywhere}
.restart-result{display:flex;flex-wrap:wrap;justify-content:space-between;gap:8px;padding:12px;border-radius:12px;background:var(--raised)}
.restart-result pre{flex-basis:100%;min-width:0}
.restart-result .ok{color:var(--ok)}
.trow-end .restart-trigger{white-space:nowrap}
@media(min-width:761px) and (max-width:1080px),(min-width:1200px) and (max-width:1290px){
  .tunnels .trow{grid-template-columns:repeat(4,minmax(0,1fr))}
  .tunnels .trow .tname,.tunnels .trow .trow-end{grid-column:1/-1}
}
</style>
