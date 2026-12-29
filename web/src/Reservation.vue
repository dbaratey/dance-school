<script setup>
import { computed, ref, watch } from "vue";
import {
  api,
  base,
  calendar,
  free,
  intervals,
  clock,
  duration,
  today,
  rub,
  tel,
} from "./ui";
const props = defineProps({
  data: Object,
  revision: Number,
  initial: Object,
  admin: Boolean,
  phone: String,
});
const emit = defineEmits(["done"]);
const guest = computed(() => !props.admin && !props.phone);
const b = props.initial;
const date = ref(b.date),
  room = ref(b.room || props.data.rooms[0].id),
  start = ref(b.start),
  length = ref(b.id ? b.end - b.start : b.length || 60);
const name = ref(""),
  clientPhone = ref(""),
  busy = ref(false),
  error = ref(""),
  amount = ref(null);
const day = ref(null);
const hall = computed(() => day.value?.rooms.find((r) => r.id === room.value));
const available = (t, m) =>
  free(hall.value, date.value, t, t + m, day.value?.bookings, b.id);
const times = computed(() => intervals.filter((t) => available(t, 30)));
const lengths = computed(() =>
  intervals.slice(1).filter((m) => available(start.value, m)),
);
const end = computed(() => start.value + length.value);
let rev = 0,
  quote = 0;
const paused = computed(() => !b.id && props.data.suspended);
const stale = computed(
  () =>
    b.id &&
    props.data.bookings.find((item) => item.id === b.id)?.version !== b.version,
);
const conflict = computed(() => {
  if (!day.value || start.value == null) return false;
  return !lengths.value.includes(length.value);
});
async function fetchDay(reset) {
  const d = date.value;
  const seq = ++rev;
  if (reset) day.value = null;
  if (!d) return;
  try {
    const result = await calendar(props.data.id, d, false, !props.admin);
    if (seq !== rev) return;
    const initial = !day.value;
    if (!initial && JSON.stringify(day.value) === JSON.stringify(result))
      return;
    day.value = result;
    error.value = "";
    if (initial) chooseTime(false);
  } catch (e) {
    if (seq === rev) error.value = e.message;
  }
}
function chooseTime(changedRoom) {
  if (!day.value) return;
  if (changedRoom || start.value == null) {
    if (!times.value.includes(start.value)) start.value = times.value[0];
  }
  if (
    times.value.includes(start.value) &&
    !lengths.value.includes(length.value) &&
    (changedRoom || (!b.id && !b.length && length.value === 60))
  ) {
    length.value = lengths.value.includes(60) ? 60 : 30;
  }
}
watch(
  date,
  (_, prev) => {
    if (prev != null) start.value = undefined;
    fetchDay(true);
  },
  { immediate: true },
);
watch(
  () => props.revision,
  () => fetchDay(false),
);
watch(room, () => chooseTime(true));
watch(start, () => {
  if (lengths.value.length && !lengths.value.includes(length.value))
    length.value = lengths.value.includes(60) ? 60 : 30;
});
watch(
  [hall, start, length, date, conflict],
  async () => {
    amount.value = null;
    const seq = ++quote;
    if (!hall.value || !lengths.value.includes(length.value)) return;
    try {
      const v = await api(base(props.data.id) + "/quote", {
        date: date.value,
        room: room.value,
        start: start.value,
        end: end.value,
      });
      if (seq === quote) amount.value = v.amount;
    } catch (e) {
      if (seq === quote) error.value = e.message;
    }
  },
  { immediate: true },
);
async function submit() {
  if (paused.value || stale.value || conflict.value) return;
  if (busy.value || !amount.value) return;
  busy.value = true;
  try {
    const slot = {
      expectedAmount: amount.value,
      date: date.value,
      room: room.value,
      start: start.value,
      end: end.value,
    };
    const path = base(props.data.id) + "/bookings";
    if (b.id)
      await api(path + "/" + b.id, { ...slot, version: b.version }, "PATCH");
    else if (guest.value)
      await api(base(props.data.id) + "/guest-bookings", {
        ...slot,
        name: name.value,
        phone: clientPhone.value,
      });
    else
      await api(path, {
        ...slot,
        admin: props.admin,
        name: name.value,
        phone: clientPhone.value,
      });
    emit("done", b.id ? "Бронь перенесена" : "Бронь создана", slot);
  } catch (e) {
    error.value = e.message;
    if (e.message.includes("занято")) await fetchDay(false);
  } finally {
    busy.value = false;
  }
}
</script>
<template>
  <form class="stack" @submit.prevent="submit">
    <h2>
      {{ b.id ? "Перенести бронь" : admin ? "Новая бронь" : "Бронирование" }}
    </h2>
    <p v-if="b.id">{{ b.name }} · {{ tel(b.phone) }}</p>
    <label
      >Зал<select v-model="room">
        <option v-for="r in data.rooms" :key="r.id" :value="r.id">
          {{ r.name }} · {{ r.area }} м²
        </option>
      </select></label
    >
    <label
      >Дата<input type="date" v-model="date" :min="today()" required
    /></label>
    <div class="pair" v-if="times.length">
      <label
        >Начало, МСК<select v-model="start">
          <option disabled v-if="!times.includes(start)" :value="start">
            {{
              start == null ? "Выберите время" : clock(start) + " · недоступно"
            }}
          </option>
          <option v-for="t in times" :key="t" :value="t">{{ clock(t) }}</option>
        </select></label
      >
      <label
        >Длительность<select v-model="length">
          <option disabled v-if="!lengths.includes(length)" :value="length">
            {{ duration(length) }} · недоступно
          </option>
          <option v-for="m in lengths" :key="m" :value="m">
            {{ duration(m) }}
          </option>
        </select></label
      >
    </div>
    <p v-else-if="day">Нет свободного времени. Выберите другой день или зал.</p>
    <template v-if="!b.id">
      <label
        >{{ admin ? "Имя клиента" : "Ваше имя"
        }}<input
          required
          maxlength="80"
          placeholder="Имя и фамилия"
          autocomplete="name"
          v-model="name"
      /></label>
      <label v-if="admin || guest"
        >{{ admin ? "Телефон клиента" : "Телефон для связи"
        }}<input
          type="tel"
          :autocomplete="admin ? 'off' : 'tel'"
          maxlength="32"
          placeholder="+7 999 123-45-67"
          v-model="clientPhone"
          required
      /></label>
      <p v-else-if="phone">Контактный номер · {{ tel(phone) }}</p>
    </template>
    <div class="inset spread" v-if="amount">
      <span>{{ clock(start) }} – {{ clock(end) }}</span>
      <h3>{{ rub(amount / 100) }}</h3>
    </div>
    <p v-if="paused" class="error" role="alert">
      Приём новых бронирований временно приостановлен.
    </p>
    <p v-else-if="stale" class="error" role="alert">
      Бронь изменена или отменена. Закройте форму и проверьте календарь.
    </p>
    <p v-else-if="conflict" class="error" role="alert">
      Выбранное время больше недоступно. Выберите другой интервал.
    </p>
    <p class="error" v-else-if="error">{{ error }}</p>
    <button
      class="primary"
      :disabled="
        busy ||
        paused ||
        stale ||
        conflict ||
        !amount ||
        !!(
          b.id &&
          b.date === date &&
          room === b.room &&
          start === b.start &&
          end === b.end
        )
      "
    >
      {{ b.id ? "Перенести" : "Забронировать" }}
    </button>
  </form>
</template>
