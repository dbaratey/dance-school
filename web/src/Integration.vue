<script setup>
import { ref, onMounted, onUnmounted, watch } from "vue";
import { api, base, clock } from "./ui";
import {
  ArrowDownLeft,
  ArrowUpRight,
  RefreshCw,
  Webhook,
  Send,
  Settings2,
  ChevronDown,
  CheckCircle2,
  AlertCircle,
  Clock3,
  Plus,
} from "lucide-vue-next";
import HookForm from "./HookForm.vue";
const props = defineProps({ data: Object, date: String });
const emit = defineEmits(["done", "date"]);
const info = ref(),
  id = ref(""),
  status = ref("paid"),
  error = ref(""),
  busy = ref(false);
const root = base(props.data.id);
const endpoint = location.origin + "/api/webhooks/" + props.data.id;
const types = {
  "booking.created": "Создание",
  "booking.updated": "Изменение",
  "booking.cancelled": "Отмена",
};
const incoming = ref(false),
  editing = ref(false),
  source = ref(null),
  hook = ref(""),
  failed = ref(false),
  pages = ref([]),
  expanded = ref(null),
  attempts = ref([]),
  notice = ref(""),
  journal = ref();
const format = (d) =>
  new Date(d).toLocaleString("ru-RU", {
    timeZone: "Europe/Moscow",
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
let timer,
  revision = 0,
  logRevision = 0;
function edit(h = null) {
  source.value = h;
  editing.value = true;
}
defineExpose({ edit });
function notify(msg) {
  notice.value = msg;
  clearTimeout(timer);
  timer = setTimeout(() => (notice.value = ""), 3500);
}
async function action(fn) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    await fn();
  } catch (e) {
    error.value = e.message;
  } finally {
    busy.value = false;
  }
}
async function details(event) {
  const seq = ++logRevision;
  const list = await api(root + "/deliveries/" + event + "/attempts");
  if (seq === logRevision && expanded.value === event) attempts.value = list;
}
async function refresh() {
  const seq = ++revision;
  try {
    const q = new URLSearchParams({
      hook: hook.value,
      failed: failed.value,
      before: pages.value.at(-1) || 0,
    });
    const v = await api(root + "/integration?" + q);
    if (seq !== revision) return;
    info.value = v;
    const e = v.events.find((x) => x.id === expanded.value);
    if (e && e.attempts !== attempts.value.length) await details(e.id);
  } catch (e) {
    if (seq === revision) error.value = e.message;
  }
}
function toggle(e) {
  expanded.value = expanded.value === e.id ? null : e.id;
  attempts.value = [];
  if (expanded.value) details(e.id).catch((err) => (error.value = err.message));
}
function jump(before) {
  if (before) pages.value.push(before);
  else pages.value.pop();
  expanded.value = null;
  refresh();
  journal.value?.scrollIntoView();
}
function filters() {
  pages.value = [];
  expanded.value = null;
  refresh();
}
function saved() {
  editing.value = false;
  incoming.value = false;
  error.value = "";
  if (source.value) refresh();
  else {
    hook.value = "";
    failed.value = false;
    filters();
  }
  notify("Настройки сохранены");
}
function enable(h) {
  action(async () => {
    const { id, ...config } = h;
    await api(
      root + "/hooks/" + id,
      {
        ...config,
        headers: Object.fromEntries(h.headers.map((name) => [name, ""])),
        enabled: !h.enabled,
      },
      "PUT",
    );
    await refresh();
    notify(h.enabled ? "Вебхук отключён" : "Вебхук включён");
  });
}
function test(h) {
  action(async () => {
    const result = await api(root + "/hooks/" + h.id + "/test", {
      version: h.version,
    });
    hook.value = "";
    failed.value = false;
    pages.value = [];
    expanded.value = result.id;
    attempts.value = [];
    await refresh();
    journal.value?.scrollIntoView({ block: "nearest" });
    notify("Тестовое событие в очереди");
  });
}
function retry(e) {
  action(async () => {
    await api(root + "/deliveries/" + e.id + "/retry", {
      attempts: e.attempts,
    });
    failed.value = false;
    pages.value = [];
    await refresh();
    notify("Повторная отправка в очереди");
  });
}
function send() {
  const b = props.data.bookings.find((b) => b.id === id.value);
  if (!b) return;
  if (status.value === "cancelled" && !confirm("Отменить бронь через API?"))
    return;
  action(async () => {
    await api(
      "webhooks/" + props.data.id,
      {
        eventId: crypto.randomUUID(),
        bookingId: id.value,
        status: status.value,
        version: b.version,
      },
      "POST",
      { Authorization: "Bearer " + info.value.key },
    );
    emit("done", "Входящее событие обработано");
    id.value = "";
    await refresh();
  });
}
function state(e) {
  if (e.sent) return "Доставлено";
  if (!e.enabled) return "На паузе";
  if (e.failed) return "Ошибка";
  if (e.blocked) return "Ожидание";
  if (e.manual || e.error) return "Повтор";
  return "В очереди";
}
function pretty(text) {
  try {
    return JSON.stringify(JSON.parse(text), null, 2);
  } catch {
    return text;
  }
}
watch(
  () => props.date,
  () => (id.value = ""),
);
let interval;
onMounted(() => {
  refresh();
  interval = setInterval(() => {
    if (!document.hidden && !editing.value) refresh();
  }, 2500);
});
onUnmounted(() => {
  clearInterval(interval);
  clearTimeout(timer);
});
</script>
<template>
  <div class="tabs row">
    <button :class="{ active: !incoming }" @click="incoming = false">
      <ArrowUpRight />Исходящие
    </button>
    <button :class="{ active: incoming }" @click="incoming = true">
      <ArrowDownLeft />Входящие
    </button>
  </div>
  <p class="error" v-if="error" role="alert">{{ error }}</p>
  <section class="scroll stack integration" v-if="info">
    <template v-if="!incoming">
      <div class="stack tight">
        <h3>Исходящие вебхуки</h3>
        <p>
          Выберите, куда отправлять события бронирования. Настройки действуют
          только для «{{ data.name }}».
        </p>
      </div>
      <article class="panel destination" v-for="h in info.hooks" :key="h.id">
        <div class="row destination-info">
          <div class="symbol"><Webhook /></div>
          <div class="stack tight">
            <div class="row wrap">
              <h3>{{ h.name }}</h3>
              <button
                role="switch"
                :aria-checked="h.enabled"
                :aria-label="'Вебхук ' + h.name"
                :disabled="busy"
                @click="enable(h)"
                class="switch"
                :class="{ on: h.enabled }"
              >
                <i></i>{{ h.enabled ? "Включён" : "Отключён" }}
              </button>
            </div>
            <div class="url">{{ h.url }}</div>
          </div>
        </div>
        <div class="row wrap hook-actions">
          <button
            @click="test(h)"
            :disabled="!h.enabled || busy"
            title="Отправить webhook.test без данных клиентов"
          >
            <Send :size="16" />Отправить тест
          </button>
          <button @click="edit(h)" :disabled="busy">
            <Settings2 :size="16" />Настроить
          </button>
        </div>
        <div class="row wrap tags">
          <span v-for="k in h.events" :key="k">{{ types[k] }}</span>
          <small>{{
            h.retries
              ? "Повторов: " + h.retries + " · от " + h.delay + " с"
              : "Без автоповторов"
          }}</small>
        </div>
      </article>
      <div class="panel stack no-hooks" v-if="!info.hooks.length">
        <div class="symbol"><Webhook /></div>
        <h3>Добавьте первого получателя</h3>
        <p>
          Для каждого URL можно выбрать события, заголовки и число повторов.
        </p>
        <button @click="edit()"><Plus />Добавить вебхук</button>
      </div>
      <div class="panel ledger" v-if="info.hooks.length" ref="journal">
        <div class="spread wrap ledger-head">
          <h3>Журнал отправок</h3>
          <div class="row wrap">
            <select aria-label="Получатель" v-model="hook" @change="filters">
              <option value="">Все получатели</option>
              <option v-for="h in info.hooks" :value="h.id" :key="h.id">
                {{ h.name }}
              </option>
            </select>
            <label class="row"
              ><input
                type="checkbox"
                v-model="failed"
                @change="filters"
              />Только ошибки</label
            >
            <button class="icon" aria-label="Обновить журнал" @click="refresh">
              <RefreshCw :size="16" />
            </button>
          </div>
        </div>
        <p v-if="!info.events.length" class="no-events">
          {{
            failed
              ? "Неудачных отправок нет."
              : "Для проверки связи нажмите «Отправить тест» у получателя."
          }}
        </p>
        <div v-else class="entry labels">
          <span>Событие</span><span>Получатель</span
          ><span>Дата и время, МСК</span><span>Попытки</span><span>Статус</span>
        </div>
        <article v-for="e in info.events" :key="e.id" class="log-row">
          <button
            class="entry"
            @click="toggle(e)"
            :aria-expanded="expanded === e.id"
          >
            <strong
              >{{ types[e.kind] || "Тест" }} <small>#{{ e.id }}</small></strong
            ><span>{{ e.name }}</span
            ><span>{{ format(e.created) }}</span
            ><span class="num">{{ e.attempts }}</span>
            <span
              class="badge"
              :class="e.sent ? 'success' : e.failed ? 'failure' : ''"
            >
              <component
                :is="e.sent ? CheckCircle2 : e.failed ? AlertCircle : Clock3"
                :size="14"
              />{{ state(e) }}</span
            >
            <ChevronDown :size="16" :class="{ flip: expanded === e.id }" />
          </button>
          <div v-if="expanded === e.id" class="log-detail stack">
            <div v-if="!e.sent" class="spread wrap">
              <p v-if="!e.enabled">Включите вебхук для продолжения доставки.</p>
              <p v-else-if="e.blocked">
                Сначала нужно доставить предыдущее событие этой брони.
              </p>
              <p v-else-if="e.failed" class="error">
                Автоповторы исчерпаны. Проверьте настройки получателя.
              </p>
              <p v-else>Следующая попытка с {{ format(e.next) }} МСК</p>
              <button
                v-if="e.error && e.enabled && !e.manual && !e.blocked"
                :disabled="busy"
                @click="retry(e)"
              >
                <RefreshCw :size="15" />Повторить отправку
              </button>
            </div>
            <div class="payload">
              <div>
                <b>Запрос POST</b>
                <pre>{{
                  JSON.stringify(
                    { eventId: e.eventId, type: e.kind, data: e.data },
                    null,
                    2,
                  )
                }}</pre>
              </div>
              <div>
                <b>Ответы получателя</b>
                <p v-if="!attempts.length">
                  {{
                    e.sent
                      ? "Для старой доставки ответ не сохранялся."
                      : "Ожидаем ответ…"
                  }}
                </p>
                <div v-for="a in attempts" :key="a.number" class="attempt">
                  <div class="spread wrap">
                    <strong :class="a.error ? 'error' : 'ok'">{{
                      a.code ? "HTTP " + a.code : a.error
                    }}</strong
                    ><small
                      >№ {{ a.number }} · {{ a.manual ? "Вручную · " : ""
                      }}{{ format(a.at) }}</small
                    >
                  </div>
                  <small>{{ a.url }}</small>
                  <pre>{{
                    a.response
                      ? pretty(a.response)
                      : a.code
                        ? "Без тела ответа"
                        : "Соединение не установлено"
                  }}</pre>
                </div>
              </div>
            </div>
          </div>
        </article>
        <div
          class="spread pagination"
          v-if="pages.length || info.events.length === 50"
        >
          <button :disabled="!pages.length" @click="jump()">Новее</button
          ><button
            :disabled="info.events.length < 50"
            @click="jump(info.events.at(-1).id)"
          >
            Старее
          </button>
        </div>
      </div>
    </template>
    <div v-else class="panel stack">
      <h3>Входящий webhook</h3>
      <p>Имитатор CRM применит событие к настоящей брони за выбранную дату.</p>
      <form class="row wrap" @submit.prevent="send">
        <input
          type="date"
          aria-label="Дата брони"
          :value="date"
          @change="$event.target.value && emit('date', $event.target.value)"
        />
        <select v-model="id" required aria-label="Бронь">
          <option value="">Выберите бронь</option>
          <option v-for="b in data.bookings" :key="b.id" :value="b.id">
            {{ clock(b.start) }} · {{ b.hall }} · {{ b.name }}
          </option>
        </select>
        <select v-model="status" aria-label="Статус">
          <option value="paid">Оплачена</option>
          <option value="confirmed">Ожидает оплаты</option>
          <option value="cancelled">Отменена</option>
        </select>
        <button class="primary" :disabled="busy">Отправить</button>
      </form>
      <details>
        <summary>Параметры подключения</summary>
        <pre>
