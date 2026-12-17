<script setup>
import { computed } from 'vue';
const props = defineProps({ l: Object, disabled: Boolean });
const emit = defineEmits(['change']);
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
    <legend>باندینگ چند IP · TCP</legend>
    <select :value="l.bond_mode || ''" @change="l.bond_mode = $event.target.value; sync()" aria-label="حالت باندینگ">
      <option value="">خاموش</option>
      <option value="balance">توزیع اتصال‌ها · Balance</option>
      <option value="stripe">تجمیع یک اتصال · Stripe</option>
    </select>
    <template v-if="l.bond_mode">
      <p class="hint">۲ تا ۸ جفت IPv4 به ترتیب یکسان روی دو سمت. برای سمت تک‌آی‌پی همان آدرس را تکرار کنید. فقط یک مقصد تعریف کنید. پورت از مقصد و آدرس‌ها از جدول زیر خوانده می‌شوند. آدرس مبدأ باید روی سرور برقرارکنندهٔ اتصال تنظیم شده باشد. شنونده باید روی همهٔ آدرس‌های مقصد در دسترس باشد.</p>
      <p class="hint warn" v-if="l.bond_mode==='stripe'">آزمایشی · مسیر کند می‌تواند سرعت کل را کاهش دهد. قطع یک مسیر ممکن است اتصال جاری را قطع کند.</p>
      <div v-for="(p,i) in l.bond_paths" :key="i" class="pair">
        <label>ایران {{i+1}}<input required dir="ltr" v-model.trim="p.iran" placeholder="192.0.2.1" @change="sync"></label>
        <label>خارج {{i+1}}<input required dir="ltr" v-model.trim="p.abroad" placeholder="198.51.100.1" @change="sync"></label>
        <button class="btn small" type="button" :disabled="l.bond_paths.length<=2" @click="l.bond_paths.splice(i,1); sync()">حذف</button>
      </div>
      <button class="btn small" type="button" :disabled="l.bond_paths.length>=8" @click="l.bond_paths.push(blank()); sync()">افزودن مسیر</button>
      <button class="btn small" type="button" :disabled="pairs.length>8 || pairs.length<=l.bond_paths.length || l.bond_paths.some(p=>!p.iran || !p.abroad)" @click="l.bond_paths=pairs; sync()">ساخت همهٔ ترکیب‌ها ({{pairs.length}})</button>
      <p class="hint">Mux v2 · برای سنجش مسیرها به «مقایسهٔ واقعی تونل‌ها» بروید. ICMP پشتیبانی نمی‌شود.</p>
    </template>
  </fieldset>
</template>

<style scoped>
.bond { min-width:0; border:1px solid currentColor; border-radius:12px; padding:12px; margin-block:12px; }
.pair { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)) auto; align-items:end; gap:6px; margin-block:10px; }
.pair input { width:100%; min-width:0; }
</style>
