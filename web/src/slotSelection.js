import { onUnmounted, shallowRef, watch } from "vue";
import { future } from "./ui";

function bookingTarget(column, booking, edge, delta) {
  let { start, end } = booking;
  if (edge === "start") start = Math.min(end - 30, start + delta);
  else if (edge === "end") end = Math.max(start + 30, end + delta);
  else {
    start += delta;
    end += delta;
  }
  const { date, r, h, events } = column;
  let error = "";
  if (start < h.start || end > h.end) error = "Зал закрыт";
  else if (!future(date, start)) error = "Время прошло";
  else if (
    events.some((b) => b.id !== booking.id && b.start < end && b.end > start)
  )
    error = "Время занято";
  return {
    id: booking.id,
    room: r.id,
    date,
    start,
    length: end - start,
    error,
    resizing: !!edge,
  };
}

// Pointer capture keeps a mouse gesture active over disabled cells and other bookings.
// Native button clicks handle touch and keyboard use.
export function useSlotSelection(box, tracks, emit) {
  const preview = shallowRef(null);
  let drag, frame;

  function cancel() {
    cancelAnimationFrame(frame);
    window.removeEventListener("keydown", escape);
    window.removeEventListener("blur", cancel);
    drag = null;
    preview.value = null;
  }

  function escape(event) {
    if (event.key === "Escape") cancel();
  }

  function begin(event, column, t, booking) {
    if (event.pointerType !== "mouse" || event.button !== 0 || drag) return;
    if (event.currentTarget.disabled || event.ctrlKey) return;
    event.preventDefault();
    box.value.setPointerCapture(event.pointerId);
    drag = {
      pointer: event.pointerId,
      track: event.currentTarget.parentElement,
      column,
      anchor: t,
      booking,
      edge: event.target.dataset.edge,
      originX: event.clientX,
      x: event.clientX,
      initialScroll: box.value.scrollTop,
      origin: event.clientY,
      y: event.clientY,
    };
    window.addEventListener("keydown", escape);
    window.addEventListener("blur", cancel);
  }

  function update() {
    const { column, anchor, track, y } = drag;
    const { cells, date, r } = column;
    const rect = track.getBoundingClientRect();
    if (drag.booking) {
      const { booking, edge, x, origin, initialScroll } = drag;
      const pixels = y - origin + box.value.scrollTop - initialScroll;
      const delta = Math.round((pixels * cells.length) / rect.height) * 30;
      const shift = edge ? 0 : Math.floor((x - rect.left) / rect.width);
      const index = tracks.value.indexOf(column) + shift;
      const dest = tracks.value[index] ?? column;
      const next = bookingTarget(dest, booking, edge, delta);
      const corner = box.value.querySelector(".corner").getBoundingClientRect();
      const bounds = box.value.getBoundingClientRect();
      if (
        !tracks.value[index] ||
        x < corner.right ||
        x >= bounds.right ||
        y < corner.bottom ||
        y >= bounds.bottom
      )
        next.error = "Вне календаря";
      preview.value = next;
      return;
    }
    const target = Math.floor(((y - rect.top) / rect.height) * cells.length);
    const first = cells.findIndex((s) => s.t === anchor);
    const step = target < first ? -1 : 1;
    let last = first;
    while (last !== target && cells[last + step]?.available) last += step;
    const start = Math.min(anchor, cells[last].t);
    const end = Math.max(anchor, cells[last].t) + 30;
    if (preview.value?.start === start && preview.value.length === end - start)
      return;
    preview.value = { room: r.id, date, start, length: end - start };
  }

  function speed(pos, low, high) {
    const distance = Math.max(0, pos - high + 24) - Math.max(0, low + 24 - pos);
    return (
      Math.sign(distance) * Math.min(12, Math.ceil(Math.abs(distance) / 3))
    );
  }

  function scroll() {
    const el = box.value;
    const bounds = el.getBoundingClientRect();
    const corner = el.querySelector(".corner").getBoundingClientRect();
    const { scrollTop, scrollLeft } = el;
    el.scrollTop += speed(drag.y, corner.bottom, bounds.bottom);
    if (drag.booking && !drag.edge)
      el.scrollLeft += speed(drag.x, corner.right, bounds.right);
    if (el.scrollTop !== scrollTop || el.scrollLeft !== scrollLeft) {
      update();
      frame = requestAnimationFrame(scroll);
    }
  }

  function moved(event) {
    drag.x = event.clientX;
    drag.y = event.clientY;
    return (
      preview.value ||
      Math.abs(drag.y - drag.origin) >= 5 ||
      (drag.booking && Math.abs(drag.x - drag.originX) >= 5)
    );
  }

  function move(event) {
    if (drag?.pointer !== event.pointerId) return;
    if (!(event.buttons & 1)) return cancel();
    if (!moved(event)) return;
    update();
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(scroll);
  }

  function finish(event) {
    if (drag?.pointer !== event.pointerId) return;
    const { column, anchor, booking } = drag;
    if (moved(event)) update();
    const target = preview.value;
    cancel();
    if (booking) {
      if (!target) return emit("open", booking);
      if (target.error) return emit("blocked", target.error);
      const { date, room, start, length } = target;
      const end = start + length;
      if (
        booking.date !== date ||
        booking.room !== room ||
        booking.start !== start ||
        booking.end !== end
      )
        emit("change", booking, { date, room, start, end });
      return;
    }
    emit(
      "add",
      target ?? {
        room: column.r.id,
        date: column.date,
        start: anchor,
      },
    );
  }

  // A calendar refresh can invalidate the anchor or part of the selected range.
  watch(tracks, (columns) => {
    if (!drag) return;
    const { column, anchor } = drag;
    const next = columns.find(
      (c) => c.r.id === column.r.id && c.date === column.date,
    );
    if (drag.booking) {
      const current = next?.events.find((b) => b.id === drag.booking.id);
      if (!current || current.version !== drag.booking.version) {
        cancel();
        emit("blocked", "Бронь изменилась. Проверьте календарь");
        return;
      }
      drag.column = next;
      if (preview.value) update();
      return;
    }
    const { start, length } = preview.value ?? { start: anchor, length: 30 };
    if (
      !next ||
      next.cells[0]?.t !== column.cells[0]?.t ||
      next.cells.filter(
        (s) => s.t >= start && s.t < start + length && s.available,
      ).length !==
        length / 30
    )
      return cancel();
    drag.column = next;
  });
  onUnmounted(cancel);
  return { preview, begin, move, finish, cancel };
}
