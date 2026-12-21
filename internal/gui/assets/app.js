let state;

async function api(path) {
  const response = await fetch("/api/" + path);
  if (!response.ok) throw new Error("HTTP " + response.status);
  return response.json();
}

function render() {
  document.querySelector("#state").textContent = JSON.stringify(state, null, 2);
}

async function start() {
  try {
    state = await api("state");
  } catch {
    state = { error: "读取失败，状态未知" };
  }
  render();
}

start();
