<script setup>
import { computed } from 'vue';
const props = defineProps({ row: Object });
const data = computed(() => props.row.history || []);
const peak = computed(() => Math.max(1,...data.value.flatMap(p=>[p.rtt,p.variation])));
const points = key => data.value.map((p,i)=>[i*280/Math.max(1,data.value.length-1),64-60*p[key]/peak.value].join(',')).join(' ');
const stamp = p => new Date(p.at*1000).toLocaleTimeString();
</script>
<template>
  <div class="history">
    <template v-if="data.length>1">
      <small>{{ $t('نمونه‌های اخیر') }} · {{data.length}} · {{peak.toFixed(1)}} ms</small>
      <svg viewBox="0 0 280 68" role="img" :aria-label="$t('پینگ و تغییرات تخمینی آن')">
        <path d="M0 4H280 M0 34H280 M0 64H280" stroke="currentColor" opacity=".15" />
        <polyline :points="points('rtt')" stroke="#16b8a0" />
        <polyline :points="points('variation')" stroke="#ed9827" />
        <circle v-for="(p,i) in data" :key="i" :cx="i*280/(data.length-1)" :cy="64-60*p.rtt/peak" r="3" fill="transparent">
          <title>{{stamp(p)}} · RTT {{p.rtt.toFixed(1)}} ms · RTT VAR {{p.variation.toFixed(1)}} ms</title>
        </circle>
      </svg>
      <small dir="ltr">{{stamp(data[0])}} · <b>RTT</b> / <strong>RTT VAR</strong> · {{stamp(data.at(-1))}}</small>
    </template>
    <div v-if="row.quic_sent">QUIC · {{ $t('بسته‌های گم‌شده از کل ارسال') }} {{row.quic_lost || 0}} / {{row.quic_sent}}</div>
    <div v-if="row.tcp_retrans">TCP · {{ $t('ارسال مجدد') }} {{row.tcp_retrans}}</div>
  </div>
</template>
<style scoped>
.history{font-variant-numeric:tabular-nums;margin:6px 0}
svg{display:block;width:100%;overflow:visible;margin:6px 0}
polyline{stroke-width:2;fill:none;stroke-linejoin:round}
b{color:#16b8a0}strong{color:#ed9827}
</style>
