import { api } from "./api.js";
import { html, photo, icon, initials, button, pill, empty, dateLabel, timeLabel, petSummary } from "./ui.js";
import { dialog, field, confirmAction } from "./forms.js";

function taskRow(task, user) {
  const done = Boolean(task.completed_by);
  const ownMark = task.completed_by === user.id;
  const author = task.completed_by_name || "Волонтёр";
  const at = done ? timeLabel(task.completed_at) : "";
  return html`<div class="task ${done && "done"}">
    <button class="box" role="checkbox" aria-checked="${String(done)}" aria-label="${task.title}"
      data-action="toggle" data-id="${task.id}" ${done && !ownMark && "disabled"}>${done && icon("check",16)}</button>
    <div class="task-title">${task.title}</div>
    ${done && html`<div class="person" data-time="${at}"><span class="avatar">${initials(author)}</span>${author}</div>
      <span class="time">${at}</span>`}
    ${task.created_by === user.id && html`<button class="trash" aria-label="Удалить задачу «${task.title}»"
      data-action="remove" data-id="${task.id}">${icon("trash",18)}</button>`}
  </div>`;
}

export async function care({id,user}) {
  const path = "/api/animals/" + id;
  const [animal, {tasks,date}] = await Promise.all([api(path),api(path + "/care-tasks")]);
  const count = tasks.filter(task => task.completed_by).length;
  const get = key => tasks.find(task => task.id === key);
  const body = html`<section class="pet">${photo(animal,"pet-photo")}<div><h1>${animal.name}</h1>
    <dl><div><dt>Порода</dt><dd>${animal.breed}</dd></div><div><dt>Где нашли</dt><dd>${animal.found_location}</dd></div></dl>
    </div></section>
    <div class="between heading"><div><div class="header-left"><h2>Уход за животным</h2>
      ${tasks.length > 0 && pill(count + " из " + tasks.length)}</div>
      <div class="date-line">${icon("calendar",16)}Сегодня, ${dateLabel(date,{day:"numeric",month:"long"})}</div></div>
      ${button("add","Добавить задачу","plus")}</div>
    <section class="card">${tasks.length ? tasks.map(task => taskRow(task,user))
      : empty("Задач пока нет","Добавьте первую задачу по уходу за животным.","list")}</section>`;
  return {title:"Уход за животным",back:["/animals/" + id,"К карточке животного"],body,actions:{
    add() {
      dialog({title:"Добавить задачу",submit:"Добавить",
        fields:html`${petSummary(animal)}${field("title","Название задачи",{limit:120})}
          <div class="drawer-tip">${icon("repeat",17)}Задача будет появляться в чек-листе каждый день.</div>`,
        save:body => api(path + "/care-tasks",{method:"POST",body})});
    },
    remove(key) {
      confirmAction("Удалить задачу?", "Задача «" + get(key).title + "» исчезнет из ежедневного чек-листа. Прошлые отметки сохранятся.",
        "Удалить задачу", () => api("/api/care-tasks/" + key,{method:"DELETE"}), {symbol:"trash",danger:true,cancel:"Оставить"});
    },
    async toggle(key) {
      const method = get(key).completed_by ? "DELETE" : "PUT";
      await api("/api/care-tasks/" + key + "/completion",{method});
      return true;
    },
  }};
}
