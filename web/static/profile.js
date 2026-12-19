import { api } from "./api.js";
import { roleName } from "./navigation.js";
import { html, initials, icon, row, button, facts, fact, timeline, intro, info, pill, dateLabel, stamp } from "./ui.js";
import { dialog, answer } from "./forms.js";

const questions = {
  motivation:"Почему хотите стать волонтёром?",
  experience:"Какой у вас опыт ухода за животными?",
  about_me:"Расскажите о себе",
};

function apply() {
  dialog({
    title:"Стать волонтёром", submit:"Стать волонтёром",
    fields:html`${info("Сразу после отправки вы станете волонтёром. Анкета сохранится в вашем личном деле.", "heart")}
      ${Object.entries(questions).map(([key,text]) => answer(key,text))}`,
    async save(body) {
      await api("/api/me/volunteer-application", {method:"POST",body});
      return "/profile?welcome=1";
    },
  });
}

function identity(person) {
  const name = person.full_name || person.email;
  const fields = [["Роль",roleName(person.role)],["Регистрация",dateLabel(person.created_at)]];
  if (person.volunteer_since) fields.push(["Волонтёр с",dateLabel(person.volunteer_since)]);
  return html`<section class="card pad flow">
    <div class="intro-id"><div class="circle large">${initials(name)}</div>
      <div><h2>${name}</h2><p class="subtle">${person.email}</p></div></div>
    ${facts(fields)}</section>`;
}

function dossier(person, welcome) {
  const stats = person.stats;
  const minutes = Number(stats.worked_minutes);
  const duration = Math.floor(minutes / 60) + " ч" + (minutes % 60 ? " " + minutes % 60 + " мин" : "");
  const values = [
    [stats.completed_shifts,"Смен завершено"],[stats.missed_shifts,"Смен пропущено"],
    [duration,"Отработано"],[stats.care_completions,"Задач по уходу"],
    [stats.processed_requests,"Заявок обработано"],[stats.adopted_animals,"Нашли дом"],
  ];
  return html`<div class="columns"><div class="stack">
    ${welcome && info("Анкета сохранена. Выберите первую смену в расписании.", "check", "", "Теперь вы волонтёр")}
    <section class="card pad flow"><h2>Моя работа</h2><div class="stats">
      ${values.map(([value,label]) => html`<div><b>${value}</b><span class="subtle">${label}</span></div>`)}
    </div></section>
    ${person.application && html`<section class="card pad flow">
      <div class="between"><h2>Моя анкета</h2>${pill("Одобрена","completed")}</div>
      ${Object.entries(questions).map(([key,label]) => fact(label,person.application[key]))}</section>`}
    </div><div class="stack">${identity(person)}
    <section class="card pad flow"><h2>История ролей</h2>
      ${timeline((person.role_history || []).map(event => [roleName(event.role),stamp(event.changed_at)]))}
    </section>
    <div class="card">${row("/schedule","calendar","Расписание")}${row("/requests","heart","Мои заявки")}</div>
    </div></div>`;
}

export async function profile({params}) {
  const person = await api("/api/me/profile");
  const staff = person.role === "volunteer";
  const title = staff ? "Личное дело" : "Мой профиль";
  const visitor = html`<div class="columns"><div class="stack">${identity(person)}
    <div class="card">${row("/requests","heart","Мои заявки","Встречи с животными и история заявок")}</div>
    </div><section class="card tint pad flow"><div class="circle">${icon("heart",23)}</div>
      <h2>Стать волонтёром</h2><p>Помогайте с уходом за животными и встречайте будущих хозяев. Вы сможете сами выбирать смены.</p>
      ${button("apply","Заполнить анкету","","primary wide")}
    </section></div>`;
  const showForm = !staff && params.has("apply");
  if (showForm || params.has("welcome")) history.replaceState(null,"","/profile");
  return {title,body:html`${intro(title)}${staff ? dossier(person,params.has("welcome")) : visitor}`,
    actions:{apply},open:showForm ? apply : null};
}
