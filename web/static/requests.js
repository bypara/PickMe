import { api } from "./api.js";
import { html, button, link, intro, info, empty, icon, initials, photo, petSummary, pill, dateLabel,
  localDay, timeLabel, stamp, timeline, fact } from "./ui.js";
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
  return context.area === "inbox" ? inbox(context.params) : mine();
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
  // API выдаёт детали только заявителю и ответственному. Волонтёр тоже может быть заявителем.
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
      ${staff ? workNotice(item) : notice(item)}
      <div class="actions">${staff ? workActions(item) : personalActions(item)}</div>
    </section></div>`;
  return {title,body,back,actions:staff ? processing(path,item,animal) : {
    move:() => visitForm(animal,item),
    cancel:() => confirmAction("Отменить заявку?", "Встреча с животным «"+item.animal_name+"» ("+date+") будет отменена. Бронь снимется.",
      "Отменить заявку", () => api(path+"/cancel",{method:"POST"}),{danger:true,cancel:"Оставить встречу",symbol:"calendar"}),
  }};
}

const tabs = {
  assigned:["Назначенные","Встречи, за которые вы отвечаете. Время указано в вашем часовом поясе.",
    "Пока нет назначенных заявок","Проверьте очередь или запишитесь на смену в расписании."],
  queue:["Очередь","Будущие встречи, для которых пока нет ответственного.",
    "Очередь пуста","Сейчас нет встреч без ответственного."],
  completed:["Завершённые","Итоги встреч и закрытые заявки, с которыми вы работали.",
    "Пока нет завершённых заявок","Здесь появится история ваших встреч."],
};

async function inbox(params) {
  const view = Object.hasOwn(tabs,params.get("view")) ? params.get("view") : "assigned";
  const items = await api("/api/volunteer/adoption-requests?view=" + view);
  const title = "Входящие заявки";
  const [,subtitle,heading,hint] = tabs[view];
  const queue = view === "queue";
  const body = html`${intro(title,subtitle)}
    <nav class="tabs" aria-label="Входящие заявки">
      ${Object.entries(tabs).map(([key,[label]]) => html`<a href="?view=${key}"
        ${key === view && html`class="chosen" aria-current="page"`}>${label}</a>`)}
    </nav>
    <div class="stack">
      ${queue && info("Взять заявку можно, если ваша смена охватывает время визита. Анкета откроется после назначения.","clock")}
      ${items.length ? list(view === "completed" ? items.reverse() : items,"inbox",queue)
        : html`<div class="card">${empty(heading,hint)}</div>`}
    </div>`;
  return {title,body,actions:{
    async claim(key) {
      try {
        await api("/api/adoption-requests/"+key+"/claim",{method:"POST"});
        location.assign("/inbox/"+key);
      } catch (error) {
        if (error.code !== "shift_required") throw error;
        const day = localDay(new Date(items.find(item => item.id === key).visit_at));
        confirmAction("Нет подходящей смены","Запишитесь на смену, которая охватывает время встречи. Если смена уже началась, отметьте приход.",
          "К расписанию",()=>"/schedule?date="+day,{cancel:"В очередь",symbol:"calendar"});
      }
    },
  }};
}

function workNotice(item) {
  switch (item.status) {
    case "assigned":
      return item.animal_status === "reserved"
        ? info("Животное забронировано по другой заявке. Подтвердить вторую встречу пока нельзя.","alert","warn")
        : info("Подтвердите встречу, чтобы забронировать животное за посетителем.","clock");
    case "approved": return info("Бронь действует. Когда подготовите животное к встрече, сообщите о готовности посетителю.","calendar");
    case "ready": return info("После встречи отметьте, забрал ли посетитель животное.","check");
    case "adopted": return info("Животное передано посетителю. Карточка скрыта из каталога.","home");
    case "cancelled": return info(item.reason || "Посетитель отменил заявку.","calendar");
    default: return notice(item);
  }
}

function workActions(item) {
  switch (item.status) {
    case "assigned": return [
      item.animal_status === "available" && button("approve","Подтвердить встречу","check"),
      button("reject","Отклонить заявку","","outline danger"),
    ];
    case "approved": return button("ready","Животное готово к встрече","check");
    case "ready": return [button("adopted","Забрали","home"),button("stayed","Не забрали","","outline")];
    default: return link("/inbox?view=completed","К завершённым");
  }
}

function processing(path,item,animal) {
  const send = async (action,body) => {
    await api(path+"/"+action,{method:"POST",body});
    return true;
  };
  return {
    approve:() => send("approve"),
    ready:() => send("ready"),
    reject:() => dialog({
      title:"Отклонить заявку",submit:"Отклонить",danger:true,
      fields:html`${petSummary(animal)}${fact("Посетитель",item.applicant_name || item.email)}
        ${field("reason","Причина отказа · необязательно",{optional:true,type:"textarea",limit:1000})}
        <p class="subtle">Посетитель увидит этот текст в своей заявке.</p>`,
      save:body => send("reject",body),
    }),
    adopted:() => confirmAction("Животное забрали домой?",
      "Новый владелец — "+(item.applicant_name || item.email)+". Карточка исчезнет из каталога, остальные заявки на это животное закроются.",
      "Подтвердить передачу",()=>send("adopted"),{symbol:"home"}),
    stayed:() => confirmAction("Животное осталось в приюте?",
      "Заявка закроется. Животное снова будет доступно для заявок.","Снять бронь",()=>send("not-adopted"),{symbol:"heart"}),
  };
}
