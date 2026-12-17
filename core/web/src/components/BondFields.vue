<script setup>
import { bondError, ipv4 } from '../lib/bond.js';
import { computed } from 'vue';
const props = defineProps({ l: Object, disabled: Boolean, defaults: Object });
const emit = defineEmits(['change']);
function fill() {
  const x = props.l;
  for (const k of ['iran','abroad']) {
    const ip = props.defaults?.[k];
    if (ipv4(ip) && !x.bond_paths[0][k]) x.bond_paths[0][k] = ip;
  }
  sync();
}
function copySide(k) {
  const rows = props.l.bond_paths;
  for (const p of rows) if (!p[k]) p[k] = rows[0][k];
  sync();
}
const blank = () => ({ iran: '', abroad: '' });
function sync() {
  const x = props.l;
  if (x.bond_mode) {
    if (!x.bond_paths?.length) x.bond_paths = [blank(), blank()];
    x.carriers = x.bond_paths.length;
    x.mux_version = 2;
    if ('mux' in x) x.mux = 2;
  } else x.bond_paths = [];
  emit('change');
}
const pairs = computed(() => {
  const paths = props.l.bond_paths || [];
  const ips = k => [...new Set(paths.map(p => p[k]).filter(Boolean))];
  return ips('iran').flatMap(iran => ips('abroad').map(abroad => ({ iran, abroad })));
});
</script>

<template>
  <fieldset class="bond" :disabled="disabled">
    <legend>{{ $t('باندینگ چند IP · TCP') }}</legend>
    <select :value="l.bond_mode || ''" @change="l.bond_mode = $event.target.value; sync()" :aria-label="$t('حالت باندینگ')">
      <option value="">{{ $t('خاموش') }}</option>
      <option value="balance">{{ $t('توزیع اتصال‌ها · Balance') }}</option>
      <option value="stripe">{{ $t('تجمیع یک اتصال · Stripe') }}</option>
    </select>
    <template v-if="l.bond_mode">
      <p class="hint">{{ $t('۲ تا ۸ جفت IPv4 به ترتیب یکسان روی دو سمت. برای سمت تک‌آی‌پی همان آدرس را تکرار کنید. فقط یک مقصد تعریف کنید. پورت از مقصد و آدرس‌ها از جدول زیر خوانده می‌شوند. آدرس مبدأ باید روی سرور برقرارکنندهٔ اتصال تنظیم شده باشد. شنونده باید روی همهٔ آدرس‌های مقصد در دسترس باشد.') }}</p>
      <p class="hint warn" v-if="l.bond_mode==='stripe'">{{ $t('آزمایشی · مسیر کند می‌تواند سرعت کل را کاهش دهد. قطع یک مسیر ممکن است اتصال جاری را قطع کند.') }}</p>
      <div v-if="!disabled" class="bond-tools">
        <button type="button" v-if="ipv4(defaults?.iran) || ipv4(defaults?.abroad)" class="btn small" @click="fill">{{ $t('آدرس‌های دو سرور') }}</button>
        <button type="button" v-for="k in ['iran','abroad']" :key="k" class="btn small" :title="$t('فقط آدرس‌های خالی پر می‌شوند')" :disabled="!ipv4(l.bond_paths[0]?.[k])" @click="copySide(k)">{{ $t(k==='iran'?'کپی IP ایران':'کپی IP خارج') }}</button>
      </div>
      <div v-for="(p,i) in l.bond_paths" :key="i" class="pair">
        <label>{{ $t('ایران') }} {{i+1}}<input required dir="ltr" v-model.trim="p.iran" placeholder="192.0.2.1" @input="sync"></label>
        <label>{{ $t('خارج') }} {{i+1}}<input required dir="ltr" v-model.trim="p.abroad" placeholder="198.51.100.1" @input="sync"></label>
        <button class="btn small" type="button" :disabled="l.bond_paths.length<=2" @click="l.bond_paths.splice(i,1); sync()">{{ $t('حذف') }}</button>
      </div>
      <button class="btn small" type="button" :disabled="l.bond_paths.length>=8" @click="l.bond_paths.push(blank()); sync()">{{ $t('افزودن مسیر') }}</button>
      <button class="btn small" type="button" :disabled="pairs.length>8 || pairs.length<=l.bond_paths.length || l.bond_paths.some(p=>!p.iran || !p.abroad)" @click="l.bond_paths=pairs; sync()">{{ $t('ساخت همهٔ ترکیب‌ها') }} ({{pairs.length}})</button>
      <p v-if="bondError(l)" role="alert" class="hint warn">{{ $t(bondError(l)) }}</p>
      <p v-if="pairs.length>8" class="hint warn">{{ $t('این ترکیب بیش از ۸ مسیر می‌سازد') }}</p>
      <p class="hint">{{ $t('Mux v2 · برای سنجش مسیرها به «مقایسهٔ واقعی تونل‌ها» بروید. ICMP پشتیبانی نمی‌شود.') }}</p>
    </template>
  </fieldset>
</template>

<style scoped>
.bond-tools { display:flex; flex-wrap:wrap; gap:5px; }
.bond { min-width:0; border:1px solid currentColor; border-radius:12px; padding:12px; margin-block:12px; }
.pair { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)) auto; align-items:end; gap:6px; margin-block:10px; }
.pair input { width:100%; min-width:0; }
</style>
