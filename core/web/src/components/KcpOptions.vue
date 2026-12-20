<script setup>
defineProps({ item: Object, disabled: Boolean });
const emit = defineEmits(['change']);
</script>
<template>
  <fieldset class="kcp-options" :disabled="disabled">
    <legend>KCP · DNS · ICMP</legend>
    <label><input type="checkbox" v-model="item.kcp_control" @change="emit('change')"> {{ $t('کنترل ازدحام KCP') }}</label>
    <label>MTU <input type="number" dir="ltr" min="576" max="1400" :value="item.kcp_mtu || ''" placeholder="1350"
      @change="item.kcp_mtu = Number($event.target.value) || 0; emit('change')" /></label>
    <small>{{ $t('بازهٔ MTU از ۵۷۶ تا ۱۴۰۰ است. پیش‌فرض ۱۳۵۰ و سقف DNS برابر ۱۱۰۰ است.') }}</small>
  </fieldset>
</template>
<style scoped>
.kcp-options{display:flex;flex-wrap:wrap;gap:12px;align-items:center;border:1px solid #8794ab55;border-radius:12px;padding:12px;min-width:0}
.kcp-options label{display:flex;align-items:center;gap:8px}
.kcp-options input{width:auto}
.kcp-options small{flex-basis:100%}
</style>
