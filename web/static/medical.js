import { api } from "./api.js";
import { html, facts, photo, petSummary, dateLabel, localDay, empty, button, pill } from "./ui.js";
import { dialog, field } from "./forms.js";

const owners = {unknown:"Неизвестен",shelter:"Приют",private:"Частное лицо"};
const sexes = {unknown:"Неизвестен",female:"Самка",male:"Самец"};
const types = {vaccination:"Вакцинация",parasite_treatment:"Обработка от паразитов",note:"Заметка"};

// Скрытые поля не участвуют ни в проверке формы, ни в отправке на сервер.
function toggleFields(form, names, show) {
  for (const name of names) {
    const input = form.elements.namedItem(name);
    input.disabled = !show;
    input.closest(".drawer-field").hidden = !show;
  }
}

function editProfile(path, profile) {
  const input = (name,label,opts={}) => field(name,label,{value:profile?.[name] || "",optional:true,...opts});
  dialog({title:"Паспорт животного",submit:"Сохранить",
    fields:html`${input("owner_status","Владелец",{choices:owners})}
      ${input("shelter_name","Название приюта",{limit:120})}
      ${input("owner_name","Имя владельца",{limit:120})}
      ${input("owner_phone","Телефон владельца",{type:"tel",limit:40})}
      <div class="time-fields">${input("species","Вид животного",{optional:false,limit:60})}
        ${input("sex","Пол",{choices:sexes})}</div>
      ${input("birth_date","Дата рождения",{type:"date",max:localDay()})}
      ${input("color","Окрас",{limit:100})}
      ${input("distinguishing_marks","Особые приметы",{type:"textarea",limit:500})}
      ${input("microchip_number","Номер чипа · 15 цифр",{limit:15})}`,
    setup(form) {
      const owner = form.elements.owner_status;
      owner.onchange = () => {
        toggleFields(form,["owner_name","owner_phone"],owner.value === "private");
        toggleFields(form,["shelter_name"],owner.value === "shelter");
      };
      owner.onchange();
      form.elements.microchip_number.inputMode = "numeric";
    },
    save(body) {
      body.birth_date ||= null;
      return api(path+"/profile",{method:"PUT",body});
    },
  });
}

function addRecord(path,animal) {
  dialog({title:"Добавить запись",submit:"Добавить",
    fields:html`${petSummary(animal)}
      ${field("record_type","Тип записи",{choices:types})}
      ${field("occurred_on","Дата",{type:"date",max:localDay(),value:localDay()})}
      ${field("title","Название",{limit:120})}
      ${field("product_name","Препарат",{optional:true,limit:120})}
      ${field("next_due_on","Дата повторения",{type:"date",optional:true})}
      ${field("notes","Комментарий",{type:"textarea",optional:true,limit:2000})}`,
    setup(form) {
      const {record_type,occurred_on,next_due_on} = form.elements;
      record_type.onchange = () => toggleFields(form,["product_name","next_due_on"],record_type.value !== "note");
      occurred_on.onchange = () => { next_due_on.min = occurred_on.value; };
      occurred_on.onchange();
    },
    save(body) {
      body.next_due_on ||= null;
      return api(path+"/records",{method:"POST",body});
    },
  });
}

function passport(profile) {
  if (!profile) return html`<section class="card">${empty("Паспорта пока нет","Добавьте основные сведения о животном.",
    "med",button("edit","Заполнить паспорт","edit"))}</section>`;
  const data = [["Владелец",owners[profile.owner_status]]];
  if (profile.owner_status === "shelter") data.push(["Приют",profile.shelter_name]);
  if (profile.owner_status === "private") data.push(["Имя",profile.owner_name],["Телефон",profile.owner_phone]);
  data.push(["Вид",profile.species],["Пол",sexes[profile.sex]],["Дата рождения",dateLabel(profile.birth_date)],
    ["Окрас",profile.color],["Особые приметы",profile.distinguishing_marks],["Чип",profile.microchip_number]);
  return html`<section class="card pad flow"><div class="between"><h2>Паспорт</h2>
    ${button("edit","Изменить паспорт","edit","outline square icon-only")}</div>${facts(data)}</section>`;
}

function record(item) {
  return html`<article class="record">
    <div class="subtle">${types[item.record_type]} · ${dateLabel(item.occurred_on)}</div>
    <p><strong>${item.title}</strong></p>
    ${item.product_name && html`<p>Препарат — ${item.product_name}</p>`}
    ${item.notes && html`<p>${item.notes}</p>`}
    ${item.next_due_on && pill("Повтор · " + dateLabel(item.next_due_on))}
  </article>`;
}

export async function medical({id}) {
  const path = "/api/animals/" + id + "/medical-book";
  const {animal, profile, records} = await api(path);
  const title = "Медкнижка";
  const heading = html`<div class="req-top">${photo(animal)}<div><h1>${title}</h1>
    <p>${animal.name} · ${animal.breed}</p></div></div>`;
  const book = !profile && !records.length
    ? html`<section class="card">${empty("Медкнижка пока пуста","Заполните паспорт или добавьте первую запись о здоровье животного.",
      "med",html`<div class="inline section-actions">${button("edit","Заполнить паспорт","edit")}
        ${button("new","Добавить запись","plus","outline")}</div>`)}</section>`
    : html`<div class="columns equal">${passport(profile)}<section class="card pad flow">
        <div class="between"><h2>Записи</h2>${button("new","Добавить","plus")}</div>
        <div>${records.length ? records.map(record) : html`<p class="subtle">Записей пока нет.</p>`}</div>
      </section></div>`;
  return {title,body:[heading,book],back:["/animals/"+id,"К карточке животного"],
    actions:{edit:() => editProfile(path,profile),new:() => addRecord(path,animal)}};
}
