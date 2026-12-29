<script setup>
import { computed, ref, onMounted, watch, nextTick } from "vue";
import {
  Building2,
  ShieldCheck,
  Wallet,
  Settings,
  ChevronsUpDown,
  CalendarDays,
  CalendarRange,
  DoorOpen,
  Tags,
  Blocks,
  Link2,
  Plus,
  ChevronLeft,
  ChevronRight,
  ChevronDown,
  SlidersHorizontal,
  ArrowUpRight,
  UserRound,
  LogOut,
  Menu,
  X,
  Copy,
  Check,
  ArrowRight,
  PenLine,
  PanelLeft,
  RefreshCw,
  CircleAlert,
} from "lucide-vue-next";
import { useCalendarUpdates } from "./live";
import BusinessSubscription from "./BusinessSubscription.vue";
import BusinessSettings from "./BusinessSettings.vue";
import StudioContacts from "./StudioContacts.vue";
import Schedule from "./Schedule.vue";
import RoomForm from "./RoomForm.vue";
import Reservation from "./Reservation.vue";
import AdminAccess from "./AdminAccess.vue";
import Auth from "./Auth.vue";
import Integration from "./Integration.vue";
import {
  icons,
  api,
  base,
  calendar,
  clock,
  days,
  pretty,
  plus,
  dow,
  today,
  tel,
  sync,
  free,
  intervals,
  rub,
  demoPhone,
  future,
} from "./ui";
const nav = [
  ["calendar", "Календарь", CalendarDays],
  ["list", "Бронирования", CalendarRange],
  ["rooms", "Залы", DoorOpen],
  ["rates", "Тарифы", Tags],
  ["integration", "Интеграции", Blocks],
  ["settings", "Настройки бизнеса", Settings],
  ["subscription", "Подписка", Wallet],
];
const publicID = location.pathname.match(/^\/b\/([A-Za-z0-9]+)\/?$/)?.[1];
const pub = !!publicID;
const mine = location.pathname === "/mine";
const admin = !pub && !mine;
const page = ref(
  nav.some((n) => n[0] === location.hash.slice(1))
    ? location.hash.slice(1)
    : "calendar",
);
const me = ref({ businesses: [] }),
  biz = ref(publicID || ""),
  data = ref(),
  personal = ref([]),
  ready = ref(false);
const integrations = ref();
const revision = ref(0);
const connected = useCalendarUpdates(
  () => ready.value && biz.value,
  () => {
    revision.value++;
    return load();
  },
);
const online = computed(() => connected.value && !failure.value);
const modal = ref(""),
  auth = ref(false),
  selected = ref(),
  drawer = ref(false),
  collapsed = ref(false),
  failure = ref(""),
  message = ref(""),
  formError = ref(""),
  company = ref(""),
  busy = ref(false);
const date = ref(today()),
  mode = ref("day"),
  filter = ref(""),
  picker = ref(),
  search = ref(""),
  duration = ref(60);
const week = computed(
  () => page.value === "calendar" && mode.value === "week" && admin,
);
const from = computed(() =>
  week.value ? plus(date.value, -dow(date.value)) : date.value,
);
const rooms = computed(() => data.value?.rooms || []);
const visible = computed(() =>
  filter.value
    ? rooms.value.filter((r) => r.id === filter.value)
    : week.value
      ? rooms.value.slice(0, 1)
      : rooms.value,
);
const events = computed(
  () =>
    data.value?.bookings.filter(
      (b) =>
        (!filter.value || b.room === filter.value) &&
        (!search.value ||
          (b.name + " " + b.phone)
            .toLowerCase()
            .includes(search.value.toLowerCase())),
    ) || [],
);
const hasStudio = computed(() => !!me.value.businesses?.length);
const demo = computed(() => me.value.phone === demoPhone);
const shareLink = computed(() => location.origin + "/b/" + biz.value);
const title = computed(() => nav.find((n) => n[0] === page.value)[1]);
const daily = computed(() => ["calendar", "list"].includes(page.value));
const label = computed(() =>
  week.value
    ? pretty(from.value) + " – " + pretty(plus(from.value, 6))
    : pretty(date.value, { weekday: "long", day: "numeric", month: "long" }),
);
const url = computed(() => base(biz.value) + "/bookings");
const current = computed(() =>
  rooms.value.find((r) => r.id === selected.value?.room),
);
const publicSlots = computed(() =>
  visible.value.map((r) => ({
    r,
    times: intervals.filter((t) =>
      free(r, date.value, t, t + duration.value, data.value.bookings),
    ),
  })),
);
let toastTimer,
  loadID = 0;
