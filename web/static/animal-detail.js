import { api } from "./api.js";
import { html, photo, facts, info, pill, button, row, link } from "./ui.js";
import { active, visitForm } from "./visits.js";

function visitAction(animal,user,mine,staff) {
  if (mine) {
    return html`${info("У вас уже есть заявка на встречу с этим животным.","check")}
      ${link("/requests/"+mine.id,"Посмотреть заявку","heart")}`;
  }
  if (animal.status === "reserved") {
    return info("У животного уже назначена встреча. Если его не заберут, вы снова сможете подать заявку.","clock","warn");
  }
  if (!user) {
    return html`${link("/login?next="+encodeURIComponent(location.pathname),"Войти и подать заявку","heart","primary")}
      <p class="subtle">Для встречи с животным нужен аккаунт.</p>`;
  }
  return html`${button("apply","Хочу забрать","heart",staff ? "outline" : "primary")}
    ${!staff && html`<p class="subtle">В заявке можно выбрать удобное время встречи.</p>`}`;
}

export async function animalDetail({id,user,staff}) {
  const [animal, requests] = await Promise.all([
    api("/api/animals/"+id), user ? api("/api/me/adoption-requests") : [],
  ]);
  const mine = requests.find(request => request.animal_id === id && active(request));
  const badge = animal.status === "reserved" ? pill("Забронировано","warn") : pill("Ищет дом","active");
  const work = html`<div class="card">
    ${row("/animals/"+id+"/care","list","Уход за животным","Ежедневный чек-лист")}
    ${row("/animals/"+id+"/medical-book","med","Медкнижка","Паспорт и история процедур")}</div>`;
  const body = html`<article class="feature">${photo(animal,"cover-photo")}<div>
    ${badge}<h1>${animal.name}</h1>
    ${facts([["Порода",animal.breed],["Где нашли",animal.found_location]])}
    ${staff && work}${visitAction(animal,user,mine,staff)}
  </div></article>`;
  return {title:animal.name, body, actions:{apply:() => visitForm(animal)}};
}
