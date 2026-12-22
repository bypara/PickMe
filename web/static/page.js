import { api } from "./api.js";
import { session } from "./navigation.js";
import { html, render, icon, empty, link, button } from "./ui.js";

const content = document.querySelector("#content");
const notice = document.querySelector("[data-action-error]");
const [, area, id, section] = location.pathname.split("/");
const params = new URLSearchParams(location.search);
let actions = {};
let busy = false;
let revision = 0;
let lastMarkup;

function canRefresh() {
  return !document.hidden && !busy && notice.hidden && !document.querySelector("dialog[open]");
}

async function page(user) {
  const publicCard = area === "animals" && !section;
  if (!user && !publicCard) {
    return {title:"Войдите в аккаунт", body:empty("Войдите в аккаунт",
      "Чтобы открыть этот раздел, войдите в PickMe.", "user", link("/login","Войти","","primary"))};
  }
  const staff = user?.role === "volunteer";
  if (!staff && (section || area === "inbox" || area === "schedule" || params.has("restricted"))) {
    return {title:"Раздел для волонтёров", body:empty("Раздел для волонтёров",
      "Заполните анкету, чтобы помогать животным и записываться на смены.", "user",
      link("/profile?apply=1","Стать волонтёром","","primary"))};
  }
  const context = {user, staff, id, params, area};
  switch (section || area) {
    case "profile": return (await import("./profile.js")).profile(context);
    case "care": return (await import("./care.js")).care(context);
    case "schedule": return (await import("./schedule.js")).schedule(context);
    case "medical-book": return (await import("./medical.js")).medical(context);
    case "animals": return (await import("./animal-detail.js")).animalDetail(context);
    case "inbox":
    case "requests": return (await import("./requests.js")).requests(context);
    default: throw new Error("Страница не найдена.");
  }
}

async function load(background = false) {
  const request = ++revision;
  // Ответ фонового запроса может прийти уже после действия пользователя.
  const outdated = () => revision !== request || (background && !canRefresh());
  try {
    const user = await session;
    if (background) {
      // В соседней вкладке могли сменить аккаунт или стать волонтёром.
      const current = (await api("/api/me")).user;
      if (outdated()) return;
      if (current?.id !== user?.id || current?.role !== user?.role) return location.reload();
    }
    const view = await page(user);
    if (outdated()) return;
    const [url,label] = view.back || ["/","К животным"];
    document.title = view.title + " — PickMe";
    actions = view.actions || {};
    const markup = html`<a href="${url}" class="back">${icon("back",18)}${label}</a>${view.body}`;
    if (background && lastMarkup === markup.value) return;
    lastMarkup = markup.value;
    render(content, markup);
    view.open?.();
  } catch (error) {
    if (outdated()) return;
    if (error.status === 401) return location.replace("/login");
    if (background && (!error.status || error.status >= 500)) return;
    lastMarkup = null;
    const missing = error.status === 404;
    const message = missing && area === "animals"
      ? "Возможно, это животное уже нашло дом. Посмотрите, кто ещё ждёт встречи." : error.message;
    const title = missing ? "Карточка недоступна" : "Не удалось загрузить данные";
    render(content, html`<div class="card">${empty(title, message, missing ? "home" : "repeat",
      missing ? link("/", "К животным", "", "primary") : button("retry","Повторить"))}</div>`);
  }
}

// После изменения перечитываем состояние с сервера, включая назначение смены и бронь.
content.addEventListener("click", async event => {
  const trigger = event.target.closest("[data-action]");
  if (!trigger || busy) return;
  const {action, id} = trigger.dataset;
  if (action === "retry") return location.reload();
  ++revision;
  busy = true;
  trigger.setAttribute("aria-busy","true");
  notice.hidden = true;
  try {
    const changed = await actions[action](id, trigger);
    if (changed === true) {
      await load();
      const next = [...content.querySelectorAll("[data-action]")].find(el =>
        el.dataset.id === id && el.dataset.action === action);
      next?.focus({preventScroll:true});
    }
  } catch (error) {
    if (error.status === 401) return location.replace("/login");
    if (error.status === 409) await load();
    notice.textContent = error.message;
    notice.hidden = false;
    notice.scrollIntoView({block:"nearest"});
  } finally {
    trigger.removeAttribute("aria-busy");
    busy = false;
  }
});

// Удаляем защищённые данные перед сохранением страницы в истории браузера.
window.addEventListener("pagehide", () => {
  ++revision;
  content.replaceChildren();
});

await load();

// Новые визиты, отметки коллег и начало смены видны без перезагрузки страницы.
if (["requests","inbox","schedule"].includes(area) || section === "care") {
  function refresh() {
    if (canRefresh()) load(true);
  }
  document.addEventListener("visibilitychange", refresh);
  setInterval(refresh, 30000);
}
