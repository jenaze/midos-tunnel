<script setup>
import { ref, nextTick, computed, onMounted, onBeforeUnmount } from 'vue';
import { useRoute } from 'vue-router';
import { isFa } from '../lib/i18n.js';
import { store } from '../lib/store.js';
import { api } from '../lib/api.js';
import AppIcon from '../components/AppIcon.vue';
import PromoBanner from '../components/PromoBanner.vue';
import LangSwitch from '../components/LangSwitch.vue';
import mark from '../assets/logo-mark.webp';

const groups = [
  ['شبکه', [['dashboard','داشبورد','dash'],['servers','سرورها','cpu'],['tunnels','تانل‌ها','tunnel'],['topology','طراحی شبکه','node']]],
  ['پایش', [['benchmark','مقایسهٔ پروتکل‌ها','gauge'],['usage','مصرف ترافیک','chart'],['doctor','سلامت سیستم','heart']]],
  ['مدیریت', [['audit','گزارش فعالیت‌ها','list'],['settings','تنظیمات','gear']]]
];
const open = ref(false);
const menu = ref();
const toggle = ref();
function closeMenu() {
  open.value = false;
  toggle.value?.focus();
}
function showMenu() {
  open.value = true;
  nextTick(()=>menu.value?.querySelector('a.on,a')?.focus());
}
const route = useRoute();
const active = computed(() => route.meta.nav || '');
const now = ref('');
let timer;
const tick = () => { now.value = new Date().toLocaleTimeString('en-GB'); };

async function logout() {
  try { await api('POST', '/api/logout'); } catch (_) { /* the session may already be gone */ }
  store.session = null;
}

onMounted(() => { tick(); timer = setInterval(tick, 1000); });
onBeforeUnmount(() => clearInterval(timer));
</script>

<template>
  <div class="workspace" @keydown.esc="open && closeMenu()">
    <button v-if="open" class="menu-scrim" :aria-label="$t('بستن')" @click="closeMenu"></button>
    <aside ref="menu" id="workspace-menu" :class="{expanded:open}">
      <div class="brand">
        <img :src="mark" width="36" height="40" alt="" />
        <b dir="ltr">Midos Tunnel</b>
        <button class="btn icon-only mobile-menu" :aria-label="$t('بستن')" @click="closeMenu"><AppIcon name="close"/></button>
      </div>
      <button class="btn primary quick-create" @click="open=false;store.newTunnel=true"><AppIcon name="plus"/>{{ $t('تانل جدید') }}</button>
      <nav :aria-label="$t('منوی اصلی')">
        <section v-for="[heading,items] in groups" :key="heading">
          <h3>{{ $t(heading) }}</h3>
          <router-link v-for="[key,label,icon] in items" :key="key" :to="'/'+key" :class="{on:active===key}" :aria-current="active===key?'page':undefined" @click="open=false">
            <AppIcon :name="icon"/>{{ $t(label) }}
          </router-link>
        </section>
      </nav>
      <a class="docs-link" :href="'https://jenaze.github.io/midos-tunnel/'+(isFa()?'':'?lang=en')" target="_blank" rel="noopener">{{ $t('راهنمای تصویری') }} ↗</a>
    </aside>
    <div class="work-area">
      <div class="shell-top">
        <PromoBanner/>
        <header class="work-head">
          <button ref="toggle" class="btn icon-only mobile-menu" :aria-label="$t('منوی اصلی')" aria-controls="workspace-menu" :aria-expanded="open" @click="showMenu"><AppIcon name="list"/></button>
          <AppIcon name="cpu"/><b dir="ltr">{{ store.session.hostname }}</b><time dir="ltr">{{ now }}</time>
          <LangSwitch/>
          <button class="btn small icon-only" :title="$t('خروج')" @click="logout"><AppIcon name="out"/></button>
        </header>
      </div>
      <main class="main">
        <router-view v-slot="{ Component, route: r }"><component :is="Component" :key="r.fullPath" class="page" /></router-view>
      </main>
    </div>
  </div>
</template>
