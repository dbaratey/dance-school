<script setup>
import { computed, ref, onMounted, onUnmounted } from "vue";
import {
  ShieldCheck,
  LogOut,
  Search,
  RefreshCw,
  DoorOpen,
  Building2,
  Wallet,
  Banknote,
  ArrowRight,
  ChevronRight,
  Plus,
  X,
  Check,
  SlidersHorizontal,
} from "lucide-vue-next";
import { api, tel, rub } from "./ui";
import AdminAccess from "./AdminAccess.vue";
import Subscription from "./Subscription.vue";
import PlatformDefaults from "./PlatformDefaults.vue";

const defaults = ref(null),
  editingDefaults = ref(false);
const terms = computed(() => {
  const d = defaults.value;
  if (!d) return "";
  const daily = d.mode === "daily";
  const period = daily ? "в день" : "в месяц";
  const base = daily ? d.dailyBase : d.monthlyBase;
  const room = daily ? d.dailyPerRoom : d.monthlyPerRoom;
  return [
    base ? rub(base / 100) + " " + period : "",
    room ? rub(room / 100) + " за зал " + period : "",
    rub(d.perBooking / 100) + " за бронь",
    d.gift ? "Подарок " + rub(d.gift / 100) : "Без подарка",
  ]
    .filter(Boolean)
    .join(" · ");
});
function editDefaults() {
  ++sequence;
  notice.value = "";
  editingDefaults.value = true;
}
function defaultsSaved(value, saved) {
  defaults.value = value;
  if (saved) {
    editingDefaults.value = false;
    notice.value = "Тариф и подарок для новых студий сохранены.";
  }
}
const key = ref(""),
  error = ref(""),
  loading = ref(true),
  busy = ref(false),
  directory = ref(null),
  search = ref("");
const month = ref(""),
  filter = ref(""),
  selected = ref(""),
  dialog = ref(),
  name = ref(""),
  phone = ref(""),
  problem = ref(""),
  notice = ref("");
