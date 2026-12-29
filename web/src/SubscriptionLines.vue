<script setup>
import { computed } from "vue";
import { rub } from "./ui";
const props = defineProps({ rates: Object, units: Object, preview: Boolean });
const daily = computed(() => props.rates.mode === "daily");
const lines = computed(() => {
  const r = props.rates,
    u = props.units;
  return [
    [
      daily.value ? "Дни" : "Базовая плата",
      daily.value ? u.activeDays : 1,
      r.base,
    ],
    [
      daily.value ? "Дни по всем залам" : "Залы",
      daily.value ? u.roomDays : u.rooms,
      r.perRoom,
    ],
    ["Брони", u.bookings, r.perBooking],
  ];
});
const total = computed(() =>
  lines.value.reduce((sum, [, n, rate]) => sum + n * rate, 0),
);
const discount = computed(() =>
  Math.min(
    props.units.giftUsed + props.units.giftLeft,
    props.units.bookings * props.rates.perBooking,
  ),
);
</script>
<template>
  <div v-for="[label, n, rate] in lines" :key="label" class="spread charge">
    <span
      >{{ label
      }}<template v-if="daily || label !== 'Базовая плата'">
        · {{ n }} × {{ rub(rate / 100) }}</template
      ></span
    >
    <strong>{{ rub((n * rate) / 100) }}</strong>
  </div>
  <div v-if="preview" class="spread sum">
    Итого по ставкам <strong>{{ rub(total / 100) }}</strong>
  </div>
  <template v-if="preview && discount">
    <div class="spread charge">
      Из подарка <strong>−{{ rub(discount / 100) }}</strong>
    </div>
    <div class="spread charge">
      После подарка <strong>{{ rub((total - discount) / 100) }}</strong>
    </div>
  </template>
  <small v-if="daily" class="days-note"
    >Дней на паузе · {{ units.pausedDays }}. Базу считаем с подключения, залы —
    с даты добавления по текущий день (МСК). Дни на паузе исключены. За каждую
    неотменённую бронь плату берём один раз.</small
  >
</template>
<style scoped>
.charge {
  gap: 10px;
}
.charge strong,
.sum strong {
  text-align: right;
}
.sum {
  border-top: 1px solid var(--line);
  padding-top: 12px;
  margin-top: 5px;
  font-size: 15px;
}
.days-note {
  line-height: 1.45;
  margin-top: 5px;
}
</style>
