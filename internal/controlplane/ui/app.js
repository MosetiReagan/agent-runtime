"use strict";

const form = document.querySelector("#access");
const field = document.querySelector("#token");
const status = document.querySelector("#status");
const overview = document.querySelector("#overview");
const button = form.querySelector("button");

function formatDate(value) {
  if (!value) return "—";
  const date = new Date(value);
  return Number.isFinite(date.valueOf()) ? date.toLocaleString() : "—";
}

function render(tableID, rows, empty, columns) {
  const table = document.querySelector("#" + tableID + " tbody");
  table.replaceChildren();
  if (!rows.length) {
    const cell = table.insertRow().insertCell();
    cell.colSpan = columns.length;
    cell.textContent = empty;
    return;
  }
  for (const item of rows) {
    const row = table.insertRow();
    for (const value of columns) row.insertCell().textContent = value(item);
  }
}

async function load(path, token) {
  const response = await fetch("/admin/" + path, {
    headers: {Authorization: "Bearer " + token},
    redirect: "error",
    cache: "no-store",
  });
  if (!response.ok) throw new Error(response.status === 401 || response.status === 403 ?
    "The administrator token was rejected." : "The control plane could not load the overview.");
  return response.json();
}

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  button.disabled = true;
  overview.hidden = true;
  status.textContent = "Loading overview…";
  const token = field.value;
  field.value = "";
  try {
    const [nodes, orgs, users] = await Promise.all(["nodes", "organizations", "users"].map(path => load(path, token)));
    render("nodes", nodes, "No enrolled compute nodes.", [
      row => row.id, row => !row.enabled ? "Disabled" : row.online ? "Online" : "Offline",
      row => row.reserved_cpu + " / " + row.total_cpu,
      row => row.reserved_memory_mb + " / " + row.total_memory_mb + " MiB",
      row => formatDate(row.last_heartbeat),
    ]);
    render("organizations", orgs, "No organizations yet.", [row => row.name, row => row.id, row => formatDate(row.created_at)]);
    render("users", users, "No user accounts yet.", [row => row.id, row => row.subject, row => row.disabled_at ? "Disabled" : "Active"]);
    status.textContent = "Overview loaded.";
    overview.hidden = false;
  } catch (error) {
    status.textContent = error instanceof Error ? error.message : "The overview could not load.";
  } finally {
    button.disabled = false;
  }
});