POST {{ endpoint }}
Authorization: Bearer {{ info.key }}
Content-Type: application/json

{{
            JSON.stringify(
              { eventId: "crm-1", bookingId: id || "ID", status },
              null,
              2,
            )
          }}</pre>
      </details>
    </div>
  </section>
  <HookForm
    v-if="editing"
    :biz="data.id"
    :value="source"
    :types="types"
    @close="editing = false"
    @saved="saved"
  />
  <div role="status" class="toast" v-if="notice">{{ notice }}</div>
</template>
<style scoped>
.tabs {
  gap: 20px;
  border-bottom: 1px solid var(--line);
  margin-bottom: 22px;
}
.tabs button {
  background: transparent;
  border: none;
  box-shadow: none;
  border-radius: 0;
  color: var(--muted);
  height: 44px;
  font-size: 14px;
  padding: 0 5px 12px;
  border-bottom: 2px solid transparent;
}
.tabs button.active {
  border-color: var(--purple);
  color: var(--purple);
}
.integration {
  padding: 1px 3px 25px 0;
}
.integration > * {
  flex: none;
}
.destination {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 15px;
  align-items: center;
}
.destination-info {
  gap: 14px;
}
.symbol {
  width: 45px;
  height: 45px;
  border-radius: 13px;
  background: var(--light);
  color: var(--purple);
}
.symbol svg {
  width: 24px;
  height: 24px;
}
.switch {
  font-size: 12px;
  background: none;
  border: 0;
  padding: 0;
  box-shadow: none;
  min-height: 20px;
  color: var(--muted);
  gap: 6px;
}
.switch i {
  height: 17px;
  width: 29px;
  background: #a5acba;
  display: inline-flex;
  align-items: center;
  border-radius: 20px;
  padding: 3px;
}
.switch i:after {
  content: "";
  background: white;
  width: 11px;
  height: 11px;
  border-radius: 100%;
}
.switch.on i {
  background: var(--purple);
  justify-content: flex-end;
}
.switch.on {
  color: #5d45cf;
}
.url {
  color: #71778c;
  font-size: 13px;
  overflow-wrap: anywhere;
}
.hook-actions button {
  min-height: 36px;
  font-size: 13px;
  padding: 0 12px;
}
.tags {
  grid-column: 1/-1;
  gap: 7px;
  padding-left: 59px;
}
.tags span {
  color: #555f75;
  background: #f2f4f9;
  font-size: 12px;
  border-radius: 6px;
  padding: 5px 9px;
}
.tags small {
  padding-left: 6px;
}
.no-hooks {
  align-items: center;
  padding: 32px;
  text-align: center;
}
.ledger {
  padding: 0;
  overflow: hidden;
}
.ledger-head {
  padding: 19px 22px;
}
.ledger-head label {
  font-size: 12px;
  color: #686e82;
}
.ledger-head select {
  font-size: 13px;
  min-height: 34px;
  max-width: 180px;
}
.entry {
  display: grid;
  grid-template-columns: minmax(120px, 1fr) minmax(100px, 1fr) minmax(
      145px,
      1fr
    ) 65px 125px 18px;
  gap: 14px;
  align-items: center;
  text-align: left;
  width: 100%;
  border: 0;
  border-top: 1px solid #edeff4;
  border-radius: 0;
  padding: 16px 21px;
  box-shadow: none;
  min-height: 0;
  font-size: 13px;
  font-weight: 450;
  color: #545b71;
}
.entry > * {
  min-width: 0;
  overflow-wrap: anywhere;
}
.entry strong {
  color: var(--ink);
}
.entry small {
  display: inline;
  font-size: 11px;
  font-weight: 450;
}
.labels {
  padding-block: 10px;
  font-size: 12px;
  background: #f9fafd;
  color: var(--muted);
}
.entry[aria-expanded="true"] {
  background: #faf9ff;
}
.flip {
  transform: rotate(180deg);
}
.badge {
  display: inline-flex;
  width: fit-content;
  gap: 5px;
  align-items: center;
  padding: 5px 8px;
  font-size: 12px;
  border-radius: 7px;
  background: #fff2db;
  color: #92580f;
  font-weight: 550;
}
.badge.success {
  background: #e5f7ef;
  color: #187658;
}
.badge.failure {
  background: #ffedef;
  color: #b83852;
}
.log-detail {
  padding: 18px 22px;
  background: #faf9ff;
}
.payload {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 18px;
  font-size: 13px;
}
.payload > div {
  min-width: 0;
}
.attempt {
  margin-top: 12px;
}
.ok {
  color: #167558;
}
pre {
  margin: 10px 0 0;
  background: #fff;
  border: 1px solid var(--line);
  border-radius: 10px;
  padding: 14px;
  line-height: 1.55;
  font-size: 12px;
  max-height: 300px;
  overflow: auto;
  overflow-wrap: anywhere;
}
.no-events,
.pagination {
  padding: 12px 22px 22px;
}
@media (max-width: 1120px) {
  .entry {
    grid-template-columns: minmax(124px, 1fr) minmax(85px, 1fr) minmax(
        140px,
        1fr
      ) 120px 18px;
    gap: 8px;
  }
  .num,
  .labels > span:nth-child(4) {
    display: none;
  }
}
@media (max-width: 780px) {
  .entry {
    display: grid;
    padding: 13px 15px;
    grid-template-columns: 1fr auto 16px;
    gap: 6px;
  }
  .labels {
    display: none;
  }
  .entry > span:nth-child(2) {
    font-size: 12px;
    grid-row: 2;
    grid-column: 1;
  }
  .entry > span:nth-child(3) {
    font-size: 11px;
    grid-row: 2;
    grid-column: 2/4;
    text-align: right;
  }
  .destination,
  .payload {
    grid-template-columns: minmax(0, 1fr);
  }
  .destination,
  .ledger-head,
  .log-detail {
    padding: 16px;
  }
  .hook-actions {
    grid-row: 3;
    gap: 6px;
  }
  .hook-actions button {
    flex: 1;
    padding: 0 6px;
    font-size: 12px;
    white-space: nowrap;
    gap: 4px;
  }
  .tags,
  .tags small {
    padding: 0;
  }
  .tabs {
    gap: 12px;
  }
  .tabs button {
    font-size: 13px;
  }
  .integration p {
    font-size: 13px;
  }
  .ledger-head select {
    max-width: 136px;
  }
  .ledger-head .row {
    gap: 6px;
  }
}
</style>
