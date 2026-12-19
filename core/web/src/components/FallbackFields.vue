<script setup>
import { TRANSPORTS } from '../lib/constants.js';
import { nodeName } from '../lib/fleet.js';
import FormField from './FormField.vue';
const props = defineProps({ item: Object, nodes: Array, disabled: Boolean, offset: {type:Number,default:0} });
const emit = defineEmits(['change']);
const options = Object.entries(TRANSPORTS).filter(([k]) => !['ssh','icmp'].includes(k));
function toggle(e) {
  props.item.fallback = e.target.checked ? {node:'', transport:'quic', port:24444 + props.offset} : undefined;
  emit('change');
}
</script>
<template>
  <fieldset class="fb" :disabled="disabled">
    <label><input class="fb-toggle" type="checkbox" :checked="!!item.fallback" @change="toggle" /> {{ $t('فالبک خودکار') }}</label>
    <template v-if="item.fallback">
      <FormField :label="$t('مقصد پشتیبان')">
        <select v-model="item.fallback.node" @change="emit('change')">
          <option value="">{{ $t('همان سرور خارج') }}</option>
          <option v-for="n in nodes" :key="n.id" :value="n.id">{{ nodeName(n) }} · {{ n.ip }}</option>
        </select>
      </FormField>
      <FormField :label="$t('پروتکل پشتیبان')">
        <select v-model="item.fallback.transport" @change="emit('change')">
          <option v-for="[key,v] in options" :key="key" :value="key">{{ v.name }}</option>
        </select>
      </FormField>
      <FormField :label="$t('پورت پشتیبان')">
        <input class="fb-port" type="number" dir="ltr" min="1" max="65535" required :value="item.fallback.port" @input="item.fallback.port = Number($event.target.value); emit('change')" />
      </FormField>
      <FormField :label="$t('آستانهٔ پینگ مسیر اصلی (ms)')" :hint="$t('صفر یعنی فقط هنگام قطع. پس از سه نمونهٔ نامطلوب، اگر پشتیبان حداقل ۲۰٪ سریع‌تر باشد اتصال‌های جدید به آن می‌روند.')">
        <input type="number" dir="ltr" min="0" max="60000" :value="item.fallback.rtt_ms || 0" @input="item.fallback.rtt_ms=Number($event.target.value); emit('change')" />
      </FormField>
      <p class="hint">{{ $t('در صورت قطع حامل‌های اصلی، اتصال‌های جدید به مسیر آمادهٔ پشتیبان می‌روند. پس از بازیابی، مسیر اصلی اولویت دارد. سرویس و پورت مقصد باید در هر دو سرور یکسان باشند.') }}</p>
    </template>
  </fieldset>
</template>
<style scoped>
.fb{min-width:0;margin:12px 0;padding:12px;border:1px solid #679fad66;border-radius:12px}
.fb label{display:flex;align-items:center;gap:8px;font-weight:600}
.fb .fb-toggle{width:17px;height:17px;accent-color:#13b7a0}
</style>
