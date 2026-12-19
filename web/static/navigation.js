import { api } from "./api.js";
import { html, render, icon, initials, link, row, pill } from "./ui.js";

const header = document.querySelector(".site-header");
const errorBox = document.querySelector("[data-navigation-error]");
export const roleName = role => role === "volunteer" ? "Волонтёр" : "Посетитель";

function menu(user, staff) {
  return html`<nav class="menu card" id="account-menu" aria-label="Профиль" hidden>
    <div class="row"><strong>${user.full_name || user.email}</strong>${pill(roleName(user.role))}</div>
    ${row("/profile", "user", staff ? "Личное дело" : "Мой профиль")}
    ${row("/requests", "heart", "Мои заявки")}
    ${staff ? [row("/inbox", "inbox", "Входящие заявки"), row("/schedule", "calendar", "Расписание")]
            : row("/profile?apply=1", "plus", "Стать волонтёром")}
    <button class="row" data-logout><span class="inline"><span class="circle">${icon("logout")}</span>
      <strong>Выйти</strong></span></button>
  </nav>`;
}

function showHeader(user) {
  const staff = user?.role === "volunteer";
  const name = user?.full_name || user?.email;
  const personal = html`${link("/requests","Мои заявки","heart")}
    <button class="button button-outline square" data-logout aria-label="Выйти">${icon("logout")}</button>`;
  const work = html`${link("/inbox","Входящие","inbox")}${link("/schedule","Расписание","calendar")}
    ${link("/animals/new","Добавить животное","plus","primary")}`;
  render(header, html`${user && html`<button class="viewer" aria-label="Меню профиля" aria-expanded="false" aria-controls="account-menu">
      <span class="viewer-avatar">${initials(name)}</span>
      <span class="viewer-details"><strong>${name}</strong><span>${roleName(user.role)}</span></span>${icon("down",16)}
    </button>`}
    <a class="brand site-brand" href="/" aria-label="PickMe — каталог животных"><span class="brand-mark"></span>PickMe</a>
    <nav class="site-actions" aria-label="Аккаунт">${user ? (staff ? work : personal) : link("/login","Войти","","primary text-only")}</nav>
    ${user && menu(user,staff)}`);
}

function toggleMenu(open) {
  const panel = header.querySelector("#account-menu");
  if (!panel) return;
  panel.hidden = !open;
  header.querySelector(".viewer").setAttribute("aria-expanded", String(open));
}

document.addEventListener("click", event => {
  const trigger = event.target.closest(".viewer");
  toggleMenu(trigger?.getAttribute("aria-expanded") === "false");
});
document.addEventListener("focusin", event => {
  if (!event.target.closest(".viewer, #account-menu")) toggleMenu(false);
});
document.addEventListener("keydown", event => {
  if (event.key === "Escape" && header.querySelector("#account-menu:not([hidden])")) {
    toggleMenu(false);
    header.querySelector(".viewer").focus();
  }
});

header.addEventListener("click", async event => {
  const logout = event.target.closest("[data-logout]");
  if (!logout || logout.disabled) return;
  logout.disabled = true;
  try {
    await api("/api/logout", {method:"POST"});
    location.replace("/");
  } catch (error) {
    logout.disabled = false;
    errorBox.textContent = error.message;
    errorBox.hidden = false;
  }
});

// Одна и та же сессия определяет шапку и набор действий на странице.
export const session = api("/api/me").then(({user}) => {
  showHeader(user);
  return user;
});

session.catch(error => {
  showHeader(null);
  errorBox.textContent = error.message;
  errorBox.hidden = false;
});

// При возврате из кэша истории могли смениться пользователь и права.
window.addEventListener("pageshow", event => {
  if (event.persisted) location.reload();
});