const undoMove = ref(null),
  savingMove = ref(false),
  warning = ref(false);
function notify(s, undo = null, isWarning = false) {
  message.value = s;
  undoMove.value = undo;
  warning.value = isWarning;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(
    () => {
      message.value = "";
      undoMove.value = null;
    },
    undo ? 8000 : 3500,
  );
}
function blocked(reason) {
  notify(reason, null, true);
}
async function changeBooking(b, slot, reverting = false) {
  if (savingMove.value || b.business !== biz.value) return;
  savingMove.value = true;
  message.value = "";
  undoMove.value = null;
  const path = base(b.business);
  try {
    const { amount } = await api(path + "/quote", slot);
    if (b.business !== biz.value) return;
    if (reverting && amount !== b.amount)
      throw new Error(
        "Тариф изменился. Верните бронь через карточку и проверьте цену",
      );
    await api(
      path + "/bookings/" + b.id,
      {
        ...slot,
        version: b.version,
        expectedAmount: amount,
      },
      "PATCH",
    );
    if (biz.value !== b.business) return;
    const resized = b.end - b.start !== slot.end - slot.start;
    const label = reverting
      ? "Изменение отменено"
      : resized
        ? "Длительность изменена"
        : "Бронь перенесена";
    const price =
      !reverting && amount !== b.amount
        ? rub(b.amount / 100) + " → " + rub(amount / 100)
        : rub(amount / 100);
    notify(
      label + " · " + price,
      reverting || !future(b.date, b.start) ? null : b,
    );
  } catch (e) {
    blocked(e.message);
  } finally {
    await load();
    savingMove.value = false;
  }
}
function revertBooking() {
  const b = undoMove.value;
  const { room, date, start, end } = b;
  changeBooking(
    { ...b, version: b.version + 1 },
    { room, date, start, end },
    true,
  );
}
function show(type, b = null) {
  selected.value = b;
  modal.value = type;
  formError.value = "";
  drawer.value = false;
}
function close() {
  if (auth.value) auth.value = false;
  else if (modal.value) modal.value = "";
  else drawer.value = false;
}
const schedule = ref();
async function goToday() {
  date.value = today();
  await nextTick();
  schedule.value?.centerToday();
}
function shift(n) {
  date.value = plus(date.value, n * (week.value ? 7 : 1));
}
function navigate(p) {
  page.value = p;
  location.hash = p;
  drawer.value = false;
  search.value = "";
  filter.value = "";
  mode.value = "day";
}
function choose(id) {
  biz.value = id;
  localStorage.setItem("takt_business", id);
  filter.value = "";
  data.value = null;
  modal.value = "";
  navigate("calendar");
  load();
}
async function init() {
  try {
    me.value = await api("me");
    if (admin && !me.value.phone && me.value.demo && !localStorage.takt_seen) {
      await api("login", { phone: demoPhone, code: "0000" });
      me.value = await api("me");
    }
    if (me.value.phone) localStorage.takt_seen = "yes";
    sync(me.value.now);
    if (admin && !hasStudio.value) {
      biz.value = "";
      data.value = null;
    }
    if (admin && hasStudio.value) {
      biz.value =
        me.value.businesses.find((b) => b.id === localStorage.takt_business)
          ?.id || me.value.businesses[0].id;
    }
    await load();
  } catch (e) {
    failure.value = e.message;
  } finally {
    ready.value = true;
  }
}
async function load() {
  const seq = ++loadID;
  try {
    if (mine && me.value.phone) {
      personal.value = await api("mine");
    }
    if (!mine && biz.value) {
      const result = await calendar(
        biz.value,
        from.value,
        week.value,
        pub,
        duration.value,
      );
      if (seq !== loadID) return;
      if (admin && !result.admin) {
        location.reload();
        return;
      }
      if (admin && !busy.value && ["detail", "cancel"].includes(modal.value)) {
        const updated = result.bookings.find((b) => b.id === selected.value.id);
        if (!updated) {
          close();
          notify("Бронь отменена или перенесена на другую дату");
        } else if (updated.version !== selected.value.version) {
          selected.value = updated;
          modal.value = "detail";
          formError.value = "";
          notify("Данные брони обновлены");
        } else {
          selected.value = updated;
        }
      }
      if (admin) {
        const company = me.value.businesses.find((b) => b.id === result.id);
        if (company) company.name = result.name;
      }
      data.value = result;
      if (!rooms.value.some((r) => r.id === filter.value)) filter.value = "";
    }
    failure.value = "";
  } catch (e) {
    if (seq === loadID) failure.value = e.message;
  }
}
watch(today, (current, previous) => {
  if (date.value === previous || (pub && date.value < current))
    date.value = current;
});
watch([from, week, duration], () => {
  if (ready.value) load();
});
onMounted(() => {
  init();
  window.addEventListener("keydown", (e) => {
    if (e.key === "Escape") close();
  });
  window.addEventListener("hashchange", () => {
    if (nav.some((n) => n[0] === location.hash.slice(1)))
      page.value = location.hash.slice(1);
  });
  window.addEventListener("focus", async () => {
    if (!ready.value) return;
    const v = await api("me").catch(() => null);
    if (v && v.phone !== me.value.phone) {
      location.reload();
      return;
    }
    if (v) {
      sync(v.now);
      if (admin && !biz.value && v.businesses?.length) {
        await init();
        return;
      }
      me.value = v;
    }
    if (!modal.value) load();
  });
});
async function signOut() {
  await api("logout", {});
  localStorage.takt_seen = "yes";
  location.reload();
}
async function signed() {
  auth.value = false;
  await init();
}
async function attempt(fn) {
  if (busy.value) return;
  busy.value = true;
  formError.value = "";
  try {
    await fn();
  } catch (e) {
    formError.value = e.message;
  } finally {
    busy.value = false;
  }
}
function create() {
  attempt(async () => {
    const { id } = await api("businesses", { name: company.value });
    company.value = "";
    me.value = await api("me");
    choose(id);
    await nextTick();
    show("room");
  });
}
async function done(msg, slot) {
  modal.value = "";
  notify(msg);
  if (slot) {
    date.value = slot.date;
    if (filter.value || week.value) filter.value = slot.room;
    if (pub) {
      show("success", slot);
    }
  }
  await load();
}
function reserve(slot = {}) {
  const d = slot.date || (date.value < today() ? today() : date.value);
  show("book", {
    date: d,
    room: filter.value || visible.value[0]?.id,
    ...slot,
  });
}
function update(status) {
  const b = selected.value;
  attempt(async () => {
    await api(
      base(b.business) + "/bookings/" + b.id,
      { version: b.version, status },
      "PATCH",
    );
    await done(status === "cancelled" ? "Бронь отменена" : "Статус обновлён");
  });
}
async function copy() {
  try {
    await navigator.clipboard.writeText(shareLink.value);
    notify("Ссылка скопирована");
  } catch {
    show("share");
    formError.value = "Скопируйте ссылку из поля";
  }
}
function ruleDays(mask) {
  return mask === 127
    ? "Ежедневно"
    : mask === 31
      ? "Будни"
      : mask === 96
        ? "Выходные"
        : days.filter((_, i) => mask & (1 << i)).join(", ");
}
function setMode(m) {
  mode.value = m;
  if (m === "week" && !filter.value) filter.value = rooms.value[0].id;
  if (m === "day") filter.value = "";
}
</script>
<template>
  <div class="root" :class="{ collapsed }">
    <template v-if="admin && hasStudio">
      <div v-if="drawer" class="shade mobile" @click="drawer = false"></div>
      <aside :inert="!!modal || auth" :class="{ opened: drawer }">
        <div class="spread brandrow">
          <a class="brand" href="/"
            ><i class="logo"><i></i></i><span>Такт</span></a
          ><button
            class="icon collapse"
            aria-label="Свернуть меню"
            @click="
              collapsed = !collapsed;
              drawer = false;
            "
          >
            <PanelLeft :size="18" />
          </button>
        </div>
        <button
          class="workspace"
          @click="show('workspace')"
          title="Выбрать бизнес"
        >
          <span class="building"><Building2 :size="18" /></span
          ><strong>{{ data?.name || "Бизнес" }}</strong
          ><ChevronsUpDown :size="16" />
        </button>
        <nav>
          <button
            v-for="[p, n, icon] in nav"
            :key="p"
            :title="n"
            :class="{ active: p === page }"
            @click="navigate(p)"
          >
            <component :is="icon" /><span>{{ n }}</span>
          </button>
        </nav>
        <div class="separator"></div>
        <nav>
          <a
            href="/platform"
            title="Панель платформы"
            aria-label="Панель платформы"
          >
            <ShieldCheck /><span>Панель платформы</span>
          </a>
          <a :href="shareLink" target="_blank" title="Страница записи"
            ><ArrowUpRight /><span>Страница записи</span></a
          >
          <a href="/mine" title="Мои брони"
            ><UserRound /><span>Мои брони</span></a
          >
        </nav>
        <div class="bottom">
          <button
            v-if="demo"
            class="demo-link"
            @click="
              auth = true;
              drawer = false;
            "
          >
            Войти со своим номером<ArrowRight :size="14" />
          </button>
          <div
            class="profile"
            @click="show('account')"
            role="button"
            tabindex="0"
            @keyup.enter="show('account')"
          >
            <div class="avatar">{{ demo ? "АМ" : "А" }}</div>
            <div>
              <strong>{{
                demo ? "Анна Миронова" : tel(me.phone)
              }}</strong><small>Администратор студии</small>
            </div>
            <LogOut class="exit" :size="17" @click.stop="show('account')" />
          </div>
        </div>
      </aside>
    </template>
    <main
      :inert="!!modal || auth || drawer"
      :class="{ portal: !admin || !hasStudio }"
    >
      <header v-if="!admin || (me.phone && !hasStudio)" class="portalbar">
        <a class="brand" :href="pub ? shareLink : '/'"
          ><i class="logo"><i></i></i>Такт</a
        >
        <div class="row">
          <a v-if="admin" href="/platform" class="link"
            ><ShieldCheck :size="17" />Панель платформы</a
          >
          <a v-else-if="hasStudio || mine" href="/" class="link"
            >Панель студии</a
          ><a href="/mine" class="btn" v-if="pub">Мои брони</a>
          <button
            v-if="me.phone"
            @click="show('account')"
            class="icon"
            aria-label="Профиль"
          >
            <UserRound />
          </button>
        </div>
      </header>
      <div v-if="failure" class="banner spread">
        {{ failure }}<button @click="init"><RefreshCw />Обновить</button>
      </div>
      <div class="center" v-if="!ready">Загрузка…</div>
      <AdminAccess v-else-if="admin && !me.phone">
        <Auth studio :demo="me.demo" @done="signed" />
      </AdminAccess>
      <div class="center" v-else-if="mine && !me.phone">
        <div class="panel login">
          <Auth @done="signed" />
        </div>
      </div>
      <div v-else-if="mine" class="stack">
        <h1>Мои бронирования</h1>
        <p>{{ tel(me.phone) }} · Все компании</p>
        <div v-if="!personal.length" class="empty panel">
          Здесь появятся бронирования, оформленные на ваш номер.
        </div>
        <div v-for="b in personal" :key="b.id" class="panel spread wrap">
          <div class="stack tight">
            <h3>{{ b.company }} · {{ b.hall }}</h3>
            <p>
              {{
                pretty(b.date, {
                  year: "numeric",
                  month: "long",
                  day: "numeric",
                })
              }}
              · {{ clock(b.start) }} – {{ clock(b.end) }} МСК
            </p>
          </div>
          <strong>{{ rub(b.amount / 100) }}</strong><span>{{
            b.status === "cancelled"
              ? "Отменена"
              : b.status === "paid"
                ? "Оплачена"
                : "Ожидает оплаты"
          }}</span>
          <button
            v-if="b.status !== 'cancelled' && future(b.date, b.start)"
            @click="show('cancel', b)"
          >
            Отменить
          </button>
          <a class="link" :href="'/b/' + b.business"
            >В студию <ArrowUpRight
          /></a>
        </div>
        <a v-if="!hasStudio" href="/" class="link">Создать бизнес</a>
      </div>
      <div class="center" v-else-if="admin && !hasStudio">
        <form class="login panel stack" @submit.prevent="create">
          <h2>Создайте бизнес</h2>
          <p>
            Введите название, которое увидят ваши клиенты. На следующем шаге
            добавьте первый зал.
          </p>
          <label
            >Название<input
              v-model="company"
              required
              maxlength="80"
              placeholder="Название студии"
          /></label>
          <p class="error" v-if="formError">{{ formError }}</p>
          <button class="primary" :disabled="busy">
            Создать бизнес <ArrowRight /></button
          ><a class="link" href="/mine">Мои бронирования</a>
        </form>
      </div>
      <template v-else-if="data">
        <header class="spread top" v-if="admin">
          <div class="row">
            <button
              class="icon mobile"
              @click="drawer = true"
              aria-label="Меню"
            >
              <Menu />
            </button>
            <h1>{{ title }}</h1>
            <span
              v-if="daily"
              class="live"
              :class="{ online }"
              role="status"
              :title="
                online
                  ? 'Календарь обновляется автоматически'
                  : 'Проверяем обновления каждые 5 секунд'
              "
            >
              <span>{{ online ? "В реальном времени" : "Подключение…" }}</span>
            </span>
          </div>
          <div v-if="page === 'integration'" class="row actions">
            <button class="primary" @click="integrations?.edit()">
              <Plus />Добавить вебхук
            </button>
          </div>
          <div v-else-if="page !== 'subscription'" class="row actions">
            <button
              @click="show('share')"
              class="share"
              aria-label="Ссылка для записи"
            >
              <Link2 /><span>Ссылка для записи</span>
            </button>
            <button
              v-if="page !== 'settings' && (page === 'rooms' || !rooms.length)"
              class="primary"
              @click="show('room')"
            >
              <Plus />Добавить зал
            </button>
            <button
              v-else-if="page !== 'settings'"
              :disabled="data.suspended"
              class="primary"
              @click="reserve()"
            >
              <Plus />Новая бронь
            </button>
          </div>
        </header>
        <div v-else class="stack tight intro">
          <div class="row wrap">
            <h1>{{ data.name }}</h1>
            <span class="live" :class="{ online }" role="status">
              <span>{{ online ? "В реальном времени" : "Подключение…" }}</span>
            </span>
          </div>
          <StudioContacts :address="data.address" :phone="data.contactPhone" />
          <p v-if="!data.suspended">
            Выберите зал и время начала аренды. Время московское.<template
              v-if="!me.phone"
            >
              Записаться можно без входа.</template
            >
          </p>
        </div>
        <p v-if="data.suspended" class="pause-banner" role="status">
          Приём новых бронирований временно приостановлен. Уже оформленные брони
          остаются в силе.
        </p>
        <BusinessSubscription
          v-if="admin && page === 'subscription'"
          :key="biz"
          :studio="data"
        />
        <BusinessSettings
          v-else-if="admin && page === 'settings'"
          :key="biz"
          :data="data"
          :link="shareLink"
          @saved="done('Настройки бизнеса сохранены')"
          @refresh="load"
        />
        <div
          v-else-if="!rooms.length && (pub || page !== 'integration')"
          class="panel empty stack"
        >
          <DoorOpen :size="40" />
          <h2>{{ admin ? "Добавьте первый зал" : "Залы пока недоступны" }}</h2>
          <p v-if="admin">
            Укажите стоимость часа и расписание, чтобы открыть запись.
          </p>
          <button v-if="admin" class="primary" @click="show('room')">
            Добавить зал
          </button>
        </div>
        <template v-else>
          <div v-if="daily || pub" class="spread toolbar">
            <div class="row datecontrols">
              <button @click="goToday">Сегодня</button>
              <div class="arrows">
                <button
                  @click="shift(-1)"
                  :disabled="pub && date <= today()"
                  aria-label="Назад"
                >
                  <ChevronLeft /></button
                ><button @click="shift(1)" aria-label="Вперёд">
                  <ChevronRight />
                </button>
              </div>
              <button class="datepick" @click="picker.showPicker?.()">
                <span>{{ label }}</span><ChevronDown :size="16" /><input
                  ref="picker"
                  type="date"
                  aria-label="Дата"
                  :min="pub ? today() : undefined"
                  :value="date"
                  @change="$event.target.value && (date = $event.target.value)"
                />
              </button>
            </div>
            <div class="row options">
              <label v-if="page !== 'integration'" class="filter"
                ><SlidersHorizontal :size="16" /><span>{{
                  filter ? visible[0]?.name : "Все залы"
                }}</span
                ><ChevronDown :size="15" /><select
                  aria-label="Фильтр по залам"
                  v-model="filter"
                >
                  <option v-if="!week" value="">Все залы</option>
                  <option v-for="r in rooms" :key="r.id" :value="r.id">
                    {{ r.name }}
                  </option>
                </select></label
              >
              <div v-if="admin && page === 'calendar'" class="seg">
                <button :class="{ active: !week }" @click="setMode('day')">
                  День</button
                ><button :class="{ active: week }" @click="setMode('week')">
                  Неделя
                </button>
              </div>
              <select v-if="pub" v-model="duration" aria-label="Длительность">
                <option v-for="t in intervals.slice(1)" :key="t" :value="t">
                  {{ t / 60 }} ч
                </option>
              </select>
              <input
                v-if="admin && page === 'list'"
                v-model="search"
                placeholder="Имя или телефон"
              />
            </div>
          </div>
          <div v-if="pub" class="stack">
            <section
              class="panel stack"
              v-for="{ r, times } in publicSlots"
              :key="r.id"
              :class="'tone' + r.color"
            >
              <div class="row">
                <div class="symbol"><component :is="icons[r.color]" /></div>
                <h3>{{ r.name }}</h3>
                <span
                  >{{ r.area }} м² · Базовая ставка {{ rub(r.rate) }}/ч</span
                >
              </div>
              <div class="row wrap">
                <button
                  class="choice"
                  :disabled="data.suspended"
                  v-for="t in times"
                  :aria-label="clock(t)"
                  :key="t"
                  @click="reserve({ room: r.id, start: t, length: duration })"
                >
                  {{ clock(t)
                  }}<small v-if="r.prices?.[t]">{{
                    rub(r.prices[t] / 100)
                  }}</small>
                </button>
                <p v-if="!times.length">
                  Нет свободного времени для выбранной длительности
                </p>
              </div>
            </section>
          </div>
          <Schedule
            ref="schedule"
            v-else-if="page === 'calendar'"
            :rooms="visible"
            :date="from"
            :week="week"
            :suspended="data.suspended"
            :list="events"
            :saving="savingMove"
            @change="changeBooking"
            @blocked="blocked"
            @add="reserve"
            @open="show('detail', $event)"
          />
          <section class="scroll stack" v-else-if="page === 'list'">
            <div v-if="!events.length" class="panel empty">
              Бронирований не найдено
            </div>
            <button
              v-for="b in events"
              :key="b.id"
              class="panel listing"
              @click="show('detail', b)"
            >
              <strong>{{ clock(b.start) }} – {{ clock(b.end) }}</strong
              ><span>{{ b.hall }}</span
              ><span
                >{{ b.name }}<small>{{ tel(b.phone) }}</small></span
              ><span>{{
                b.status === "paid" ? "Оплачено" : "Ожидает оплаты"
              }}</span
              ><strong>{{ rub(b.amount / 100) }}</strong
              ><ChevronRight />
            </button>
          </section>
          <Integration
            v-else-if="page === 'integration'"
            ref="integrations"
            :date="date"
            @date="date = $event"
            :key="biz"
            :data="data"
            @done="done"
          />
          <section v-else class="scroll cards">
            <article
              class="panel stack"
              v-for="r in rooms"
              :class="'tone' + r.color"
              :key="r.id"
            >
              <div class="spread">
                <div class="row">
                  <div class="symbol"><component :is="icons[r.color]" /></div>
                  <h3>{{ r.name }}</h3>
                </div>
                <button
                  class="icon"
                  aria-label="Изменить"
                  @click="show(page === 'rooms' ? 'room' : 'rate', r)"
                >
                  <PenLine />
                </button>
              </div>
              <p>{{ r.area }} м² · {{ rub(r.rate) }}/ч</p>
              <template v-if="page === 'rooms'"
                ><div class="spread" v-for="(h, i) in r.week" :key="i">
                  {{ days[i]
                  }}<span>{{
                    h.end ? clock(h.start) + " – " + clock(h.end) : "Выходной"
                  }}</span>
                </div></template
              >
              <template v-else
                ><p v-if="!r.rules.length">Всегда по базовой ставке</p>
                <div v-for="(a, i) in r.rules" :key="i" class="inset">
                  <div class="spread">
                    {{ ruleDays(a.mask) }}<strong>{{ rub(a.rate) }}/ч</strong>
                  </div>
                  <small
                    >{{ clock(a.start) }} – {{ clock(a.end) }} · от
                    {{ a.min / 60 }} ч</small
                  >
                </div></template
              >
              <button
                class="wide"
                @click="show(page === 'rooms' ? 'room' : 'rate', r)"
              >
                {{ page === "rooms" ? "Настроить зал" : "Настроить тарифы" }}
              </button>
            </article>
          </section>
        </template>
      </template>
    </main>
    <div v-if="modal" :inert="auth" class="shade" @click.self="close">
      <section class="dialog stack" role="dialog" aria-modal="true">
        <button class="icon dismiss" aria-label="Закрыть" @click="close">
          <X />
        </button>
        <RoomForm
          v-if="modal === 'room' || modal === 'rate'"
          :value="selected"
          :tab="modal"
          :biz="biz"
          :index="rooms.length"
          @done="done"
        />
        <Reservation
          v-if="modal === 'book'"
          :initial="selected"
          :revision="revision"
          :data="data"
          :admin="admin"
          :phone="me.phone"
          @done="done"
        />
        <template v-if="modal === 'success'"
          ><h2>Зал забронирован</h2>
          <p>
            {{ data.name }} · {{ current?.name }} ·
            {{ pretty(selected.date) }} · {{ clock(selected.start) }} –
            {{ clock(selected.end) }}
          </p>
          <template v-if="!me.phone">
            <p>
              Чтобы посмотреть или отменить бронь позже, откройте «Мои брони» и
              подтвердите номер, указанный при записи.
            </p>
            <button type="button" class="primary" @click="close">Готово</button>
          </template>
          <a v-else class="btn primary" href="/mine"
            >Мои бронирования</a
          ></template
        >
        <template v-if="modal === 'account'">
          <h2>Ваш профиль</h2>
          <strong v-if="hasStudio">Администратор студии</strong>
          <p>{{ tel(me.phone) }} {{ demo ? "· Деморежим" : "" }}</p>
          <button
            v-if="demo"
            class="primary"
            @click="
              modal = '';
              auth = true;
            "
          >
            Войти со своим номером
          </button>
          <a class="btn" href="/mine">Мои бронирования</a>
          <a v-if="!admin" class="btn" href="/">{{
            hasStudio ? "Панель студии" : "Создать бизнес"
          }}</a>
          <button @click="signOut"><LogOut />Выйти</button>
        </template>
        <template v-if="modal === 'workspace'">
          <h2>Мои компании</h2>
          <button
            class="spread"
            v-for="b in me.businesses"
            :key="b.id"
            @click="choose(b.id)"
          >
            {{ b.name }}<Check v-if="b.id === biz" />
          </button>
          <button
            v-if="demo"
            class="primary"
            @click="
              modal = '';
              auth = true;
            "
          >
            Войти со своим номером
          </button>
          <form class="stack" @submit.prevent="create">
            <label
              >Новая компания<input
                required
                v-model="company"
                placeholder="Название бизнеса"
                maxlength="80" /></label
            ><button :disabled="busy"><Plus />Создать бизнес</button>
          </form>
        </template>
        <template v-if="modal === 'share'">
          <h2>Ссылка для записи</h2>
          <p>
            Клиенты смогут выбрать зал, посмотреть стоимость и забронировать
            время без входа по имени и телефону.
          </p>
          <input readonly :value="shareLink" @click="$event.target.select()" />
          <button class="primary" @click="copy">
            <Copy />Скопировать ссылку
          </button>
          <a class="btn" :href="shareLink" target="_blank"
            >Открыть страницу <ArrowUpRight
          /></a>
        </template>
        <template v-if="modal === 'detail'">
          <h2>Бронирование</h2>
          <div class="inset stack">
            <h3>{{ selected.name }}</h3>
            <span>{{ tel(selected.phone) }}</span>
            <div class="spread">
              <b>{{ selected.hall }}</b>{{ pretty(selected.date) }}
            </div>
            <div class="spread">
              {{ clock(selected.start) }} – {{ clock(selected.end)
              }}<strong>{{ rub(selected.amount / 100) }}</strong>
            </div>
            <span>{{
              selected.status === "paid" ? "Оплачено" : "Ожидает оплаты"
            }}</span>
          </div>
          <button class="primary" @click="show('book', selected)">
            Перенести бронь
          </button>
          <button
            :disabled="busy"
            @click="update(selected.status === 'paid' ? 'confirmed' : 'paid')"
          >
            {{
              selected.status === "paid"
                ? "Снять отметку об оплате"
                : "Отметить оплату"
            }}
          </button>
          <button class="danger" @click="show('cancel', selected)">
            Отменить бронь
          </button>
        </template>
        <template v-if="modal === 'cancel'">
          <h2>Отменить бронь?</h2>
          <p>
            {{ selected.hall }} · {{ pretty(selected.date) }} ·
            {{ clock(selected.start) }} – {{ clock(selected.end) }}<br />Время
            снова станет доступно для записи.
          </p>
          <button class="danger" :disabled="busy" @click="update('cancelled')">
            Да, отменить
          </button>
          <button @click="close">Оставить бронь</button>
        </template>
        <p v-if="formError" class="error">{{ formError }}</p>
      </section>
    </div>
    <div class="shade" v-if="auth" @click.self="close">
      <section class="dialog">
        <button class="icon dismiss" @click="close" aria-label="Закрыть">
          <X /></button
        ><Auth @done="signed" />
      </section>
    </div>
    <div v-if="message" class="toast" role="status">
      <CircleAlert v-if="warning" /><Check v-else />{{ message }}
      <button
        v-if="undoMove && undoMove.business === biz && !modal"
        :disabled="savingMove"
        @click="revertBooking"
      >
        Отменить
      </button>
    </div>
  </div>
</template>
