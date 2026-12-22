import { api } from "./api.js";
import { html, button, icon, initials, dateLabel, timeLabel, localDay, pill, empty } from "./ui.js";
import { dialog, confirmAction, zoneTip, field, localInstant } from "./forms.js";

const labels = {
  active:"На смене", planned:"Запланирована", completed:"Завершена", cancelled:"Отменена", missed:"Пропущена",
};
const dayMonth = {day:"numeric",month:"long"};
const weekdays = ["Пн","Вт","Ср","Чт","Пт","Сб","Вс"];

// Двигаемся по календарным дням, чтобы переходы на летнее время не сдвигали дату.
function move(day, offset) {
  const date = new Date(day + "T12:00");
  date.setDate(date.getDate() + offset);
  return localDay(date);
}

function calendar(day) {
  const monday = move(day, -((new Date(day + "T12:00").getDay()+6) % 7));
  const sunday = move(monday,6);
  const sameMonth = monday.slice(0,7) === sunday.slice(0,7);
  const first = sameMonth ? Number(monday.slice(-2)) : dateLabel(monday,dayMonth);
  return html`<div class="card calendar"><div class="between"><div class="week-nav">
    ${button("previous","Предыдущая неделя","left","outline square icon-only")}
    <strong>${first}–${dateLabel(sunday).replace(" г.","")}</strong>
    ${button("next","Следующая неделя","right","outline square icon-only")}
    </div>${button("today","Сегодня","","outline today")}</div>
    <div class="week">${weekdays.map((label,i) => {
      const date = move(monday,i);
      const state = date === day ? "selected" : date === localDay() ? "real" : "";
      return html`<a class="day ${state}" href="?date=${date}" aria-label="${dateLabel(date)}"
        ${date === day && html`aria-current="date"`}><span>${label}</span><strong>${Number(date.slice(-2))}</strong></a>`;
    })}</div></div>`;
}

function period(shift) {
  const start = new Date(shift.planned_start);
  const end = new Date(shift.planned_end);
  if (localDay(start) !== localDay(end)) {
    const short = {day:"numeric",month:"short"};
    return dateLabel(start,short) + " " + timeLabel(start) + " – " + dateLabel(end,short) + " " + timeLabel(end);
  }
  return timeLabel(start) + " – " + timeLabel(end);
}

function shiftRow(shift,user) {
  const own = shift.user_id === user.id;
  const name = shift.full_name || "Волонтёр";
  let action = "";
  if (own && shift.status === "active") action = button("end","Завершить смену","","primary",shift.id);
  if (own && shift.status === "planned") {
    action = Date.parse(shift.planned_start) > Date.now()
      ? button("cancel","Отменить смену","","outline",shift.id)
      : button("start","Начать смену","","primary",shift.id);
  }
  return html`<div class="shift ${shift.status}">
    <div class="shift-time">${icon("clock",19)}${period(shift)}</div>
    <div class="person"><span class="avatar">${initials(name)}</span>${name}
      ${own && html`<span class="mine">· Вы</span>`}</div>
    ${pill(labels[shift.status],shift.status)}${action}</div>`;
}

function book(day) {
  const date = day < localDay() ? localDay() : day;
  dialog({title:"Запись на смену", submit:"Записаться",
    fields:html`${field("date","Дата начала",{type:"date",min:localDay(),value:date})}
      <div class="time-fields">${field("planned_start","Начало",{type:"time"})}
        ${field("planned_end","Окончание",{type:"time"})}</div>
      <label class="inline"><input name="overnight" type="checkbox"> Завершить на следующий день</label>
      ${zoneTip}`,
    async save(values) {
      const start = localInstant(values.date,values.planned_start);
      const end = localInstant(values.overnight ? move(values.date,1) : values.date,values.planned_end);
      if (Date.parse(start) <= Date.now()) throw new Error("Выберите время начала в будущем.");
      if (end <= start) throw new Error("Окончание смены должно быть позже начала.");
      await api("/api/shifts",{method:"POST",body:{planned_start:start,planned_end:end}});
      return "/schedule?date=" + values.date;
    },
  });
}

export async function schedule({params,user}) {
  const date = params.get("date");
  const day = /^\d{4}-\d{2}-\d{2}$/.test(date) && move(date,0) === date ? date : localDay();
  const shifts = await api(`/api/shifts?from=${day}&to=${day}`);
  const heading = dateLabel(day,{...dayMonth, weekday:"long"});
  const suffix = {one:"смена",few:"смены",many:"смен"}[new Intl.PluralRules("ru").select(shifts.length)];
  const body = html`<div class="between schedule-title"><h1>Расписание</h1>${button("book","Записаться на смену","plus")}</div>
    ${calendar(day)}
    <div class="inline shift-title"><h2>${heading[0].toUpperCase()+heading.slice(1)}</h2>
      ${shifts.length > 0 && pill(shifts.length+" "+suffix)}</div>
    <section class="card">${shifts.length ? shifts.map(shift => shiftRow(shift,user))
      : empty("Смен пока нет","На этот день ещё никто не записался.","calendar")}</section>`;
  const go = target => location.assign("/schedule?date=" + target);
  return {title:"Расписание",body,actions:{
    previous:() => go(move(day,-7)), next:() => go(move(day,7)), today:() => go(localDay()),
    book:() => book(day),
    async start(key) {
      await api("/api/shifts/"+key+"/check-in",{method:"POST"});
      return true;
    },
    end(key) {
      confirmAction("Завершить смену?","Если вы уходите до назначенных встреч, для них потребуется другой волонтёр.",
        "Завершить смену", () => api("/api/shifts/"+key+"/check-out",{method:"POST"}),{symbol:"clock",cancel:"Остаться"});
    },
    cancel(key) {
      const shift = shifts.find(item => item.id === key);
      confirmAction("Отменить смену?", dateLabel(day,dayMonth)+", "+period(shift)+". Для ваших встреч поищем замену. Если её нет, заявки вернутся в очередь.",
        "Отменить смену", () => api("/api/shifts/"+key,{method:"DELETE"}),{danger:true,symbol:"calendar",cancel:"Оставить"});
    },
  }};
}
