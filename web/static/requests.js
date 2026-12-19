import { api } from "./api.js";
import { html, button, link, intro, info, empty, icon, initials, photo, petSummary, pill, dateLabel,
  timeLabel, stamp, timeline, fact } from "./ui.js";
import { dialog, field, confirmAction } from "./forms.js";
import { active, visitForm } from "./visits.js";

const statuses = {
  pending:["Ищем волонтёра","warn","Заявка в очереди"],
  assigned:["На рассмотрении","active","Волонтёр назначен"],
  approved:["Встреча подтверждена","completed","Встреча подтверждена"],
  ready:["К встрече всё готово","completed","Животное подготовлено"],
  adopted:["Забрали","completed","Животное передано"],
  "not_adopted":["Не забрали","planned","Животное осталось в приюте"],
  rejected:["Отклонена","missed","Заявка отклонена"],
  cancelled:["Отменена","planned","Заявка отменена"],
};

function badge(request) {
  if (request.needs_reschedule) return pill("Нужен перенос","warn");
  const [text,tone] = statuses[request.status];
  return pill(text,tone);
}

function list(items,area,queue = false) {
  return html`<div class="card">${items.map(item => {
    const details = html`<div><strong>${item.animal_name}</strong><p>Заявка № ${item.id}</p></div>
      <div class="inline">${icon("calendar",18)}<div><b>${dateLabel(item.visit_at)}</b>
        <p>${timeLabel(item.visit_at)}</p></div></div>`;
    // До назначения очередь не содержит анкеты и контактов посетителя.
    if (queue) return html`<div class="item queue">${details}${pill("В очереди","warn")}
      ${button("claim","Взять заявку","","outline",item.id)}</div>`;
    return html`<a class="item" href="/${area}/${item.id}">${details}${badge(item)}
      <span class="circle">${icon("arrow",18)}</span></a>`;
  })}</div>`;
}

async function mine() {
  const items = await api("/api/me/adoption-requests");
  const current = items.filter(active);
  const past = items.filter(item => !active(item)).reverse();
  const title = "Мои заявки";
  const body = html`${intro(title,"Здесь можно проверить статус встречи, перенести её или отменить.")}
    ${!items.length && html`<div class="card">${empty("Заявок пока нет",
      "Откройте карточку животного и нажмите «Хочу забрать».","heart",link("/","К животным","","primary"))}</div>`}
    ${current.length > 0 && html`<div class="inline heading"><h2>Предстоящие встречи</h2>${pill(current.length)}</div>
      ${list(current,"requests")}`}
    ${past.length > 0 && html`<div class="inline heading"><h2>История</h2></div>${list(past,"requests")}`}`;
  return {title,body};
}

export async function requests(context) {
  if (context.id) return detail(context);
  return mine();
}

function notice(item) {
  if (item.needs_reschedule) {
    return info("Встречу пока не подтвердили. Выберите другое время визита.","alert","warn");
  }
  switch (item.status) {
    case "pending": return info("На это время пока нет дежурного. Заявка в очереди. Дождитесь подтверждения перед поездкой.","clock","warn");
    case "assigned": return info("Волонтёр получил заявку. Перед поездкой дождитесь подтверждения встречи.","clock");
    case "approved": return info("Животное забронировано за вами. Вас ждут в приюте в указанное время.","calendar");
    case "ready": return info("Всё готово. Приезжайте в приют к назначенному времени.","check");
    case "adopted": return info("Спасибо, что подарили животному дом!","home");
    case "not_adopted": return info("Животное осталось в приюте. Бронь снята, можно снова подать заявку.","heart");
    case "cancelled": return info(item.reason || "Вы отменили заявку.","home");
    case "rejected": return item.reason ? info(item.reason,"alert","red","Причина отказа") : info("Заявка отклонена.","alert","red");
  }
}

function personalActions(item) {
  if (!active(item)) return link("/","К животным");
  return html`${button("move","Перенести встречу","calendar",item.needs_reschedule ? "primary" : "outline")}
    ${button("cancel","Отменить заявку","","outline danger")}`;
}

function history(items) {
  let previous;
  return timeline(items.map(event => {
    let label = statuses[event.status][2];
    if (previous && previous.visit_at !== event.visit_at) label = "Перенос на " + stamp(event.visit_at);
    if (event.volunteer_name && previous && previous.volunteer_name !== event.volunteer_name)
      label += " · " + event.volunteer_name;
    previous = event;
    return [label,stamp(event.changed_at)];
  }));
}

async function detail({id,user}) {
  const path = "/api/adoption-requests/" + id;
  const item = await api(path);
  const animal = item.animal_status === "adopted" ? null : await api("/api/animals/"+item.animal_id);
  const staff = item.email !== user.email;
  const back = staff ? [active(item) ? "/inbox" : "/inbox?view=completed","Входящие заявки"] : ["/requests","Мои заявки"];
  const date = dateLabel(item.visit_at)+", "+timeLabel(item.visit_at);
  const heading = animal ? photo(animal) : html`<span class="circle">${icon("home",30)}</span>`;
  const title = "Заявка № " + id;
  const body = html`<div class="req-top">${heading}<div><h1>${item.animal_name}</h1><p class="subtle">${title}</p></div>${badge(item)}</div>
    <div class="columns"><div class="stack review-body">
      <section class="card pad flow"><h2>${staff ? "Анкета посетителя" : "Моя анкета"}</h2>
        <div class="inline"><div class="circle">${initials(item.applicant_name || item.email)}</div>
          <div><strong>${item.applicant_name || "Посетитель"}</strong><p class="subtle">${item.email}</p></div></div>
        ${fact("Почему вы выбрали именно это животное?",item.motivation)}
        ${fact("Расскажите о себе и условиях дома",item.about_me)}
      </section>
      <section class="card pad flow"><h2>История заявки</h2>${history(item.history || [])}</section>
    </div>
    <section class="card pad flow visit"><h2>Время визита</h2>
      <div class="major">${icon("calendar",22)}${date}</div><p class="subtle">Ваше местное время</p>
      ${item.volunteer_name && fact("Ответственный",item.volunteer_name + (staff ? " · Вы" : ""))}
      ${notice(item)}
      <div class="actions">${personalActions(item)}</div>
    </section></div>`;
  return {title,body,back,actions:{
    move:() => visitForm(animal,item),
    cancel:() => confirmAction("Отменить заявку?", "Встреча с животным «"+item.animal_name+"» ("+date+") будет отменена. Бронь снимется.",
      "Отменить заявку", () => api(path+"/cancel",{method:"POST"}),{danger:true,cancel:"Оставить встречу",symbol:"calendar"}),
  }};
}
