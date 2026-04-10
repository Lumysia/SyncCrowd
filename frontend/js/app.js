const isProxyFrontend = window.location.protocol.startsWith('http') && window.location.port !== '8080';
const API = isProxyFrontend ? '/api' : 'http://localhost:8080';
const SERVICE_BASES = {
  gateway: isProxyFrontend ? '/service/gateway' : 'http://localhost:8080',
  task: isProxyFrontend ? '/service/task' : 'http://localhost:8081',
  worker: isProxyFrontend ? '/service/worker' : 'http://localhost:8082',
};

const DEMO_PASSWORD = 'Password123!';
let sessions = {};
let activeSession = null;
let hbInterval = null;
let ltRunning = false;
let ltAbort = null;
let ltStats = { sent: 0, ok: 0, fail: 0, latencies: [], startTime: 0 };
let ltChartData = [];
let selectedWorkerId = null;
const WORKER_EMULATOR_DELAY_MS = 2000;
const BUILT_IN_WORKERS = ['worker-emulator-1', 'worker-emulator-2'];
const requesterEmulator = {
  running: false,
  createTimer: null,
  pollTimer: null,
  sequence: 0,
  chart: [],
  session: null,
};
const workerEmulator = {
  running: false,
  sessions: [],
  workers: [],
  refreshTimer: null,
  loops: [],
  cycle: 0,
};
const dispatchView = {
  timer: null,
  chart: [],
};

function apiUrl(path) {
  return `${API}${path}`;
}

function serviceUrl(service, path) {
  return `${SERVICE_BASES[service]}${path}`;
}

function saveSession(email, data) {
  sessions[email] = data;
  localStorage.setItem('syncrowd_sessions', JSON.stringify(sessions));
  renderSessions();
  updateRaceSelects();
  updateSecuritySelects();
}

function loadSessions() {
  try {
    const saved = localStorage.getItem('syncrowd_sessions');
    if (saved) sessions = JSON.parse(saved);
  } catch (error) {
    sessions = {};
  }
  renderSessions();
  updateRaceSelects();
  updateSecuritySelects();
}

function activateSession(email) {
  activeSession = sessions[email] || null;
  renderSessions();
  updateSessionDisplays();
}

function clearAllSessions() {
  sessions = {};
  activeSession = null;
  localStorage.removeItem('syncrowd_sessions');
  renderSessions();
  updateSessionDisplays();
  updateRaceSelects();
  updateSecuritySelects();
}

function renderSessions() {
  const el = document.getElementById('savedSessions');
  const entries = Object.entries(sessions);
  if (!entries.length) {
    el.innerHTML = '<p class="helper-text">No sessions yet. Register or login above.</p>';
    return;
  }
  el.innerHTML = entries.map(([email, session]) => {
    const isActive = activeSession && activeSession.user.email === email;
    const role = session.user.role;
    return `
      <div class="task-item clickable ${isActive ? 'active-item' : ''}" onclick="activateSession('${email}')">
        <div>
          <div class="task-title">${email}</div>
          <div class="task-meta">ID: ${session.user.id.substring(0, 8)}...</div>
        </div>
        <div>
          <span class="role-badge role-${role}">${role}</span>
          ${isActive ? '<span class="success-text" style="font-size:0.78rem;margin-left:0.4rem;">● active</span>' : ''}
        </div>
      </div>
    `;
  }).join('');
}

function updateSessionDisplays() {
  const displays = ['createTaskSession', 'myTasksSession', 'openTasksSession', 'myClaimsSession', 'heartbeatSession'];
  displays.forEach(id => {
    const el = document.getElementById(id);
    if (!activeSession) {
      el.innerHTML = '<span class="danger-text">⚠️ No active session. Go to Register/Login first.</span>';
      return;
    }
    el.innerHTML = `Active: <strong>${activeSession.user.email}</strong> <span class="role-badge role-${activeSession.user.role}">${activeSession.user.role}</span>`;
  });

  const si = document.getElementById('sessionInfo');
  const hs = document.getElementById('headerSession');
  if (!activeSession) {
    si.style.display = 'none';
    hs.innerHTML = '<span class="helper-text">No session</span>';
    return;
  }

  const badge = `<span class="role-badge role-${activeSession.user.role}" style="margin-left:0.3rem;">${activeSession.user.role}</span>`;
  si.style.display = 'block';
  si.innerHTML = `✅ Active session: <strong>${activeSession.user.email}</strong> ${badge}`;
  hs.innerHTML = `👤 <strong>${activeSession.user.email}</strong> ${badge}`;
}

function updateRaceSelects() {
  const workers = Object.entries(sessions).filter(([, session]) => session.user.role === 'worker');
  ['raceWorker1', 'raceWorker2'].forEach(id => {
    const sel = document.getElementById(id);
    if (!sel) return;
    sel.innerHTML = workers.map(([email, session]) => `<option value="${session.token}">${email} (${session.user.id.substring(0, 8)}...)</option>`).join('');
  });
  const second = document.getElementById('raceWorker2');
  if (second && second.options.length > 1) second.selectedIndex = 1;
}

function updateSecuritySelects() {
  const sel = document.getElementById('secRoleSession');
  if (!sel) return;
  sel.innerHTML = Object.entries(sessions).map(([email, session]) => `<option value="${email}">${email} (${session.user.role})</option>`).join('');
}

function showPanel(name) {
  document.querySelectorAll('.panel').forEach(p => p.classList.remove('active'));
  document.querySelectorAll('.sidebar button').forEach(button => button.classList.remove('active'));
  document.getElementById(`panel-${name}`).classList.add('active');
  document.getElementById(`nav-${name}`).classList.add('active');

  if (name === 'metrics') {
    const activeTab = document.querySelector('#panel-metrics .tab-btn.active');
    if (activeTab && activeTab.dataset.service) loadMetrics(activeTab.dataset.service, activeTab);
  }
  if (name === 'race') refreshRaceTasks();
  if (name === 'my-claims') listMyClaims();
  if (name === 'worker-emulator') refreshWorkerEmulator();
  if (name === 'requester-emulator') refreshRequesterEmulatorState();
  if (name === 'dispatch-view') refreshDispatchView();
}

async function apiFetch(url, options = {}) {
  const start = performance.now();
  const reqInfo = { method: options.method || 'GET', url, headers: options.headers || {}, body: options.body || null };
  try {
    const resp = await fetch(url, options);
    const elapsed = (performance.now() - start).toFixed(0);
    const body = await resp.text();
    let json = null;
    try { json = JSON.parse(body); } catch (error) {}
    return { status: resp.status, elapsed, body, json, headers: resp.headers, request: reqInfo };
  } catch (error) {
    return { status: 0, elapsed: 0, body: error.message, json: null, headers: null, request: reqInfo };
  }
}

