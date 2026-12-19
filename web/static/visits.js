import { html, info, petSummary, dateLabel, localDay, timeLabel, fact } from "./ui.js";
import { api } from "./api.js";
import { answer, dialog, field, zoneTip, localInstant } from "./forms.js";

export const active = request => ["pending","assigned","approved","ready"].includes(request.status);

export function visitForm(animal, request = null) {
  const change = Boolean(request);
  const old = change ? new Date(request.visit_at) : null;
  const previous = change && old > new Date();
  const messages = change
    ? info("Текущая бронь будет снята. Новое время должен подтвердить волонтёр.","alert","warn")
    : html`<div class="drawer-tip">Дождитесь подтверждения встречи в разделе «Мои заявки».</div>`;
  dialog({
    title:change ? "Перенести встречу" : "Заявка на животное",
    submit:change ? "Перенести" : "Отправить заявку",
    fields:html`${petSummary(animal)}
      ${change ? fact("Сейчас",dateLabel(old)+", "+timeLabel(old)) :
        [answer("motivation","Почему вы выбрали именно это животное?"),answer("about_me","Расскажите о себе и условиях дома")]}
      <div class="time-fields">
        ${field("date","Дата визита",{type:"date",min:localDay(),value:previous ? localDay(old) : ""})}
        ${field("time","Время",{type:"time",value:previous ? timeLabel(old) : ""})}
      </div>${zoneTip}${messages}`,
    async save({date,time,...body}) {
      body.visit_at = localInstant(date,time);
      if (Date.parse(body.visit_at) <= Date.now()) throw new Error("Выберите дату и время в будущем.");
      if (change) {
        if (Date.parse(body.visit_at) === +old) throw new Error("Выберите другое время встречи.");
        await api("/api/adoption-requests/" + request.id + "/reschedule",{method:"POST",body});
        return "/requests/" + request.id;
      }
      const result = await api("/api/animals/"+animal.id+"/adoption-requests",{method:"POST",body});
      return "/requests/"+result.id;
    },
  });
}
