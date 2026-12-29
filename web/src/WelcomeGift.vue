<script setup>
import { Gift } from "lucide-vue-next";
import { rub } from "./ui";
defineProps({ bill: Object });
</script>
<template>
  <div
    v-if="bill.gift && (bill.giftLeft || bill.giftUsed)"
    class="gift stack tight"
  >
    <div class="spread wrap">
      <strong class="row"><Gift :size="17" />Приветственный подарок</strong>
      <strong
        >Осталось {{ rub(bill.giftLeft / 100) }} из
        {{ rub(bill.gift / 100) }}</strong
      >
    </div>
    <small v-if="bill.giftUsed"
      >За этот месяц подарок покрыл {{ rub(bill.giftUsed / 100) }} платы за
      брони.</small
    >
    <small v-if="bill.giftLeft"
      >Подарок выдаётся один раз на оплату броней. Остаток переходит на
      следующий месяц.</small
    >
  </div>
</template>
<style scoped>
.gift {
  background: #eaf8f1;
  color: #17654d;
  padding: 14px 16px;
  border-radius: 12px;
  font-size: 13px;
}
.gift small {
  color: #346751;
}
.gift .row {
  gap: 6px;
}
</style>