function decodeTokenPayload(authHeader) {
  try {
    const token = authHeader.replace('Bearer ', '').split('.')[1];
    if (!token) return null;
    const normalized = token.replace(/-/g, '+').replace(/_/g, '/');
    return JSON.parse(atob(normalized));
  } catch (error) {
    return null;
  }
}

function formatRequest(req) {
  if (!req) return '';
  let out = '<span style="color:var(--muted);font-weight:600;">▶ REQUEST</span>\n';
  out += `${req.method} ${req.url}\n`;
  Object.entries(req.headers).filter(([key]) => key.toLowerCase() !== 'content-type').forEach(([key, value]) => {
    if (key.toLowerCase() === 'authorization') {
      const payload = decodeTokenPayload(value);
      out += payload ? `Authorization: Bearer [${payload.role} | ${payload.userId.substring(0, 8)}...]\n` : 'Authorization: Bearer [token]\n';
    } else {
      out += `${key}: ${value}\n`;
    }
  });
  if (req.body) {
    try {
      out += `Body: ${JSON.stringify(JSON.parse(req.body), null, 2)}\n`;
    } catch (error) {
      out += `Body: ${req.body}\n`;
    }
  }
  return out;
}

function formatResponse(result) {
  let out = formatRequest(result.request);
  if (out) out += '\n<span style="color:var(--muted);font-weight:600;">◀ RESPONSE</span>\n';
  const cls = result.status >= 500 ? 'status-5xx' : result.status >= 400 ? 'status-4xx' : 'status-2xx';
  const reqId = result.headers ? result.headers.get('X-Request-Id') || '' : '';
  out += `<span class="status-line ${cls}">HTTP ${result.status}</span> ${result.elapsed}ms`;
  if (reqId) out += ` X-Request-Id: ${reqId}`;
  out += '\n\n';
  out += result.json ? JSON.stringify(result.json, null, 2) : result.body;
  return out;
}

function showResponse(elId, result) {
  const el = document.getElementById(elId);
  el.style.display = 'block';
  el.innerHTML = formatResponse(result);
}

function authHeaders(session = activeSession) {
  const headers = { 'Content-Type': 'application/json' };
  if (session) headers.Authorization = `Bearer ${session.token}`;
  return headers;
}

function requireActiveSession(role) {
  if (!activeSession) {
    alert(`Activate a ${role} session first.`);
    return false;
  }
  return true;
}

async function doAuth(action, role) {
  const email = document.getElementById('authEmail').value.trim();
  const password = document.getElementById('authPassword').value;
  const path = action === 'register' ? `/v1/${role}s/register` : `/v1/${role}s/login`;
  const result = await apiFetch(apiUrl(path), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password }),
  });
  showResponse('authResponse', result);
  if (result.json && result.json.token) {
    saveSession(result.json.user.email, result.json);
    activateSession(result.json.user.email);
  }
}

async function createTask() {
  if (!requireActiveSession('requester')) return;
  const title = document.getElementById('taskTitle').value.trim();
  const payload = document.getElementById('taskPayload').value.trim();
  const result = await apiFetch(apiUrl('/v1/tasks'), {
    method: 'POST',
    headers: authHeaders(),
    body: JSON.stringify({ title, payload }),
  });
  showResponse('createTaskResponse', result);
}

async function listMyTasks() {
  if (!requireActiveSession('requester')) return;
  const result = await apiFetch(apiUrl('/v1/tasks/mine'), { headers: authHeaders() });
  showResponse('myTasksResponse', result);
  if (result.json && result.json.tasks) renderMyTasks(result.json.tasks);
}

function renderMyTasks(tasks) {
  const el = document.getElementById('myTasksList');
  if (!tasks.length) {
    el.innerHTML = '<p class="helper-text">No tasks.</p>';
    return;
  }
  el.innerHTML = tasks.map(task => `
    <div class="task-item">
      <div style="flex:1">
        <div class="task-title">${task.title}</div>
        <div class="task-meta">ID: ${task.id} | Payload: ${task.payload}</div>
        ${task.resultText ? `<div class="task-meta" style="color:var(--info)">Result: ${task.resultText}</div>` : ''}
        ${task.claimedBy ? `<div class="task-meta">Claimed by: ${task.claimedBy}</div>` : ''}
      </div>
      <div style="display:flex;align-items:center;gap:0.5rem;flex-wrap:wrap;justify-content:flex-end;">
        <span class="task-status ${task.status}">${task.status}</span>
        ${task.status === 'submitted' ? `<button class="btn btn-success btn-sm" onclick="reviewTask('${task.id}','approve')">✓ Approve</button><button class="btn btn-danger btn-sm" onclick="reviewTask('${task.id}','reject')">✗ Reject</button>` : ''}
      </div>
    </div>
  `).join('');
}

async function reviewTask(taskId, action) {
  const result = await apiFetch(apiUrl(`/v1/tasks/${taskId}/${action}`), { method: 'POST', headers: authHeaders() });
  showResponse('myTasksResponse', result);
  listMyTasks();
}

async function listOpenTasks() {
  if (!requireActiveSession('worker')) return;
  const result = await apiFetch(apiUrl('/v1/worker/tasks/open'), { headers: authHeaders() });
  showResponse('openTasksResponse', result);
  if (result.json && result.json.tasks) renderOpenTasks(result.json.tasks);
}

function renderOpenTasks(tasks) {
  const el = document.getElementById('openTasksList');
  if (!tasks.length) {
    el.innerHTML = '<p class="helper-text">No open tasks available.</p>';
    return;
  }
  el.innerHTML = tasks.map(task => `
    <div class="task-item">
      <div style="flex:1">
        <div class="task-title">${task.title}</div>
        <div class="task-meta">ID: ${task.id} | Payload: ${task.payload}</div>
      </div>
      <div style="display:flex;align-items:center;gap:0.5rem;flex-wrap:wrap;justify-content:flex-end;">
        <span class="task-status open">open</span>
        <button class="btn btn-warning btn-sm" onclick="claimTask('${task.id}')">Claim</button>
        <button class="btn btn-sm" style="background:var(--surface2);color:var(--text);" onclick="navigator.clipboard.writeText('${task.id}')">📋 Copy ID</button>
      </div>
    </div>
  `).join('');
}

async function claimTask(taskId) {
  const result = await apiFetch(apiUrl(`/v1/worker/tasks/${taskId}/claim`), { method: 'POST', headers: authHeaders() });
  showResponse('openTasksResponse', result);
  if (result.status < 300) {
    const text = prompt('Task claimed! Enter result text to submit (or cancel to submit later):');
    if (text) await submitTask(taskId, text);
  }
}

