<script setup>
import { ref, computed, nextTick } from 'vue';
import { useRouter } from 'vue-router';
import GlassWindow from '../components/GlassWindow.vue';
import TunnelForm from '../components/TunnelForm.vue';
import MultiForm from '../components/MultiForm.vue';
import AppIcon from '../components/AppIcon.vue';
import { isFa } from '../lib/i18n.js';
import { store } from '../lib/store.js';


const emit = defineEmits(['close']);
const router = useRouter();
const managed = ref(store.newTunnelKind !== 'kernel');
const mode = ref(store.newTunnelKind === 'kernel' ? 'kernel' : 'normal');
const step = ref(0), child = ref(), body = ref(), error = ref(''), running = ref(false);
const steps = ['روش اتصال','پیکربندی','بازبینی'];
const modes = [
  ['normal','مستقیم','ایران اتصال را شروع می‌کند. پورت حامل روی سرور خارج باز می‌شود.','tunnel'],
  ['reverse','معکوس','خارج اتصال را شروع می‌کند. پورت حامل روی ایران باز می‌شود.','redo'],
  ['kernel','کرنلی','اتصال در سطح سیستم‌عامل با ESP یا GRE و بدون فالبک نرم‌افزاری.','shield']
];
const scopes = [
  [true,'بین سرورهای ثبت‌شده','یک ایران و یک یا چند مقصد خارج را از فهرست انتخاب کنید.','node'],
  [false,'روی میزبان پنل','خود این دستگاه یکی از دو سر تانل است.','cpu']
];
const title = computed(()=>modes.find(m=>m[0]===mode.value)[1]);
const busy = computed(()=>running.value || child.value?.busy);
function done(name, kind) {
  emit('close');
  router.push(kind === 'kernel' ? '/kernel' : kind === 'multi' ? '/tunnels' : '/tunnel/' + encodeURIComponent(name));
}
async function go(n) {
  error.value = '';
  step.value = n;
  await nextTick();
  body.value?.scrollTo(0,0);
  body.value?.focus({preventScroll:true});
}
async function advance() {
  if (busy.value) return;
  if (child.value?.finished) return done('', 'multi');
  if (step.value === 0) return go(1);
  if (step.value === 1) {
    const bad = body.value.querySelector('input:invalid,select:invalid,textarea:invalid');
    if (bad) {
      for (let el=bad.parentElement; el; el=el.parentElement) if (el.tagName==='DETAILS') el.open=true;
      bad.reportValidity();
      return;
    }
    error.value = child.value.check();
    if (!error.value) await go(2);
    return;
  }
  running.value = true;
  try {
    const pending = child.value.submit();
    await nextTick();
    if (body.value) body.value.querySelector('.mjobs,.kout')?.scrollIntoView({block:'start'});
    await pending;
  } finally {
    running.value = false;
    if (body.value) {
      await go(1);
      body.value?.querySelector('.mjobs,.kout')?.scrollIntoView({block:'start'});
    }
  }
}
</script>

<template>
  <GlassWindow :title="$t('تانل جدید')" icon="tunnel" :width="1000" :closable="!busy" @close="emit('close')">
    <div class="builder">
      <ol class="progress-track">
        <li v-for="(label,i) in steps" :key="label" :aria-current="step===i?'step':undefined" :class="{reached:i<=step}">
          <b>{{ i < step ? '✓' : i+1 }}</b>{{ $t(label) }}
        </li>
      </ol>
      <div v-if="step" class="route-strip"><AppIcon :name="managed?'node':'cpu'"/> {{ $t(scopes[managed?0:1][1]) }} · {{ $t(title) }}</div>
      <div ref="body" class="builder-scroll" tabindex="-1" @input="error=''">
        <section v-if="step===0" class="choices">
          <h3>{{ $t('تانل کجا ساخته شود؟') }}</h3>
          <div class="choice-grid">
            <button type="button" v-for="[value,label,hint,icon] in scopes" :key="label" :aria-pressed="managed===value" @click="managed=value">
              <AppIcon :name="icon"/><strong>{{ $t(label) }}</strong><small>{{ $t(hint) }}</small>
              <b v-if="!value" dir="ltr">{{ store.session.hostname }}</b>
            </button>
          </div>
          <h3>{{ $t('نوع اتصال') }}</h3>
          <div class="choice-grid methods">
            <button type="button" v-for="[value,label,hint,icon] in modes" :key="value" :aria-pressed="mode===value" @click="mode=value">
              <AppIcon :name="icon"/><strong>{{ $t(label) }}</strong><small>{{ $t(hint) }}</small>
            </button>
          </div>
        </section>
        <div v-show="step===1 || running" :class="{'job-state':running || child?.finished}">
          <KeepAlive>
            <component v-if="step" :is="managed ? MultiForm : TunnelForm" :key="managed ? 'managed' : mode==='kernel'?'kernel':'local'"
              ref="child" :direction="mode" @review="advance" @cancel="emit('close')" @done="done" />
          </KeepAlive>
        </div>
        <section v-if="step===2 && !running" class="review">
          <h3>{{ $t('قبل از ساخت بررسی کنید') }}</h3>
          <p>{{ $t(managed ? 'تنظیمات روی سرورهای انتخاب‌شده اعمال می‌شوند.' : mode==='kernel' ? 'میزبان پنل و همتاهای SSH تغییر می‌کنند.' : 'پس از ساخت، سمت مقابل را از جزئیات تانل راه‌اندازی کنید.') }}</p>
          <dl><template v-for="([label,value],i) in child?.review" :key="i"><dt>{{ label }}</dt><dd dir="auto">{{ value || '—' }}</dd></template></dl>
        </section>
      </div>
      <div v-if="error" role="alert" class="builder-error">{{ error }}</div>
    </div>
    <template #foot>
      <button class="btn primary builder-next" :disabled="busy" @click="advance"><span v-if="busy" class="spin"></span>
        {{ $t(busy?'در حال ساخت…':child?.finished?'مشاهدهٔ تانل‌ها':step===0?'ادامه':step===1?'بازبینی':'تأیید و ساخت') }}
      </button>
      <button class="btn builder-back" :disabled="busy" @click="step && !child?.finished ? go(step-1) : emit('close')">{{ $t(step && !child?.finished?'بازگشت':'بستن') }}</button>
      <a :href="'https://jenaze.github.io/midos-tunnel/'+(isFa()?'':'?lang=en')+'#'+(managed?'multi':mode==='normal'?'start':mode)" target="_blank" rel="noopener">{{ $t('راهنما') }} ↗</a>
    </template>
  </GlassWindow>
</template>