const current = computed(() =>
  directory.value?.find((b) => b.id === selected.value),
);
const filtered = computed(() => {
  const q = search.value.trim().toLowerCase();
  return (directory.value || []).filter(
    (b) =>
      [b.name, b.address, b.contactPhone, tel(b.contactPhone)]
        .join(" ")
        .toLowerCase()
        .includes(q) &&
      (!filter.value ||
        (filter.value === "due"
          ? b.due > 0
          : filter.value === "paused"
            ? b.suspended
            : !b.suspended)),
  );
});
const stats = computed(() => {
  const list = directory.value || [];
  const sum = (k) => list.reduce((v, b) => v + b[k], 0);
  return [
    [
      "Студии",
      list.length,
      Building2,
      "На паузе · " + list.filter((b) => b.suspended).length,
    ],
    ["Залы", sum("rooms"), DoorOpen, "Брони · " + sum("bookings")],
    [
      "Начислено",
      rub(sum("total") / 100),
      Wallet,
      "Оплачено · " +
        rub(sum("paid") / 100) +
        (sum("giftUsed") ? " · Из подарков " + rub(sum("giftUsed") / 100) : ""),
    ],
    [
      "К оплате",
      rub(sum("due") / 100),
      Banknote,
      "Переплата · " + rub(sum("credit") / 100),
    ],
  ];
});
function clear() {
  defaults.value = null;
  editingDefaults.value = false;
  key.value = "";
  directory.value = null;
  search.value = "";
  month.value = "";
  selected.value = "";
  filter.value = "";
  notice.value = "";
  phone.value = "";
  name.value = "";
  problem.value = "";
}
let sequence = 0;
async function refresh(period = month.value) {
  const version = ++sequence;
  try {
    const { role } = await api("platform/me");
    if (version !== sequence) return;
    if (role !== "platform_admin") {
      clear();
      return;
    }
    const [result, conditions] = await Promise.all([
      api("platform/businesses" + (period ? "?month=" + period : "")),
      api("platform/defaults"),
    ]);
    if (version !== sequence) return;
    defaults.value = conditions;
    month.value = result.month;
    directory.value = result.businesses;
    error.value = "";
  } catch (e) {
    if (version === sequence) {
      if (e.status === 401) clear();
      error.value = e.message;
    }
  } finally {
    if (version === sequence) loading.value = false;
  }
}
async function authenticate(logout) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  ++sequence;
  try {
    if (logout) {
      await api("platform/logout", {});
      clear();
    } else {
      await api("platform/login", { key: key.value });
      await refresh();
    }
  } catch (e) {
    error.value = e.message;
  } finally {
    key.value = "";
    busy.value = false;
  }
}
function check() {
  if (
    !busy.value &&
    !document.hidden &&
    !selected.value &&
    !editingDefaults.value &&
    !dialog.value?.open
  )
    refresh();
}
let timer;
onMounted(() => {
  refresh();
  window.addEventListener("focus", check);
  document.addEventListener("visibilitychange", check);
  timer = setInterval(() => {
    if (directory.value) check();
  }, 60000);
});
onUnmounted(() => {
  window.removeEventListener("focus", check);
  document.removeEventListener("visibilitychange", check);
  clearInterval(timer);
});
function newStudio() {
  name.value = "";
  phone.value = "";
  problem.value = "";
  notice.value = "";
  dialog.value.showModal();
}
async function create() {
  if (busy.value) return;
  busy.value = true;
  problem.value = "";
  try {
    const created = await api("platform/businesses", {
      name: name.value,
      phone: phone.value,
    });
    dialog.value.close();
    notice.value =
      "Студия «" +
      name.value.trim() +
      "» подключена. Администратор сможет войти по указанному номеру.";
    name.value = "";
    phone.value = "";
    filter.value = "";
    search.value = "";
    await refresh("");
    if (directory.value?.some((b) => b.id === created.id))
      selected.value = created.id;
  } catch (e) {
    if (e.status === 401) clear();
    else problem.value = e.message;
  } finally {
    busy.value = false;
  }
}
function show(id) {
  ++sequence;
  selected.value = id;
  notice.value = "";
}
function close() {
  selected.value = "";
  refresh();
}
</script>
<template>
  <main class="control">
    <header v-if="directory" class="spread">
      <div class="brand">
        <i class="logo"><i></i></i>Такт
      </div>
      <div class="row">
        <span class="role"
          ><ShieldCheck :size="17" />Администратор платформы</span
        >
        <a href="/" class="btn studio-link"
          ><Building2 :size="17" />Панель студии</a
        >
        <button
          @click="authenticate(true)"
          :disabled="busy"
          aria-label="Выйти из платформы"
        >
          <LogOut :size="16" /><span>Выйти</span>
        </button>
      </div>
    </header>
    <div v-if="loading" class="center">Загрузка…</div>
    <AdminAccess v-else-if="!directory" platform>
      <form class="stack" @submit.prevent="authenticate(false)">
        <h1>Панель платформы</h1>
        <p class="intro-text">
          Введите ключ администратора платформы, чтобы управлять студиями,
          подписками и платежами.
        </p>
        <label
          >Ключ администратора<input
            type="password"
            v-model="key"
            autocomplete="current-password"
            required
            placeholder="Введите ключ"
        /></label>
        <p class="error" role="alert" v-if="error">{{ error }}</p>
        <button class="primary" :disabled="busy || !key.trim()">
          Войти в панель <ArrowRight :size="17" />
        </button>
      </form>
    </AdminAccess>
    <div v-else class="stack content">
      <div class="spread wrap titlebar">
        <h1>Обзор платформы</h1>
        <div class="row wrap">
          <input
            type="month"
            aria-label="Расчётный месяц"
            :value="month"
            min="2000-01"
            max="9998-12"
            @change="
              $event.target.value
                ? refresh($event.target.value)
                : ($event.target.value = month)
            "
          />
          <button aria-label="Обновить" title="Обновить" @click="refresh()">
            <RefreshCw :size="16" />
          </button>
          <button class="primary" @click="newStudio">
            <Plus :size="16" />Подключить студию
          </button>
        </div>
      </div>
      <p v-if="error" role="alert" class="error">{{ error }}</p>
      <p v-if="notice" role="status" class="row success">
        <Check :size="16" />{{ notice }}
      </p>
      <section class="summary" aria-label="Показатели">
        <article
          v-for="[label, count, icon, detail] in stats"
          :key="label"
          class="panel spread"
        >
          <div class="stack tight">
            <p>{{ label }}</p>
            <strong>{{ count }}</strong>
            <small>{{ detail }}</small>
          </div>
          <div class="building"><component :is="icon" /></div>
        </article>
      </section>
      <section
        class="panel spread wrap defaults"
        aria-label="Условия для новых студий"
      >
        <div class="row">
          <div class="building"><SlidersHorizontal :size="19" /></div>
          <div class="stack tight">
            <h2>Тариф по умолчанию</h2>
            <p>{{ terms }}</p>
          </div>
        </div>
        <button @click="editDefaults">Изменить тариф и подарок</button>
      </section>
      <PlatformDefaults
        v-if="editingDefaults"
        :value="defaults"
        @saved="defaultsSaved"
        @close="editingDefaults = false"
        @expired="clear"
      />
      <section class="panel registry">
        <div class="spread wrap registry-heading">
          <h2>Реестр студий</h2>
          <div class="row wrap filters">
            <label class="search"
              ><Search :size="17" /><input
                type="search"
                v-model="search"
                aria-label="Поиск студии"
                placeholder="Название, адрес или телефон"
            /></label>
            <select aria-label="Фильтр студий" v-model="filter">
              <option value="">Все студии</option>
              <option value="active">Подключены</option>
              <option value="paused">На паузе</option>
              <option value="due">Есть остаток</option>
            </select>
          </div>
        </div>
        <div v-if="!filtered.length" class="none">
          {{
            search || filter
              ? "Студий по этому запросу нет"
              : "За выбранный месяц студий нет"
          }}
        </div>
        <template v-else>
          <div class="record labels">
            <span>Студия</span><span>Подключение</span><span>Залы</span
            ><span>Брони</span><span>Начислено</span><span>Оплачено</span
            ><span>Остаток</span><span />
          </div>
          <button
            class="record entry"
            v-for="b in filtered"
            :key="b.id"
            @click="show(b.id)"
            :aria-label="'Управление · ' + b.name"
          >
            <span class="studio stack tight"
              ><strong>{{ b.name }}</strong
              ><small v-if="b.effective">{{
                b.rates.mode === "daily" ? "Подневный тариф" : "Месячный тариф"
              }}</small
              ><small v-if="b.giftLeft"
                >Подарок · {{ rub(b.giftLeft / 100) }}</small
              ><small v-if="b.address || b.contactPhone">{{
                b.address || tel(b.contactPhone)
              }}</small
              ><small v-if="b.bankAccount"
                >Счёт •••• {{ b.bankAccount.account.slice(-4) }}</small
              ></span
            >
            <span class="status" :class="{ paused: b.suspended }">{{
              b.suspended ? "На паузе" : "Подключено"
            }}</span>
            <span><small>Залы</small>{{ b.rooms }}</span>
            <span><small>Брони</small>{{ b.bookings }}</span>
            <span><small>Начислено</small>{{ rub(b.total / 100) }}</span>
            <span><small>Оплачено</small>{{ rub(b.paid / 100) }}</span>
            <span :class="{ due: b.due }"
              ><small>Остаток</small>{{ rub(b.due / 100) }}</span
            >
            <ChevronRight :size="17" />
          </button>
        </template>
      </section>
      <small
        >Нажмите на студию для настройки тарифа и реквизитов, учёта платежей и
        управления подключением. Начисления пересчитываются по мере изменения
        расписания.</small
      >
      <dialog
        ref="dialog"
        aria-labelledby="create-title"
        @cancel="busy && $event.preventDefault()"
      >
        <form class="stack" @submit.prevent="create">
          <div class="spread">
            <h2 id="create-title">Подключить студию</h2>
            <button
              class="icon"
              type="button"
              aria-label="Закрыть"
              :disabled="busy"
              @click="dialog.close()"
            >
              <X />
            </button>
          </div>
          <label
            >Название студии<input
              required
              maxlength="80"
              v-model="name"
              placeholder="Название бизнеса"
          /></label>
          <label
            >Телефон администратора бизнеса<input
              required
              type="tel"
              maxlength="32"
              v-model="phone"
              placeholder="+7 999 123-45-67"
          /></label>
          <p>
            Владелец этого номера получит доступ к управлению новой студией.
            Номер не публикуется.
          </p>
          <div class="stack tight inset">
            <strong>Тариф по умолчанию</strong>
            <p>{{ terms }}</p>
          </div>
          <p v-if="problem" role="alert" class="error">{{ problem }}</p>
          <button
            class="primary"
            :disabled="busy || !name.trim() || !phone.trim()"
          >
            Создать и назначить администратора
          </button>
        </form>
      </dialog>
      <Subscription
        v-if="current"
        :studio="current"
        :month="month"
        @close="close"
        @saved="directory = $event"
        @expired="clear"
      />
    </div>
  </main>