async function submitTask(taskId, resultText) {
  const result = await apiFetch(apiUrl(`/v1/worker/tasks/${taskId}/submit`), {
    method: 'POST',
    headers: authHeaders(),
    body: JSON.stringify({ resultText }),
  });
  showResponse('openTasksResponse', result);
}

async function listMyClaims() {
  if (!requireActiveSession('worker')) return;
  const result = await apiFetch(apiUrl('/v1/worker/tasks/mine'), { headers: authHeaders() });
  showResponse('myClaimsResponse', result);
  if (result.json && result.json.tasks) renderMyClaims(result.json.tasks);
}

function renderMyClaims(tasks) {
  const el = document.getElementById('myClaimsList');
  if (!tasks.length) {
    el.innerHTML = '<p class="helper-text">No claimed or submitted tasks.</p>';
    return;
  }
  el.innerHTML = tasks.map(task => {
    const actions = task.status === 'claimed' ? `<button class="btn btn-success btn-sm" onclick="promptSubmit('${task.id}')">📤 Submit Result</button>` : '';
    return `
      <div class="task-item">
        <div style="flex:1">
          <div class="task-title">${task.title}</div>
          <div class="task-meta">ID: ${task.id} | Payload: ${task.payload}</div>
          ${task.resultText ? `<div class="task-meta" style="color:var(--info)">Result: ${task.resultText}</div>` : ''}
          ${task.claimDeadline ? `<div class="task-meta">Lease expires: ${new Date(task.claimDeadline).toLocaleTimeString()}</div>` : ''}
        </div>
        <div style="display:flex;align-items:center;gap:0.5rem;flex-wrap:wrap;justify-content:flex-end;">
          <span class="task-status ${task.status}">${task.status}</span>
          ${actions}
        </div>
      </div>`;
  }).join('');
}

async function promptSubmit(taskId) {
  const text = prompt('Enter result text:');
  if (!text) return;
  const result = await apiFetch(apiUrl(`/v1/worker/tasks/${taskId}/submit`), {
    method: 'POST',
    headers: authHeaders(),
    body: JSON.stringify({ resultText: text }),
  });
  showResponse('myClaimsResponse', result);
  listMyClaims();
}

async function sendHeartbeat(session = activeSession) {
  if (!session) {
    alert('Activate a worker session first.');
    return;
  }
  const result = await apiFetch(apiUrl('/v1/worker/heartbeat'), {
    method: 'POST',
    headers: authHeaders(session),
    body: '{}',
  });
  if (session === activeSession) showResponse('heartbeatResponse', result);
  return result;
}

function startAutoHeartbeat() {
  if (hbInterval) return;
  sendHeartbeat();
  hbInterval = setInterval(() => sendHeartbeat(), 10000);
  document.getElementById('autoHbBtn').classList.add('hidden');
  document.getElementById('stopHbBtn').classList.remove('hidden');
}

function stopAutoHeartbeat() {
  clearInterval(hbInterval);
  hbInterval = null;
  document.getElementById('autoHbBtn').classList.remove('hidden');
  document.getElementById('stopHbBtn').classList.add('hidden');
}

async function refreshRaceTasks() {
  const workerSession = Object.values(sessions).find(session => session.user.role === 'worker');
  if (!workerSession) {
    alert('Register a worker first.');
    return;
  }
  const result = await apiFetch(apiUrl('/v1/worker/tasks/open'), { headers: { Authorization: `Bearer ${workerSession.token}` } });
  const sel = document.getElementById('raceTaskId');
  if (result.json && result.json.tasks && result.json.tasks.length > 0) {
    sel.innerHTML = result.json.tasks.map(task => `<option value="${task.id}">${task.title} — ${task.id.substring(0, 8)}... (${task.status})</option>`).join('');
  } else {
    sel.innerHTML = '<option value="">No open tasks found</option>';
  }
}

async function runRace() {
  const token1 = document.getElementById('raceWorker1').value;
  const token2 = document.getElementById('raceWorker2').value;
  const taskId = document.getElementById('raceTaskId').value.trim();
  if (!token1 || !token2) return alert('Register two workers first.');
  if (!taskId) return alert('Enter a task ID.');
  document.getElementById('raceResults').style.display = 'flex';
  document.getElementById('raceResult1').innerHTML = 'Sending...';
  document.getElementById('raceResult2').innerHTML = 'Sending...';
  const [r1, r2] = await Promise.all([
    apiFetch(apiUrl(`/v1/worker/tasks/${taskId}/claim`), { method: 'POST', headers: { Authorization: `Bearer ${token1}` } }),
    apiFetch(apiUrl(`/v1/worker/tasks/${taskId}/claim`), { method: 'POST', headers: { Authorization: `Bearer ${token2}` } }),
  ]);
  const box1 = document.getElementById('raceResult1');
  const box2 = document.getElementById('raceResult2');
  box1.innerHTML = formatResponse(r1);
  box2.innerHTML = formatResponse(r2);
  box1.parentElement.className = `race-col ${r1.status < 300 ? 'race-winner' : 'race-loser'}`;
  box2.parentElement.className = `race-col ${r2.status < 300 ? 'race-winner' : 'race-loser'}`;
}

async function pollLeaseExpiry() {
  const result = await apiFetch(serviceUrl('task', '/debug/metrics'));
  showResponse('leaseResponse', result);
}

async function loadMetrics(service, btn) {
  document.querySelectorAll('.tab-btn').forEach(tab => tab.classList.remove('active'));
  btn.classList.add('active');
  const result = await apiFetch(serviceUrl(service, '/debug/metrics'));
  showResponse('metricsResponse', result);
  const grid = document.getElementById('metricsGrid');
  if (result.json && result.json.metrics) {
    const m = result.json.metrics;
    let cards = `
      <div class="metric-card"><div class="value">${m.totalRequests}</div><div class="label">Total Requests</div></div>
      <div class="metric-card"><div class="value">${m.inflightRequests}</div><div class="label">In-Flight</div></div>
      <div class="metric-card"><div class="value">${m.uptime}</div><div class="label">Uptime</div></div>`;
    if (result.json.storeState) {
      const s = result.json.storeState;
      cards += `
        <div class="metric-card"><div class="value">${s.usersTotal}</div><div class="label">Users</div></div>
        <div class="metric-card"><div class="value">${s.tasksTotal}</div><div class="label">Tasks</div></div>
        <div class="metric-card"><div class="value success-text">${s.openTasks}</div><div class="label">Open</div></div>
        <div class="metric-card"><div class="value">${s.claimedTasks}</div><div class="label">Claimed</div></div>
        <div class="metric-card"><div class="value">${s.submittedTasks}</div><div class="label">Submitted</div></div>
        <div class="metric-card"><div class="value danger-text">${s.expiredClaimLeases}</div><div class="label">Expired Leases</div></div>`;
    }
    grid.innerHTML = cards;
  } else {
    grid.innerHTML = '';
  }
}

