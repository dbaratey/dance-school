<script setup>
import { Building2, ShieldCheck, UserRound, ArrowRight } from "lucide-vue-next";

defineProps({ platform: Boolean });
</script>

<template>
  <div class="access">
    <div class="brand">
      <i class="logo"><i></i></i>Такт
    </div>
    <div class="panel access-panel">
      <nav aria-label="Выбор панели">
        <a href="/" :aria-current="!platform ? 'page' : undefined">
          <Building2 />
          <span>Студия<small>По телефону</small></span>
        </a>
        <a href="/platform" :aria-current="platform ? 'page' : undefined">
          <ShieldCheck />
          <span>Платформа<small>По ключу</small></span>
        </a>
      </nav>
      <slot />
    </div>
    <a class="link bookings" href="/mine">
      <UserRound :size="17" /> Мои брони <ArrowRight :size="15" />
    </a>
  </div>
</template>

<style scoped>
.access {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 25px;
  min-height: calc(100dvh - 100px);
}
.access-panel {
  width: min(460px, 100%);
  padding: 32px;
  box-shadow: 0 10px 38px #3025650a;
  border-radius: 20px;
}
nav {
  flex-direction: row;
  gap: 9px;
  margin-bottom: 26px;
}
nav a {
  flex: 1;
  gap: 10px;
  min-height: 68px;
  padding: 8px 14px;
  border-radius: 12px;
  border: 1px solid var(--line);
  font-size: 15px;
  font-weight: 650;
  color: #484f64;
}
nav small {
  margin-top: 2px;
  color: #676f84;
  font-weight: 480;
}
nav a[aria-current] {
  border-color: var(--purple);
  background: #f3f1ff;
  color: #543cce;
}
nav a[aria-current] :is(svg, small) {
  color: inherit;
}
.access-panel :deep(h1) {
  font-size: 25px;
  letter-spacing: -0.8px;
}
.access-panel :deep(.intro-text) {
  margin-top: -9px;
  color: #60687c;
}
.access-panel :deep(input),
.access-panel :deep(button.primary) {
  min-height: 46px;
}
.bookings {
  min-height: 36px;
  color: #575f75;
}
.bookings:hover {
  color: var(--purple);
}
@media (max-width: 500px) {
  .access {
    min-height: calc(100dvh - 76px);
    gap: 17px;
  }
  .access-panel {
    padding: 20px;
  }
  nav a {
    flex-direction: column;
    text-align: center;
    justify-content: center;
    gap: 5px;
    font-size: 14px;
    padding: 12px 4px;
  }
  nav {
    margin-bottom: 20px;
  }
  .access-panel :deep(h1) {
    font-size: 22px;
  }
  .access-panel :deep(input) {
    font-size: 16px;
  }
}
</style>