</template>
<style scoped>
.control {
  max-width: 1260px;
  margin: auto;
  height: auto;
  min-height: 100dvh;
  gap: 38px;
  padding-bottom: 50px;
}
header {
  padding-bottom: 22px;
  border-bottom: 1px solid var(--line);
}
.role {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 13px;
  font-weight: 560;
  color: #5743bc;
  margin-right: 12px;
}
.center {
  min-height: 66dvh;
}
.summary .building {
  width: 42px;
  height: 42px;
  border-radius: 12px;
}
.summary {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 16px;
}
.summary strong {
  font-size: 25px;
  letter-spacing: -0.6px;
  overflow-wrap: anywhere;
}
.summary p {
  color: #62687d;
  font-size: 13px;
}
.summary small {
  color: #646b81;
  line-height: 1.4;
  overflow-wrap: anywhere;
}
.filters {
  width: min(475px, 100%);
}
.filters .search {
  flex: 1 1 245px;
}
.filters select {
  flex: 1 1 135px;
}
.content {
  gap: 24px;
}
.defaults {
  gap: 16px;
  padding: 18px 24px;
}
.defaults .building {
  flex: none;
  width: 40px;
  height: 40px;
  border-radius: 12px;
}
.defaults h2 {
  font-size: 17px;
  padding: 0;
}
.defaults p {
  color: #60687c;
  font-size: 13px;
}
.defaults .row {
  gap: 14px;
}
.defaults button {
  color: #5743bc;
}
.registry {
  padding: 0;
  overflow: hidden;
}
.registry-heading {
  padding: 20px 24px;
}
.registry h2 {
  font-size: 19px;
}
.search {
  width: min(310px, 100%);
  position: relative;
}
.search svg {
  position: absolute;
  top: 11px;
  left: 12px;
  color: #71798c;
}
.search input {
  padding-left: 36px;
  font-size: 13px;
}
.record {
  display: grid;
  width: 100%;
  text-align: left;
  align-items: center;
  grid-template-columns:
    minmax(0, 2fr) 120px 55px 58px repeat(3, minmax(92px, 1fr))
    18px;
  gap: 12px;
  border: 0;
  border-top: 1px solid var(--line);
  border-radius: 0;
  padding: 19px 24px;
  font-size: 14px;
  box-shadow: none;
}
.entry > span:not(.studio) small {
  display: none;
}
.record > span {
  overflow-wrap: anywhere;
}
.record:focus-visible {
  outline-offset: -3px;
}
.record svg {
  color: #7d8499;
}
.studio small {
  color: #686e82;
  font-weight: 450;
}
.labels,
.none {
  color: #6b7287;
}
.labels {
  background: #fafbfe;
  font-size: 12px;
  font-weight: 570;
  padding-block: 12px;
}
.none {
  text-align: center;
  padding: 44px 12px;
}
.status {
  background: #e8f7ef;
  color: #16704f;
  font-size: 12px;
  justify-self: start;
  padding: 5px 9px;
  border-radius: 7px;
}
.paused,
.due {
  color: #a05b0d;
}
.paused {
  background: #fff3dd;
}
.success {
  color: #147258;
}
dialog {
  border: 0;
  border-radius: 20px;
  max-width: min(94vw, 440px);
  width: 100%;
  padding: 25px;
  color: var(--ink);
}
dialog::backdrop {
  background: #12183360;
}
@media (max-width: 1020px) {
  .record {
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: 14px;
  }
  .studio {
    grid-column: span 3;
  }
  .record .status {
    grid-column: span 2;
    justify-self: end;
  }
  .entry > span:not(.studio) small {
    display: block;
  }
  .labels,
  .record svg,
  .summary .building {
    display: none;
  }
}
@media (max-width: 650px) {
  .defaults {
    padding: 16px;
  }
  .defaults button {
    width: 100%;
  }
  .control {
    gap: 26px;
  }
  .role {
    display: none;
  }
  header button span {
    display: none;
  }
  .brand {
    font-size: 23px;
    gap: 8px;
  }
  .summary {
    gap: 9px;
    grid-template-columns: 1fr 1fr;
  }
  .summary .panel {
    padding: 12px;
  }
  .summary strong {
    font-size: 20px;
  }
  .registry-heading,
  .record {
    padding: 16px;
  }
  .search,
  .filters {
    width: 100%;
  }
  .titlebar .row {
    width: 100%;
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
  }
  .titlebar .primary {
    grid-column: span 2;
  }
  .titlebar input {
    max-width: 100%;
    min-width: 0;
    width: 100%;
  }
  .content {
    gap: 16px;
  }
  header .row {
    gap: 5px;
  }
  header button,
  .studio-link {
    padding: 0 8px;
  }
  .studio-link {
    font-size: 12px;
    gap: 5px;
  }
  .record {
    grid-template-columns: repeat(6, minmax(0, 1fr));
    gap: 12px 6px;
  }
  .record .status {
    grid-column: span 3;
  }
  .entry > span:nth-child(3),
  .entry > span:nth-child(4) {
    grid-column: span 3;
  }
  .entry > span:nth-child(n + 5) {
    grid-column: span 2;
  }
}
</style>