async function securityNoToken() {
  const result = await apiFetch(apiUrl('/v1/worker/tasks/open'));
  showResponse('secNoTokenResp', result);
}

async function securityWrongRole() {
  const email = document.getElementById('secRoleSession').value;
  const session = sessions[email];
  if (!session) return alert('Select a session first.');
  let url;
  let method;
  let body;
  if (session.user.role === 'worker') {
    url = apiUrl('/v1/tasks');
    method = 'POST';
    body = JSON.stringify({ title: 'test', payload: 'test' });
  } else {
    url = apiUrl('/v1/worker/tasks/open');
    method = 'GET';
    body = null;
  }
  const result = await apiFetch(url, {
    method,
    headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${session.token}` },
    ...(body ? { body } : {}),
  });
  showResponse('secWrongRoleResp', result);
}

async function securityBadInput() {
  const result = await apiFetch(apiUrl('/v1/requesters/register'), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email: 'bad', password: '123' }),
  });
  showResponse('secBadInputResp', result);
}

async function startLoadTest() {
  if (ltRunning) return;
  const concurrency = parseInt(document.getElementById('ltConcurrency').value, 10) || 20;
  const duration = parseInt(document.getElementById('ltDuration').value, 10) || 10;
  const endpoint = document.getElementById('ltEndpoint').value;
  ltRunning = true;
  ltAbort = new AbortController();
  ltStats = { sent: 0, ok: 0, fail: 0, latencies: [], startTime: performance.now() };
  ltChartData = [];
  document.getElementById('ltStartBtn').classList.add('hidden');
  document.getElementById('ltStopBtn').classList.remove('hidden');
  let url;
  let headers;
  if (endpoint === 'healthz') {
    url = apiUrl('/healthz');
    headers = {};
  } else if (endpoint === 'open-tasks') {
    const ws = Object.values(sessions).find(session => session.user.role === 'worker');
    if (!ws) {
      stopLoadTest();
      alert('Register a worker first.');
      return;
    }
    url = apiUrl('/v1/worker/tasks/open');
    headers = { Authorization: `Bearer ${ws.token}` };
  } else {
    const rs = Object.values(sessions).find(session => session.user.role === 'requester');
    if (!rs) {
      stopLoadTest();
      alert('Register a requester first.');
      return;
    }
    url = apiUrl('/v1/tasks/mine');
    headers = { Authorization: `Bearer ${rs.token}` };
  }
  const endTime = Date.now() + duration * 1000;
  const chartInterval = setInterval(() => {
    const elapsed = (performance.now() - ltStats.startTime) / 1000;
    const rps = elapsed > 0 ? (ltStats.sent / elapsed).toFixed(1) : 0;
    ltChartData.push(parseFloat(rps));
    drawSimpleChart('ltChart', [{ name: 'Req/s', color: '#6c5ce7', values: ltChartData }]);
    updateLtDisplay();
  }, 1000);
  let lastDisplayUpdate = 0;
  async function fireRequest() {
    while (ltRunning && Date.now() < endTime) {
      const t0 = performance.now();
      ltStats.sent++;
      try {
        const resp = await fetch(url, { headers, signal: ltAbort.signal });
        const lat = performance.now() - t0;
        ltStats.latencies.push(lat);
        if (resp.ok) ltStats.ok++; else ltStats.fail++;
      } catch (error) {
        if (error.name === 'AbortError') break;
        ltStats.fail++;
      }
      const now = performance.now();
      if (now - lastDisplayUpdate > 200) {
        lastDisplayUpdate = now;
        updateLtDisplay();
      }
    }
  }
  await Promise.all(Array.from({ length: concurrency }, () => fireRequest()));
  clearInterval(chartInterval);
  ltRunning = false;
  updateLtDisplay();
  drawSimpleChart('ltChart', [{ name: 'Req/s', color: '#6c5ce7', values: ltChartData }]);
  document.getElementById('ltStartBtn').classList.remove('hidden');
  document.getElementById('ltStopBtn').classList.add('hidden');
  loadLtGatewayMetrics();
}

function stopLoadTest() {
  ltRunning = false;
  if (ltAbort) ltAbort.abort();
  document.getElementById('ltStartBtn').classList.remove('hidden');
  document.getElementById('ltStopBtn').classList.add('hidden');
}

function updateLtDisplay() {
  const elapsed = (performance.now() - ltStats.startTime) / 1000;
  const avgLat = ltStats.latencies.length ? (ltStats.latencies.reduce((sum, val) => sum + val, 0) / ltStats.latencies.length).toFixed(0) : 0;
  const rps = elapsed > 0 ? (ltStats.sent / elapsed).toFixed(1) : 0;
  document.getElementById('ltSent').textContent = ltStats.sent;
  document.getElementById('ltOk').textContent = ltStats.ok;
  document.getElementById('ltFail').textContent = ltStats.fail;
  document.getElementById('ltAvg').textContent = avgLat;
  document.getElementById('ltRps').textContent = rps;
  document.getElementById('ltElapsed').textContent = `${elapsed.toFixed(1)}s`;
}

async function loadLtGatewayMetrics() {
  const result = await apiFetch(serviceUrl('gateway', '/debug/metrics'));
  showResponse('ltGatewayMetrics', result);
}

function updateDispatchStatus(text) {
  const el = document.getElementById('dispatchViewStatus');
  if (el) el.textContent = text;
}

function setDispatchMetric(id, value) {
  const el = document.getElementById(id);
  if (el) el.textContent = value;
}

function formatTimeAgo(value) {
  if (!value) return 'never';
  const diffMs = Date.now() - new Date(value).getTime();
  if (Number.isNaN(diffMs)) return 'unknown';
  const seconds = Math.max(0, Math.round(diffMs / 1000));
  if (seconds < 60) return `${seconds}s ago`;
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) return `${minutes}m ago`;
  const hours = Math.round(minutes / 60);
  return `${hours}h ago`;
}

function updateDispatchChart(point) {
  dispatchView.chart.push(point);
  if (dispatchView.chart.length > 30) dispatchView.chart.shift();
  drawSimpleChart('dispatchViewChart', [
    { name: 'Open', color: '#00b894', values: dispatchView.chart.map(entry => entry.open) },
    { name: 'Claimed', color: '#fdcb6e', values: dispatchView.chart.map(entry => entry.claimed) },
    { name: 'Submitted', color: '#74b9ff', values: dispatchView.chart.map(entry => entry.submitted) },
    { name: 'Active Workers', color: '#a29bfe', values: dispatchView.chart.map(entry => entry.activeWorkers) },
  ]);
}

function renderDispatchWorkers(workers, tasksByWorker) {
  const el = document.getElementById('dispatchWorkersList');
  if (!workers.length) {
    el.innerHTML = '<p class="helper-text">No active workers found inside the dispatcher activity window.</p>';
    return;
  }

  const sorted = [...workers].sort((left, right) => {
    const leftLoad = (left.claimedTasks || 0) + (left.submittedTasks || 0);
    const rightLoad = (right.claimedTasks || 0) + (right.submittedTasks || 0);
    if (rightLoad !== leftLoad) return rightLoad - leftLoad;
    const leftBeat = left.lastHeartbeatAt ? new Date(left.lastHeartbeatAt).getTime() : 0;
    const rightBeat = right.lastHeartbeatAt ? new Date(right.lastHeartbeatAt).getTime() : 0;
    return rightBeat - leftBeat;
  });

  el.innerHTML = sorted.map(worker => {
    const tasks = tasksByWorker[worker.id] || [];
    const inFlight = tasks.filter(task => task.status === 'claimed' || task.status === 'submitted').length;
    const latestTask = tasks.slice().sort((left, right) => new Date(right.updatedAt).getTime() - new Date(left.updatedAt).getTime())[0];
    return `
      <div class="task-item dispatch-activity-item">
        <div style="flex:1;min-width:0;">
          <div class="task-title">${worker.email}</div>
          <div class="task-meta">${worker.id.substring(0, 8)}... | last heartbeat ${worker.lastHeartbeatAt ? new Date(worker.lastHeartbeatAt).toLocaleTimeString() : 'never'} (${formatTimeAgo(worker.lastHeartbeatAt)})</div>
          <div class="dispatch-worker-summary">
            <div class="dispatch-mini-stat"><div class="value">${worker.claimedTasks || 0}</div><div class="label">Claimed</div></div>
            <div class="dispatch-mini-stat"><div class="value">${worker.submittedTasks || 0}</div><div class="label">Submitted</div></div>
            <div class="dispatch-mini-stat"><div class="value">${inFlight}</div><div class="label">In Flight</div></div>
          </div>
          ${latestTask ? `<div class="task-meta">Latest task: ${latestTask.title} · ${latestTask.status} · updated ${new Date(latestTask.updatedAt).toLocaleTimeString()}</div>` : '<div class="task-meta">No claimed or completed tasks observed yet.</div>'}
        </div>
        <div>
          <span class="task-status ${(worker.claimedTasks || 0) > 0 ? 'claimed' : 'open'}">${(worker.claimedTasks || 0) > 0 ? 'busy' : 'idle'}</span>
        </div>
      </div>
    `;
  }).join('');
}

function renderDispatchActivity(items) {
  const el = document.getElementById('dispatchActivityList');
  if (!items.length) {
    el.innerHTML = '<p class="helper-text">No recent worker assignment activity available yet.</p>';
    return;
  }

  el.innerHTML = items.map(item => `
    <div class="task-item dispatch-activity-item">
      <div style="flex:1;min-width:0;">
        <div class="task-title">${item.task.title}</div>
        <div class="task-meta">${item.task.id.substring(0, 8)}... | worker ${item.worker.email}</div>
        <div class="task-meta">Status: ${item.task.status} | updated ${new Date(item.task.updatedAt).toLocaleString()} (${formatTimeAgo(item.task.updatedAt)})</div>
        ${item.task.claimDeadline ? `<div class="task-meta">Lease deadline: ${new Date(item.task.claimDeadline).toLocaleTimeString()}</div>` : ''}
        ${item.task.resultText ? `<div class="task-meta" style="color:var(--info)">Result: ${item.task.resultText}</div>` : ''}
      </div>
      <div>
        <span class="task-status ${item.task.status}">${item.task.status}</span>
      </div>
    </div>
  `).join('');
}

async function refreshDispatchView() {
  updateDispatchStatus('Refreshing dispatch view...');
  const [metricsResult, workersResult] = await Promise.all([
    apiFetch(serviceUrl('task', '/debug/metrics')),
    apiFetch(apiUrl('/v1/demo/workers')),
  ]);

  const taskMetrics = metricsResult.json && metricsResult.json.storeState ? metricsResult.json.storeState : null;
  const workers = workersResult.json && workersResult.json.workers ? workersResult.json.workers : [];
  const detailResults = await Promise.all(workers.map(worker => apiFetch(apiUrl(`/v1/demo/workers/${worker.id}`))));

  const tasksByWorker = {};
  const activity = [];
  detailResults.forEach(result => {
    if (!result.json || !result.json.worker) return;
    const worker = result.json.worker;
    const tasks = result.json.tasks || [];
    tasksByWorker[worker.id] = tasks;
    tasks.forEach(task => {
      activity.push({ worker, task });
    });
  });

  const sortedActivity = activity
    .filter(entry => entry.task.status === 'claimed' || entry.task.status === 'submitted' || entry.task.status === 'approved' || entry.task.status === 'rejected')
    .sort((left, right) => new Date(right.task.updatedAt).getTime() - new Date(left.task.updatedAt).getTime())
    .slice(0, 12);

  const busyWorkers = workers.filter(worker => (worker.claimedTasks || 0) > 0).length;
  const idleWorkers = Math.max(workers.length - busyWorkers, 0);

  setDispatchMetric('dispatchMetricOpen', taskMetrics ? taskMetrics.openTasks : 0);
  setDispatchMetric('dispatchMetricClaimed', taskMetrics ? taskMetrics.claimedTasks : 0);
  setDispatchMetric('dispatchMetricSubmitted', taskMetrics ? taskMetrics.submittedTasks : 0);
  setDispatchMetric('dispatchMetricActiveWorkers', workers.length);
  setDispatchMetric('dispatchMetricIdleWorkers', idleWorkers);
  setDispatchMetric('dispatchMetricBusyWorkers', busyWorkers);

  renderDispatchWorkers(workers, tasksByWorker);
  renderDispatchActivity(sortedActivity);
  updateDispatchChart({
    open: taskMetrics ? taskMetrics.openTasks : 0,
    claimed: taskMetrics ? taskMetrics.claimedTasks : 0,
    submitted: taskMetrics ? taskMetrics.submittedTasks : 0,
    activeWorkers: workers.length,
  });

  const detailsOK = detailResults.filter(result => result.status < 300).length;
  const summaryResult = {
    status: metricsResult.status >= 400 ? metricsResult.status : workersResult.status,
    elapsed: `${parseInt(metricsResult.elapsed || 0, 10) + parseInt(workersResult.elapsed || 0, 10)}`,
    headers: metricsResult.headers,
    request: { method: 'GET', url: 'dispatch-view://aggregate', headers: {}, body: null },
    json: {
      taskStoreState: taskMetrics,
      activeWorkers: workers.length,
      workerDetailsLoaded: `${detailsOK}/${detailResults.length}`,
      recentActivity: sortedActivity.map(item => ({
        workerEmail: item.worker.email,
        taskId: item.task.id,
        taskStatus: item.task.status,
        updatedAt: item.task.updatedAt,
      })),
    },
    body: '',
  };
  showResponse('dispatchResponse', summaryResult);

  if (taskMetrics || workers.length) {
    updateDispatchStatus(`Dispatch snapshot updated: ${workers.length} active workers, ${taskMetrics ? taskMetrics.openTasks : 0} open tasks, ${sortedActivity.length} recent assignment events shown.`);
  } else {
    updateDispatchStatus('Dispatch snapshot loaded, but no active workers or task metrics were available.');
  }
}

function startDispatchAutoRefresh() {
  if (dispatchView.timer) return;
  refreshDispatchView();
  dispatchView.timer = setInterval(refreshDispatchView, 5000);
  document.getElementById('dispatchAutoStart').classList.add('hidden');
  document.getElementById('dispatchAutoStop').classList.remove('hidden');
}

function stopDispatchAutoRefresh() {
  clearInterval(dispatchView.timer);
  dispatchView.timer = null;
  document.getElementById('dispatchAutoStart').classList.remove('hidden');
  document.getElementById('dispatchAutoStop').classList.add('hidden');
  updateDispatchStatus('Dispatch auto refresh stopped.');
}

function countByStatus(tasks) {
  return tasks.reduce((acc, task) => {
    acc[task.status] = (acc[task.status] || 0) + 1;
    return acc;
  }, { open: 0, claimed: 0, submitted: 0, approved: 0, rejected: 0 });
}

async function ensureDemoSession(role, label) {
  const email = `${label}@syncrowd.local`;
  if (sessions[email]) return sessions[email];
  let result = await apiFetch(apiUrl(`/v1/${role}s/register`), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password: DEMO_PASSWORD }),
  });
  if (result.status === 409) {
    result = await apiFetch(apiUrl(`/v1/${role}s/login`), {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email, password: DEMO_PASSWORD }),
    });
  }
  if (!result.json || !result.json.token) {
    throw new Error(result.body || `failed to prepare ${role} demo session`);
  }
  saveSession(result.json.user.email, result.json);
  return result.json;
}

function updateRequesterEmulatorStatus(text) {
  document.getElementById('requesterEmulatorStatus').textContent = text;
}

function updateWorkerEmulatorStatus(text) {
  document.getElementById('workerEmulatorStatus').textContent = text;
}

function setWorkerEmulatorControls(running) {
  document.getElementById('workerEmulatorStart').classList.toggle('hidden', running);
  document.getElementById('workerEmulatorStop').classList.toggle('hidden', !running);
}

function workerEmulatorResultText(session, task, cycle) {
  return `${session.user.email} auto-completed ${task.id} on cycle ${cycle}`;
}

async function workerEmulatorClaimAndSubmit(session, task) {
  const claimResult = await apiFetch(apiUrl(`/v1/worker/tasks/${task.id}/claim`), {
    method: 'POST',
    headers: authHeaders(session),
    body: '{}',
  });

  if (claimResult.status >= 300) {
    if (claimResult.status !== 409) showResponse('workerEmulatorResponse', claimResult);
    return false;
  }

  showResponse('workerEmulatorResponse', claimResult);
  await sendHeartbeat(session);
  await new Promise(resolve => setTimeout(resolve, WORKER_EMULATOR_DELAY_MS));

  if (!workerEmulator.running) return true;

  const submitResult = await apiFetch(apiUrl(`/v1/worker/tasks/${task.id}/submit`), {
    method: 'POST',
    headers: authHeaders(session),
    body: JSON.stringify({ resultText: workerEmulatorResultText(session, task, workerEmulator.cycle) }),
  });
  showResponse('workerEmulatorResponse', submitResult);
  if (submitResult.status >= 300) return false;

  await sendHeartbeat(session);
  return true;
}

async function workerEmulatorLoop(session) {
  while (workerEmulator.running) {
    workerEmulator.cycle += 1;
    const heartbeatResult = await sendHeartbeat(session);
    if (!heartbeatResult || heartbeatResult.status >= 300) {
      if (heartbeatResult) showResponse('workerEmulatorResponse', heartbeatResult);
      updateWorkerEmulatorStatus(`Worker emulator heartbeat failed for ${session.user.email}.`);
      await new Promise(resolve => setTimeout(resolve, 1000));
      continue;
    }

    const openTasksResult = await apiFetch(apiUrl('/v1/worker/tasks/open'), { headers: authHeaders(session) });
    if (openTasksResult.status >= 300) {
      showResponse('workerEmulatorResponse', openTasksResult);
      updateWorkerEmulatorStatus(`Worker emulator could not list open tasks for ${session.user.email}.`);
      await new Promise(resolve => setTimeout(resolve, 1000));
      continue;
    }

    const tasks = openTasksResult.json && openTasksResult.json.tasks ? openTasksResult.json.tasks : [];
    if (!tasks.length) {
      await new Promise(resolve => setTimeout(resolve, 1000));
      continue;
    }

    const claimed = await workerEmulatorClaimAndSubmit(session, tasks[0]);
    if (claimed) {
      updateWorkerEmulatorStatus(`Worker emulator running with ${workerEmulator.sessions.length} built-in workers. Last completion by ${session.user.email}.`);
      await refreshWorkerEmulator();
      continue;
    }

    await new Promise(resolve => setTimeout(resolve, 250));
  }
}

async function ensureBuiltInWorkerSessions() {
  const sessionsList = [];
  for (const label of BUILT_IN_WORKERS) {
    const session = await ensureDemoSession('worker', label);
    sessionsList.push(session);
  }
  workerEmulator.sessions = sessionsList;
  workerEmulator.workers = sessionsList.map(session => session.user);
  updateRaceSelects();
  updateSecuritySelects();
  return sessionsList;
}

async function fetchRequesterTasks(session = requesterEmulator.session) {
  if (!session) return null;
  const result = await apiFetch(apiUrl('/v1/tasks/mine'), { headers: authHeaders(session) });
  if (result.json && result.json.tasks) return { result, tasks: result.json.tasks };
  return { result, tasks: [] };
}

function renderRequesterEmulatorTasks(tasks) {
  const list = document.getElementById('requesterEmulatorTasks');
  if (!tasks.length) {
    list.innerHTML = '<p class="helper-text">No tasks created by the requester emulator yet.</p>';
    return;
  }
  list.innerHTML = tasks.slice(0, 8).map(task => `
    <div class="task-item">
      <div style="flex:1">
        <div class="task-title">${task.title}</div>
        <div class="task-meta">${task.id.substring(0, 8)}... | ${task.payload}</div>
      </div>
      <span class="task-status ${task.status}">${task.status}</span>
    </div>
  `).join('');
}

function updateRequesterEmulatorMetrics(tasks) {
  const counts = countByStatus(tasks);
  document.getElementById('reMetricTotal').textContent = tasks.length;
  document.getElementById('reMetricOpen').textContent = counts.open || 0;
  document.getElementById('reMetricClaimed').textContent = counts.claimed || 0;
  document.getElementById('reMetricSubmitted').textContent = counts.submitted || 0;
  document.getElementById('reMetricClosed').textContent = (counts.approved || 0) + (counts.rejected || 0);
  requesterEmulator.chart.push({
    t: requesterEmulator.chart.length,
    open: counts.open || 0,
    claimed: counts.claimed || 0,
    submitted: counts.submitted || 0,
    closed: (counts.approved || 0) + (counts.rejected || 0),
  });
  if (requesterEmulator.chart.length > 30) requesterEmulator.chart.shift();
  drawSimpleChart('requesterEmulatorChart', [
    { name: 'Open', color: '#00b894', values: requesterEmulator.chart.map(point => point.open) },
    { name: 'Claimed', color: '#fdcb6e', values: requesterEmulator.chart.map(point => point.claimed) },
    { name: 'Submitted', color: '#74b9ff', values: requesterEmulator.chart.map(point => point.submitted) },
    { name: 'Closed', color: '#e17055', values: requesterEmulator.chart.map(point => point.closed) },
  ]);
}

async function refreshRequesterEmulatorState() {
  if (!requesterEmulator.session) {
    renderRequesterEmulatorTasks([]);
    drawSimpleChart('requesterEmulatorChart', []);
    return;
  }
  const data = await fetchRequesterTasks(requesterEmulator.session);
  if (!data) return;
  updateRequesterEmulatorMetrics(data.tasks);
  renderRequesterEmulatorTasks(data.tasks);
  showResponse('requesterEmulatorResponse', data.result);
}

async function createRequesterEmulatorTask() {
  requesterEmulator.sequence += 1;
  const prefix = document.getElementById('requesterEmulatorPrefix').value.trim() || 'Auto Task';
  const payload = `payload-${Date.now()}-${Math.random().toString(16).slice(2, 8)}`;
  const result = await apiFetch(apiUrl('/v1/tasks'), {
    method: 'POST',
    headers: authHeaders(requesterEmulator.session),
    body: JSON.stringify({ title: `${prefix} ${requesterEmulator.sequence}`, payload }),
  });
  showResponse('requesterEmulatorResponse', result);
  if (result.status >= 400) updateRequesterEmulatorStatus(`Requester emulator error: ${result.status}`);
}

async function startRequesterEmulator() {
  if (requesterEmulator.running) return;
  try {
    requesterEmulator.session = await ensureDemoSession('requester', 'requester-emulator');
  } catch (error) {
    updateRequesterEmulatorStatus(error.message);
    return;
  }
  requesterEmulator.running = true;
  requesterEmulator.chart = [];
  activateSession(requesterEmulator.session.user.email);
  const interval = Math.max(500, parseInt(document.getElementById('requesterEmulatorInterval').value, 10) || 1500);
  updateRequesterEmulatorStatus(`Requester emulator running as ${requesterEmulator.session.user.email} every ${interval}ms.`);
  document.getElementById('requesterEmulatorStart').classList.add('hidden');
  document.getElementById('requesterEmulatorStop').classList.remove('hidden');
  await refreshRequesterEmulatorState();
  await createRequesterEmulatorTask();
  requesterEmulator.createTimer = setInterval(createRequesterEmulatorTask, interval);
  requesterEmulator.pollTimer = setInterval(refreshRequesterEmulatorState, 1000);
}

function stopRequesterEmulator() {
  requesterEmulator.running = false;
  clearInterval(requesterEmulator.createTimer);
  clearInterval(requesterEmulator.pollTimer);
  requesterEmulator.createTimer = null;
  requesterEmulator.pollTimer = null;
  updateRequesterEmulatorStatus('Requester emulator stopped.');
  document.getElementById('requesterEmulatorStart').classList.remove('hidden');
  document.getElementById('requesterEmulatorStop').classList.add('hidden');
}

async function refreshWorkerEmulator() {
  const result = await apiFetch(apiUrl('/v1/demo/workers'));
  showResponse('workerEmulatorResponse', result);
  const workers = result.json && result.json.workers ? result.json.workers : [];
  const el = document.getElementById('workerEmulatorList');
  if (!workers.length) {
    const builtIns = workerEmulator.sessions.length
      ? `<div class="helper-text">Built-in workers ready: ${workerEmulator.sessions.map(session => session.user.email).join(', ')}</div>`
      : '';
    el.innerHTML = `${builtIns}<p class="helper-text">No active workers yet. Start the emulator or send a heartbeat from a worker session.</p>`;
    document.getElementById('workerEmulatorDetails').innerHTML = '<div class="empty-state">Select a worker to inspect its tasks.</div>';
    return;
  }
  const builtInIDs = new Set(workerEmulator.workers.map(worker => worker.id));
  el.innerHTML = workers.map(worker => `
    <div class="task-item clickable ${selectedWorkerId === worker.id ? 'active-item' : ''}" onclick="inspectWorker('${worker.id}')">
      <div>
        <div class="task-title">${worker.email}${builtInIDs.has(worker.id) ? ' <span class="role-badge role-worker">built-in</span>' : ''}</div>
        <div class="task-meta">${worker.id.substring(0, 8)}... | heartbeat ${worker.lastHeartbeatAt ? new Date(worker.lastHeartbeatAt).toLocaleTimeString() : 'never'}</div>
      </div>
      <div style="text-align:right;">
        <div class="task-meta">claimed: ${worker.claimedTasks}</div>
        <div class="task-meta">submitted: ${worker.submittedTasks}</div>
      </div>
    </div>
  `).join('');
  if (selectedWorkerId && workers.some(worker => worker.id === selectedWorkerId)) {
    inspectWorker(selectedWorkerId);
  }
}

async function startWorkerEmulator() {
  if (workerEmulator.running) return;
  try {
    await ensureBuiltInWorkerSessions();
  } catch (error) {
    updateWorkerEmulatorStatus(error.message);
    return;
  }

  workerEmulator.running = true;
  workerEmulator.cycle = 0;
  activateSession(workerEmulator.sessions[0].user.email);
  setWorkerEmulatorControls(true);
  updateWorkerEmulatorStatus(`Worker emulator running with ${workerEmulator.sessions.length} built-in workers. Each claimed task is auto-submitted after ${WORKER_EMULATOR_DELAY_MS / 1000} seconds.`);

  for (const session of workerEmulator.sessions) {
    await sendHeartbeat(session);
  }
  await refreshWorkerEmulator();

  workerEmulator.loops = workerEmulator.sessions.map(session => workerEmulatorLoop(session));
  workerEmulator.refreshTimer = setInterval(refreshWorkerEmulator, 2000);
}

function stopWorkerEmulator() {
  workerEmulator.running = false;
  clearInterval(workerEmulator.refreshTimer);
  workerEmulator.refreshTimer = null;
  workerEmulator.loops = [];
  setWorkerEmulatorControls(false);
  updateWorkerEmulatorStatus('Worker emulator stopped. Built-in workers remain available for restart.');
}

async function inspectWorker(workerId) {
  selectedWorkerId = workerId;
  const result = await apiFetch(apiUrl(`/v1/demo/workers/${workerId}`));
  showResponse('workerEmulatorResponse', result);
  document.querySelectorAll('#workerEmulatorList .task-item').forEach(item => item.classList.remove('active-item'));
  const panel = document.getElementById('workerEmulatorDetails');
  if (!result.json || !result.json.worker) {
    panel.innerHTML = '<div class="empty-state">Worker details unavailable.</div>';
    return;
  }
  const worker = result.json.worker;
  const tasks = result.json.tasks || [];
  panel.innerHTML = `
    <div class="session-info">Inspecting <strong>${worker.email}</strong> (${worker.id})</div>
    ${tasks.length ? tasks.map(task => `
      <div class="task-item">
        <div style="flex:1">
          <div class="task-title">${task.title}</div>
          <div class="task-meta">Payload: ${task.payload}</div>
          <div class="task-meta">Updated: ${new Date(task.updatedAt).toLocaleString()}</div>
          ${task.resultText ? `<div class="task-meta" style="color:var(--info)">Result: ${task.resultText}</div>` : ''}
        </div>
        <span class="task-status ${task.status}">${task.status}</span>
      </div>
    `).join('') : '<p class="helper-text">This worker has no claimed or completed tasks yet.</p>'}
  `;
}

function drawSimpleChart(canvasId, seriesList) {
  const canvas = document.getElementById(canvasId);
  if (!canvas) return;
  const ctx = canvas.getContext('2d');
  const dpr = window.devicePixelRatio || 1;
  const rect = canvas.getBoundingClientRect();
  if (!rect.width || !rect.height) return;
  canvas.width = rect.width * dpr;
  canvas.height = rect.height * dpr;
  ctx.setTransform(1, 0, 0, 1, 0, 0);
  ctx.scale(dpr, dpr);
  const w = rect.width;
  const h = rect.height;
  ctx.clearRect(0, 0, w, h);
  const values = seriesList.flatMap(series => series.values || []);
  if (!values.length) return;
  const maxVal = Math.max(...values, 1);
  const padding = { top: 10, right: 12, bottom: 24, left: 34 };
  const plotW = w - padding.left - padding.right;
  const plotH = h - padding.top - padding.bottom;
  ctx.strokeStyle = '#2e3348';
  ctx.lineWidth = 1;
  for (let i = 0; i <= 4; i++) {
    const y = padding.top + (plotH / 4) * i;
    ctx.beginPath();
    ctx.moveTo(padding.left, y);
    ctx.lineTo(w - padding.right, y);
    ctx.stroke();
    ctx.fillStyle = '#8b8fa7';
    ctx.font = '10px sans-serif';
    ctx.textAlign = 'right';
    ctx.fillText(Math.round(maxVal - (maxVal / 4) * i), padding.left - 4, y + 3);
  }
  seriesList.forEach(series => {
    if (!series.values.length) return;
    ctx.beginPath();
    ctx.strokeStyle = series.color;
    ctx.lineWidth = 2;
    series.values.forEach((value, index) => {
      const denominator = Math.max(series.values.length - 1, 1);
      const x = padding.left + (index / denominator) * plotW;
      const y = padding.top + plotH - (value / maxVal) * plotH;
      if (index === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y);
    });
    ctx.stroke();
  });
}

async function checkHealth() {
  try {
    const resp = await fetch(apiUrl('/healthz'));
    const dot = document.getElementById('healthDot');
    const label = document.getElementById('healthLabel');
    if (resp.ok) {
      dot.className = 'status-dot on';
      label.textContent = 'Gateway online';
    } else {
      dot.className = 'status-dot off';
      label.textContent = 'Gateway error';
    }
  } catch (error) {
    document.getElementById('healthDot').className = 'status-dot off';
    document.getElementById('healthLabel').textContent = 'Gateway offline';
  }
}

window.addEventListener('resize', () => {
  drawSimpleChart('ltChart', [{ name: 'Req/s', color: '#6c5ce7', values: ltChartData }]);
  drawSimpleChart('requesterEmulatorChart', [
    { name: 'Open', color: '#00b894', values: requesterEmulator.chart.map(point => point.open) },
    { name: 'Claimed', color: '#fdcb6e', values: requesterEmulator.chart.map(point => point.claimed) },
    { name: 'Submitted', color: '#74b9ff', values: requesterEmulator.chart.map(point => point.submitted) },
    { name: 'Closed', color: '#e17055', values: requesterEmulator.chart.map(point => point.closed) },
  ]);
  drawSimpleChart('dispatchViewChart', [
    { name: 'Open', color: '#00b894', values: dispatchView.chart.map(point => point.open) },
    { name: 'Claimed', color: '#fdcb6e', values: dispatchView.chart.map(point => point.claimed) },
    { name: 'Submitted', color: '#74b9ff', values: dispatchView.chart.map(point => point.submitted) },
    { name: 'Active Workers', color: '#a29bfe', values: dispatchView.chart.map(point => point.activeWorkers) },
  ]);
});

loadSessions();
updateSessionDisplays();
ensureBuiltInWorkerSessions().then(() => refreshWorkerEmulator()).catch(() => {
  updateWorkerEmulatorStatus('Built-in worker sessions will be prepared when the emulator starts.');
});
checkHealth();
setInterval(checkHealth, 10000);
