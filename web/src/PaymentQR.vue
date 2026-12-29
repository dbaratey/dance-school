<script setup>
import { ref, watch } from "vue";
import { Download } from "lucide-vue-next";
import QRCode from "qrcode";
import { rub } from "./ui";
const props = defineProps({ payload: String, due: Number, month: String });
const png = ref(""),
  error = ref(false);
watch(
  () => props.payload,
  async (value, _, cleanup) => {
    let current = true;
    cleanup(() => (current = false));
    png.value = "";
    error.value = false;
    if (!value) return;
    try {
      const image = await QRCode.toDataURL([{ data: value, mode: "byte" }], {
        errorCorrectionLevel: "M",
        margin: 4,
        scale: 9,
      });
      if (current) png.value = image;
    } catch {
      if (current) error.value = true;
    }
  },
  { immediate: true },
);
</script>
<template>
  <div class="qr stack">
    <img v-if="png" :src="png" alt="QR-код оплаты подписки" />
    <p v-else-if="error" class="error">
      Не удалось создать QR-код. Используйте реквизиты для ручного перевода.
    </p>
    <strong>{{ rub(due / 100) }}</strong>
    <a
      v-if="png"
      class="row link"
      :href="png"
      :download="'Такт-' + month + '-' + payload.slice(-8) + '.png'"
      ><Download :size="16" />Скачать QR-код</a
    >
  </div>
</template>
<style scoped>
.qr {
  align-items: center;
  text-align: center;
  gap: 10px;
}
.qr img {
  display: block;
  width: min(100%, 290px);
  height: auto;
  align-self: center;
  border: 1px solid var(--line);
  border-radius: 16px;
  background: white;
}
.qr strong {
  font-size: 23px;
}
.qr a {
  font-size: 14px;
  justify-content: center;
}
</style>
