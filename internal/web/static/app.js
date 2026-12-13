(() => {
  const $ = (id) => document.getElementById(id);

  // MouseEvent mask constants
  const MOUSE_MOVE = 0, MOUSE_DOWN = 1, MOUSE_UP = 2, MOUSE_WHEEL = 3;
  const BTN_LEFT = 0x01, BTN_RIGHT = 0x02, BTN_MIDDLE = 0x04;

  // Browser KeyboardEvent.key -> ControlKey enum
  const CONTROL_KEY_MAP = {
    Alt: 1, Backspace: 2, CapsLock: 3, Control: 4, Delete: 5,
    ArrowDown: 6, End: 7, Escape: 8,
    F1: 9, F10: 10, F11: 11, F12: 12, F2: 13, F3: 14, F4: 15, F5: 16, F6: 17, F7: 18, F8: 19, F9: 20,
    Home: 21, ArrowLeft: 22, Meta: 23, PageDown: 25, PageUp: 26,
    Enter: 27, ArrowRight: 28, Shift: 29, " ": 30, Tab: 31, ArrowUp: 32,
    Pause: 46, PrintScreen: 57, Insert: 58, ScrollLock: 62, NumLock: 63,
  };

  let ws = null;
  let connected = false;
  let activeView = "home"; // "home" or "session"
  let activeDevTab = "recents"; // "recents", "favorites", "lan"
  let localPassword = "";
  let showPass = false;
  let fitCanvas = true;
  let currentPath = "";
  let remoteDisplays = [];
  let displayOffsetX = 0;
  let displayOffsetY = 0;
  let remoteWidth = 1280;
  let remoteHeight = 720;
  let activeCodecName = "";
  let frameCount = 0;
  let lastFpsTick = performance.now();
  let lastRtt = null;
  let pingTimer = null;
  let unreadChats = 0;
  let openDrawerAfterConnect = null;

  let cachedRecents = [];
  let cachedLanPeers = [];
  let cachedSettings = {
    theme: "dark", fps: 20, jpegQuality: 65, softwareVideo: false, secureDirect: true,
    permissions: { allowKeyboard: true, allowClipboard: true, allowFileTransfer: true },
    rendezvousServer: "", relayServer: "", serverPublicKey: "",
  };
  let settingsInitialized = false;

  const canvas = $("remoteCanvas");
  const ctx = canvas.getContext("2d", { alpha: false }) || canvas.getContext("2d");
  canvas.classList.add("fit");

  // --- Suppress browser/webview inherited menus, drag navigation, and reload shortcuts ---
  document.addEventListener("contextmenu", (e) => {
    const t = e.target;
    if (t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA")) return;
    e.preventDefault();
  });
  document.addEventListener("dragover", (e) => e.preventDefault());
  document.addEventListener("drop", (e) => e.preventDefault());
  window.addEventListener("keydown", (e) => {
    if (connected && activeView === "session") return;
    if (e.key === "F5" || ((e.ctrlKey || e.metaKey) && ["r", "p", "s", "u"].includes(e.key.toLowerCase()))) {
      e.preventDefault();
    }
  });

  // --- Native OS Clipboard Bridge (avoids browser clipboard permission popups) ---
  async function writeLocalClipboard(text) {
    try {
      await fetch("/api/local/clipboard", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ text }),
      });
      return true;
    } catch (_) {
      return false;
    }
  }
  async function readLocalClipboard() {
    try {
      const res = await fetch("/api/local/clipboard");
      if (!res.ok) return "";
      const data = await res.json();
      return data.text || "";
    } catch (_) {
      return "";
    }
  }

  // --- Custom In-App Confirm & Prompt Dialogs (zero browser confirm/prompt popups) ---
  let dialogResolver = null;
  function closeDialog(result) {
    $("dialogModal").classList.add("hidden");
    const r = dialogResolver;
    dialogResolver = null;
    if (r) r(result);
  }
  $("dialogCloseBtn").onclick = () => closeDialog(null);
  $("dialogCancelBtn").onclick = () => closeDialog(null);
  $("dialogOkBtn").onclick = () => {
    const isPrompt = !$("dialogInputWrap").classList.contains("hidden");
    closeDialog(isPrompt ? $("dialogInput").value : true);
  };
  $("dialogInput").onkeydown = (e) => {
    if (e.key === "Enter") $("dialogOkBtn").click();
    if (e.key === "Escape") closeDialog(null);
  };

  function appConfirm(title, message, okLabel = "Confirmar") {
    return new Promise((resolve) => {
      dialogResolver = resolve;
      $("dialogTitle").textContent = title;
      $("dialogMessage").textContent = message;
      $("dialogInputWrap").classList.add("hidden");
      $("dialogOkBtn").textContent = okLabel;
      $("dialogModal").classList.remove("hidden");
      setTimeout(() => $("dialogOkBtn").focus(), 30);
    });
  }

  function appPrompt(title, message, placeholder = "") {
    return new Promise((resolve) => {
      dialogResolver = resolve;
      $("dialogTitle").textContent = title;
      $("dialogMessage").textContent = message;
      $("dialogInput").value = "";
      $("dialogInput").placeholder = placeholder;
      $("dialogInputWrap").classList.remove("hidden");
      $("dialogOkBtn").textContent = "OK";
      $("dialogModal").classList.remove("hidden");
      setTimeout(() => $("dialogInput").focus(), 30);
    });
  }

  // --- Toast Helper ---
  let toastTimer = null;
  function showToast(msg) {
    const t = $("toast");
    t.textContent = msg;
    t.classList.remove("hidden");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => t.classList.add("hidden"), 2800);
  }

  // --- Format 9-digit ID ("182 028 078") ---
  function formatID(id) {
    if (!id) return "--- --- ---";
    const clean = String(id).replace(/\s+/g, "");
    if (/^\d{9}$/.test(clean)) {
      return `${clean.slice(0, 3)} ${clean.slice(3, 6)} ${clean.slice(6, 9)}`;
    }
    return clean;
  }

  // --- Theme ---
  function applyTheme(theme) {
    const t = theme === "light" ? "light" : "dark";
    document.documentElement.setAttribute("data-theme", t);
    $("themeToggleBtn").textContent = t === "dark" ? "☀" : "🌙";
    $("setTheme").value = t;
  }

  $("themeToggleBtn").onclick = async () => {
    const nextTheme = document.documentElement.getAttribute("data-theme") === "dark" ? "light" : "dark";
    applyTheme(nextTheme);
    cachedSettings.theme = nextTheme;
    await saveSettingsToServer(cachedSettings);
  };

  // --- Window Tabs (Início / Sessão Remota) ---
  function switchWindowView(view) {
    activeView = view;
    $("homeView").classList.toggle("hidden", view !== "home");
    $("sessionView").classList.toggle("hidden", view !== "session");
    $("tabHomeBtn").classList.toggle("active", view === "home");
    $("tabSessionBtn").classList.toggle("active", view === "session");
    if (view === "session") canvas.focus();
  }

  $("tabHomeBtn").onclick = () => switchWindowView("home");
  $("tabSessionBtn").onclick = (e) => {
    if (e.target === $("tabSessionClose")) return;
    if (connected) switchWindowView("session");
  };
  $("tabSessionClose").onclick = (e) => {
    e.stopPropagation();
    disconnectRemote();
  };

  // --- Status & Polling ---
  async function refreshStatus() {
    try {
      const res = await fetch("/api/status");
      const data = await res.json();

      if (data.version) {
        $("appVersion").textContent = data.version;
        $("aboutVerBadge").textContent = data.version;
      }
      if (data.update) renderUpdateBanner(data.update);
      if (data.publicKey) $("aboutPubKey").textContent = data.publicKey;

      if (data.hostActive) {
        $("localIdRaw").textContent = data.id || "";
        $("localIdFormatted").textContent = formatID(data.id);
        localPassword = data.password || "";
        $("localPassDisplay").textContent = showPass ? localPassword : "••••••••";
        $("localDirectCode").textContent = data.directAddr || ":21118";

        const pill = $("fixedPassPill");
        if (data.hasFixedPassword) {
          pill.textContent = data.passwordMode === "permanent" ? "Somente senha fixa" : "Senha fixa ativa";
          pill.className = "pill ok";
        } else {
          pill.textContent = "Sem senha fixa";
          pill.className = "pill muted";
        }

        if (data.rendezvousOnline) {
          $("statusDot").className = "dot online";
          $("statusText").textContent = "Pronto";
          $("statusSub").textContent = `Online por ID • ${data.rendezvous || "rede pública"}`;
        } else {
          $("statusDot").className = "dot online";
          $("statusText").textContent = "Pronto (LAN / Direto)";
          $("statusSub").textContent = `Conectando à rede pública (${data.rendezvous || "padrão"})...`;
        }

        renderIncomingSessions(data.activeSessions || [], data.hostChats || []);
      }

      if (data.settings) {
        cachedSettings = data.settings;
        if (!settingsInitialized) {
          settingsInitialized = true;
          applyTheme(cachedSettings.theme);
          populateSettingsModal(cachedSettings, data.passwordMode || "both");
        }
      }

      cachedRecents = data.recents || [];
      cachedLanPeers = data.lanPeers || [];
      renderPeersGrid();
    } catch (_) {}
  }

  function renderIncomingSessions(sessions, chats) {
    const box = $("incomingBox");
    if (!sessions.length) {
      box.classList.add("hidden");
      return;
    }
    box.classList.remove("hidden");
    $("incomingCount").textContent = String(sessions.length);

    const list = $("incomingList");
    list.innerHTML = "";
    for (const s of sessions) {
      const row = document.createElement("div");
      row.className = "incoming-item";
      row.innerHTML = `<div class="incoming-meta" title="${esc(s.remoteAddr)}">${s.encrypted ? "🔒 " : ""}${esc(s.peerName || s.remoteAddr)}</div>`;
      const btn = document.createElement("button");
      btn.className = "btn small danger";
      btn.textContent = "Desconectar";
      btn.onclick = async () => {
        await fetch("/api/host/disconnect", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ sessionId: s.id }),
        });
        refreshStatus();
      };
      row.appendChild(btn);
      list.appendChild(row);
    }

    const log = $("hostChatLog");
    log.innerHTML = "";
    for (const c of chats) {
      const div = document.createElement("div");
      div.className = "chat-msg";
      div.innerHTML = `<span class="ts">${esc(c.time)}</span><span class="who">${esc(c.from)}:</span>${esc(c.text)}`;
      log.appendChild(div);
    }
    log.scrollTop = log.scrollHeight;
  }

  // --- Recents / Favorites / LAN Grid ---
  document.querySelectorAll(".dev-tab").forEach((btn) => {
    btn.onclick = () => {
      document.querySelectorAll(".dev-tab").forEach((x) => x.classList.remove("active"));
      btn.classList.add("active");
      activeDevTab = btn.dataset.devtab;
      $("lanRefreshBtn").classList.toggle("hidden", activeDevTab !== "lan");
      if (activeDevTab === "lan") probeLAN();
      renderPeersGrid();
    };
  });

  async function probeLAN() {
    try {
      const res = await fetch("/api/lan/probe", { method: "POST" });
      const data = await res.json();
      if (data.lanPeers) {
        cachedLanPeers = data.lanPeers;
        renderPeersGrid();
      }
    } catch (_) {}
  }
  $("lanRefreshBtn").onclick = () => { probeLAN(); showToast("Procurando dispositivos GoDesk na rede local..."); };

  function renderPeersGrid() {
    const grid = $("peersGrid");
    const empty = $("peersEmpty");
    grid.innerHTML = "";

    let items = [];
    if (activeDevTab === "recents") {
      items = cachedRecents.map((p) => ({ kind: "saved", ...p }));
    } else if (activeDevTab === "favorites") {
      items = cachedRecents.filter((p) => p.favorite).map((p) => ({ kind: "saved", ...p }));
    } else {
      items = cachedLanPeers.map((p) => ({
        kind: "lan",
        target: `${p.ip}:${p.directPort || 21118}`,
        hostname: p.hostname,
        platform: p.platform,
        lanId: p.id,
      }));
    }

    if (!items.length) {
      empty.classList.remove("hidden");
      $("peersEmptyText").textContent =
        activeDevTab === "favorites" ? "Nenhum favorito adicionado ainda. Clique na ★ de um dispositivo."
        : activeDevTab === "lan" ? "Nenhum outro GoDesk detectado na LAN (UDP 21119)."
        : "Nenhuma sessão recente. Digite um IP ou ID acima para começar.";
      return;
    }
    empty.classList.add("hidden");

    for (const p of items) {
      const card = document.createElement("div");
      card.className = "peer-card";

      const plat = (p.platform || "Windows").toLowerCase();
      const bannerCls = plat.includes("linux") ? "linux" : plat.includes("mac") ? "mac" : "";
      const osIcon = plat.includes("linux") ? "🐧" : plat.includes("mac") ? "🍎" : "🪟";

      const banner = document.createElement("div");
      banner.className = `peer-banner ${bannerCls}`;
      banner.innerHTML = `<span>${osIcon}</span><span class="peer-os-tag">${esc(p.platform || "Desktop")}</span>`;

      if (p.kind === "saved") {
        const fav = document.createElement("button");
        fav.className = `fav-btn ${p.favorite ? "active" : ""}`;
        fav.textContent = p.favorite ? "★" : "☆";
        fav.title = "Favoritar";
        fav.onclick = async (e) => {
          e.stopPropagation();
          await fetch("/api/peers/recent", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ action: "favorite", target: p.target }),
          });
          refreshStatus();
        };
        banner.appendChild(fav);
      }

      const body = document.createElement("div");
      body.className = "peer-card-body";
      const title = p.alias || p.hostname || p.target;
      const sub = p.lanId ? `${formatID(p.lanId)} • ${p.target}` : p.target;
      body.innerHTML = `<div class="peer-card-info"><div class="peer-card-name">${esc(title)}</div><div class="peer-card-id">${esc(sub)}</div></div>`;

      if (p.kind === "saved") {
        const del = document.createElement("button");
        del.className = "mini-icon peer-card-del";
        del.textContent = "🗑";
        del.title = "Remover dos recentes";
        del.onclick = async (e) => {
          e.stopPropagation();
          await fetch("/api/peers/recent", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ action: "delete", target: p.target }),
          });
          refreshStatus();
        };
        body.appendChild(del);
      }

      card.append(banner, body);
      card.onclick = () => {
        $("targetInput").value = p.target;
        if (p.password) {
          startConnection(p.target, p.password, Boolean(p.useRendezvous), cachedSettings.rendezvousServer, true, null);
        } else {
          openAuthModal(p.target, Boolean(p.useRendezvous), null);
        }
      };
      grid.appendChild(card);
    }
  }

  // --- Copy / Password Left Sidebar Controls ---
  $("togglePassBtn").onclick = () => {
    showPass = !showPass;
    $("localPassDisplay").textContent = showPass ? localPassword : "••••••••";
  };

  document.querySelectorAll("[data-copy]").forEach((btn) => {
    btn.onclick = async () => {
      const id = btn.dataset.copy;
      const val = id === "localPassRaw" ? localPassword : $(id).textContent;
      await writeLocalClipboard(val);
      showToast("Copiado para a área de transferência!");
    };
  });

  $("regenPassBtn").onclick = async () => {
    const res = await fetch("/api/host/password", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ regenerateTemp: true }),
    });
    if (res.ok) {
      const data = await res.json();
      localPassword = data.password;
      $("localPassDisplay").textContent = showPass ? localPassword : "••••••••";
      showToast("Nova senha temporária gerada!");
    }
  };

  $("hostChatSend").onclick = async () => {
    const inp = $("hostChatInput");
    const text = inp.value.trim();
    if (!text) return;
    inp.value = "";
    await fetch("/api/host/chat", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ text }),
    });
    refreshStatus();
  };
  $("hostChatInput").onkeydown = (e) => { if (e.key === "Enter") $("hostChatSend").click(); };

  // --- Connect Flow & Password Modal ---
  let pendingTarget = "";
  let pendingDrawer = null;

  function looksLikePeerID(str) {
    const c = str.replace(/\s+/g, "");
    return /^\d{6,12}$/.test(c);
  }

  function openAuthModal(target, useRv, openDrawer) {
    pendingTarget = target.trim();
    pendingDrawer = openDrawer;
    if (!pendingTarget) {
      showHomeError("Digite o ID do computador remoto.");
      return;
    }
    showHomeError("");
    $("authTargetLabel").textContent = looksLikePeerID(pendingTarget) ? formatID(pendingTarget) : pendingTarget;
    $("authPasswordInput").value = "";
    $("authError").classList.add("hidden");

    $("authModal").classList.remove("hidden");
    setTimeout(() => $("authPasswordInput").focus(), 40);
  }

  $("closeAuthModal").onclick = () => $("authModal").classList.add("hidden");
  $("cancelAuthBtn").onclick = () => $("authModal").classList.add("hidden");

  $("confirmAuthBtn").onclick = () => {
    const pw = $("authPasswordInput").value;
    const remember = $("authRememberCheck").checked;
    const target = looksLikePeerID(pendingTarget) ? pendingTarget.replace(/\s+/g, "") : pendingTarget;
    startConnection(target, pw, false, "", remember, pendingDrawer);
  };
  $("authPasswordInput").onkeydown = (e) => { if (e.key === "Enter") $("confirmAuthBtn").click(); };

  $("connectBtn").onclick = () => openAuthModal($("targetInput").value, false, null);
  $("connectFilesBtn").onclick = () => openAuthModal($("targetInput").value, false, "filesTab");
  $("targetInput").onkeydown = (e) => { if (e.key === "Enter") $("connectBtn").click(); };

  function showHomeError(msg) {
    const el = $("connectError");
    if (!msg) { el.classList.add("hidden"); return; }
    el.textContent = msg;
    el.classList.remove("hidden");
  }

  function wsSend(obj) {
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(obj));
    }
  }

  const codecCapCache = {};
  async function probeVideoCapabilities(forceSoftware) {
    const key = forceSoftware ? "sw" : "auto";
    if (codecCapCache[key]) return codecCapCache[key];

    const caps = { vp8: false, vp9: false, h264: false, av1: false };
    if (typeof VideoDecoder === "undefined" || typeof VideoDecoder.isConfigSupported !== "function") {
      codecCapCache[key] = caps;
      return caps;
    }

    const testCodec = async (candidates, swOnly) => {
      const accelOrder = swOnly ? ["prefer-software"] : ["no-preference", "prefer-software"];
      for (const accel of accelOrder) {
        for (const codec of candidates) {
          try {
            const res = await VideoDecoder.isConfigSupported({ codec, hardwareAcceleration: accel });
            if (res && res.supported) return true;
          } catch (_) {}
        }
      }
      return false;
    };

    caps.vp8 = await testCodec(["vp8"], forceSoftware);
    caps.vp9 = await testCodec(["vp09.00.10.08", "vp09.00.51.08"], forceSoftware);
    if (!forceSoftware) {
      caps.h264 = await testCodec(["avc1.42001f", "avc1.42E01F", "avc1.4D001F"], false);
      caps.av1 = await testCodec(["av01.0.08M.08"], false);
    }
    codecCapCache[key] = caps;
    return caps;
  }

  // token: ficha de sessao do Amet (12/12/2026); so nas sessoes abertas pelo Amet.
  function startConnection(target, password, useRv, rvServer, rememberPassword, openDrawer, token) {
    openDrawerAfterConnect = openDrawer;
    hasRenderedFrame = false;
    softwareDecodeMode = Boolean(cachedSettings.softwareVideo);
    notifiedSwFallback = false;
    decoderProfileIdx = 0;
    if (ws) ws.close();

    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    ws = new WebSocket(`${proto}//${location.host}/ws/viewer`);
    ws.binaryType = "arraybuffer";

    ws.onopen = async () => {
      const supportedCodecs = await probeVideoCapabilities(softwareDecodeMode);
      wsSend({
        type: "connect",
        target,
        password,
        rememberPassword,
        useRendezvous: useRv,
        rendezvousServer: rvServer,
        forceRelay: true,
        supportedCodecs,
        token: token || undefined,
      });
    };

    ws.onmessage = (ev) => {
      if (ev.data instanceof ArrayBuffer) {
        handleBinaryFrame(ev.data);
        return;
      }
      handleControlMsg(JSON.parse(ev.data));
    };

    ws.onclose = () => {
      if (connected) setDisconnected("Sessão encerrada.");
    };
  }

  function disconnectRemote() {
    wsSend({ type: "disconnect" });
    if (ws) ws.close();
    setDisconnected("");
  }

  function setDisconnected(reason) {
    connected = false;
    resetVideoDecoder();
    if (pingTimer) { clearInterval(pingTimer); pingTimer = null; }
    $("tabSessionBtn").classList.add("hidden");
    $("sidePanel").classList.add("hidden");
    switchWindowView("home");
    if (reason) showHomeError(reason);
    refreshStatus();
  }

  function handleControlMsg(msg) {
    switch (msg.type) {
      case "connected": {
        connected = true;
        unreadChats = 0;
        $("chatUnreadBadge").classList.add("hidden");
        $("authModal").classList.add("hidden");
        showHomeError("");

        const p = msg.peer || {};
        const label = p.hostname || "Remoto";
        $("tabSessionTitle").textContent = label;
        $("tabSessionBtn").classList.remove("hidden");
        $("peerTitle").textContent = `${label} (${p.platform || "Desktop"})`;
        $("encIcon").textContent = msg.encrypted ? "🔒" : "🔓";
        $("encIcon").title = msg.encrypted ? "Criptografado (NaCl XSalsa20-Poly1305)" : "Conexão direta sem criptografia";

        const sel = $("displaySelect");
        sel.innerHTML = "";
        remoteDisplays = p.displays || [];
        const curIdx = (p.currentDisplay >= 0 && p.currentDisplay < remoteDisplays.length) ? p.currentDisplay : 0;
        remoteDisplays.forEach((d, i) => {
          const opt = document.createElement("option");
          opt.value = String(i);
          opt.textContent = `🖥 Monitor ${i + 1} (${d.width}x${d.height})`;
          if (i === curIdx) opt.selected = true;
          sel.appendChild(opt);
          if (i === curIdx) {
            displayOffsetX = d.x || 0;
            displayOffsetY = d.y || 0;
            remoteWidth = d.width || 1280;
            remoteHeight = d.height || 720;
          }
        });
        // Size canvas immediately so mouse/keyboard work even before first frame arrives.
        if (!hasRenderedFrame) {
          canvas.width = remoteWidth;
          canvas.height = remoteHeight;
          ctx.fillStyle = "#111";
          ctx.fillRect(0, 0, remoteWidth, remoteHeight);
          resetVideoDecoder();
        }

        switchWindowView("session");
        wsSend({ type: "refresh" });
        wsSend({ type: "fs_list", path: "" });
        if (openDrawerAfterConnect) {
          openDrawerTab(openDrawerAfterConnect);
          openDrawerAfterConnect = null;
        }
        pingTimer = setInterval(() => wsSend({ type: "ping" }), 2000);
        refreshStatus();
        break;
      }
      case "error": {
        const err = msg.error || "Falha ao conectar";
        if (!$("authModal").classList.contains("hidden")) {
          $("authError").textContent = err;
          $("authError").classList.remove("hidden");
        } else {
          showHomeError(err);
        }
        break;
      }
      case "disconnected":
        setDisconnected(msg.reason || "");
        break;
      case "delay":
        lastRtt = msg.rtt;
        break;
      case "chat":
        appendRemoteChat(msg.from || "Remoto", msg.text, msg.time);
        if ($("sidePanel").classList.contains("hidden") || !$("chatTab").classList.contains("active")) {
          unreadChats++;
          $("chatUnreadBadge").textContent = String(unreadChats);
          $("chatUnreadBadge").classList.remove("hidden");
        }
        break;
      case "clipboard":
        if (msg.text) {
          writeLocalClipboard(msg.text);
          showToast("Área de transferência recebida do computador remoto");
        }
        break;
      case "fs_dir":
        renderFileList(msg.path, msg.entries || []);
        break;
      case "fs_download_ready":
        triggerBrowserDownload(msg.name, msg.dataB64);
        $("fsStatus").textContent = `Download concluído: ${msg.name}`;
        break;
      case "fs_done":
        $("fsStatus").textContent = "Operação concluída.";
        wsSend({ type: "fs_list", path: currentPath });
        break;
      case "fs_error":
        $("fsStatus").textContent = `Erro: ${msg.error}`;
        break;
    }
  }

  // --- Canvas Rendering (JPEG + WebCodecs with automatic software fallback for legacy GPUs) ---
  let hasRenderedFrame = false;
  let rendering = false;
  let pendingBlob = null;
  let useLegacyImgDraw = typeof createImageBitmap !== "function";
  let videoDecoder = null;
  let videoDecoderCodec = 0;
  let softwareDecodeMode = false;
  let notifiedSwFallback = false;
  let decoderProfileIdx = 0;
  let chunksSinceOutput = 0;
  let firstChunkAt = 0;
  let waitingForKey = true;
  let lastRefreshReq = 0;
  let chunkTimestamp = 0;

  const WEBCODECS_MAP = {
    0x02: { name: "H264", codecs: ["avc1.42001f", "avc1.42E01F", "avc1.4D001F", "avc1.640028"] },
    0x03: { name: "VP8",  codecs: ["vp8"] },
    0x04: { name: "VP9",  codecs: ["vp09.00.10.08", "vp09.00.51.08"] },
    0x05: { name: "AV1",  codecs: ["av01.0.08M.08"] },
  };

  function resetVideoDecoder() {
    if (videoDecoder) {
      try { videoDecoder.close(); } catch (_) {}
      videoDecoder = null;
    }
    videoDecoderCodec = 0;
    waitingForKey = true;
    activeCodecName = "";
    chunkTimestamp = 0;
    chunksSinceOutput = 0;
    firstChunkAt = 0;
  }

  function triggerSoftwareDecodeFallback(codecByte, reason) {
    console.warn("[godesk] Switching WebCodecs decoder fallback:", reason);
    const spec = WEBCODECS_MAP[codecByte];
    if (!softwareDecodeMode) {
      softwareDecodeMode = true;
      decoderProfileIdx = 0;
      if (!notifiedSwFallback) {
        notifiedSwFallback = true;
        showToast("Modo software ativado para compatibilidade de vídeo");
      }
    } else if (spec && spec.codecs.length > 1) {
      decoderProfileIdx = (decoderProfileIdx + 1) % spec.codecs.length;
    }
    resetVideoDecoder();
    wsSend({ type: "refresh" });
  }

  function bumpFrameStats(codecLabel) {
    activeCodecName = codecLabel;
    frameCount++;
    const now = performance.now();
    if (now - lastFpsTick >= 1000) {
      const fps = Math.round((frameCount * 1000) / (now - lastFpsTick));
      const rttTxt = lastRtt !== null ? `${lastRtt} ms` : "-- ms";
      $("statsBadge").textContent = `${activeCodecName} • ${fps} FPS • ${rttTxt}`;
      frameCount = 0;
      lastFpsTick = now;
    }
  }

  function ensureWebCodecsDecoder(codecByte) {
    const spec = WEBCODECS_MAP[codecByte];
    if (!spec || typeof VideoDecoder === "undefined") return false;
    if (videoDecoder && videoDecoderCodec === codecByte && videoDecoder.state === "configured") {
      return true;
    }
    resetVideoDecoder();
    const codecStr = spec.codecs[decoderProfileIdx % spec.codecs.length];
    const tryConfigure = (useSw) => {
      const dec = new VideoDecoder({
        output: (frame) => {
          chunksSinceOutput = 0;
          firstChunkAt = 0;
          const w = frame.displayWidth || frame.codedWidth;
          const h = frame.displayHeight || frame.codedHeight;
          if (w > 0 && h > 0 && (canvas.width !== w || canvas.height !== h)) {
            canvas.width = w;
            canvas.height = h;
            remoteWidth = w;
            remoteHeight = h;
          }
          ctx.drawImage(frame, 0, 0);
          frame.close();
          hasRenderedFrame = true;
          bumpFrameStats(useSw ? `${spec.name} (SW)` : spec.name);
        },
        error: (err) => {
          triggerSoftwareDecodeFallback(codecByte, err);
        },
      });
      const cfg = {
        codec: codecStr,
        hardwareAcceleration: useSw ? "prefer-software" : "no-preference",
      };
      if (!useSw) {
        cfg.optimizeForLatency = true;
      }
      dec.configure(cfg);
      return dec;
    };

    try {
      videoDecoder = tryConfigure(softwareDecodeMode);
      videoDecoderCodec = codecByte;
      waitingForKey = true;
      return true;
    } catch (err) {
      if (!softwareDecodeMode) {
        softwareDecodeMode = true;
        try {
          videoDecoder = tryConfigure(true);
          videoDecoderCodec = codecByte;
          waitingForKey = true;
          if (!notifiedSwFallback) {
            notifiedSwFallback = true;
            showToast("Modo software ativado para compatibilidade de vídeo");
          }
          return true;
        } catch (_) {}
      }
      resetVideoDecoder();
      return false;
    }
  }

  function isLikelyKeyframe(codecByte, payload, flagKey) {
    if (flagKey) return true;
    if (codecByte === 0x02 && payload.length >= 5) {
      // H.264 Annex B: look for SPS (7) or IDR slice (5) after 00 00 01 / 00 00 00 01 start code.
      const limit = Math.min(payload.length - 4, 256);
      for (let i = 0; i < limit; i++) {
        if (payload[i] === 0 && payload[i + 1] === 0) {
          let nalIdx = -1;
          if (payload[i + 2] === 1) nalIdx = i + 3;
          else if (payload[i + 2] === 0 && payload[i + 3] === 1) nalIdx = i + 4;
          if (nalIdx > 0 && nalIdx < payload.length) {
            const nalType = payload[nalIdx] & 0x1f;
            if (nalType === 5 || nalType === 7) return true;
          }
        }
      }
      return false;
    }
    if (codecByte === 0x03 && payload.length >= 1) {
      // VP8 bitstream: bit 0 of frame tag == 0 means keyframe.
      return (payload[0] & 0x01) === 0;
    }
    if (codecByte === 0x04 && payload.length >= 1) {
      // VP9 uncompressed header: bit 2 (0x04) == 0 indicates keyframe when show_existing_frame == 0.
      return (payload[0] & 0x04) === 0;
    }
    return false;
  }

  function handleBinaryFrame(buf) {
    const view = new Uint8Array(buf);
    if (view.length < 3) return;
    const codecByte = view[0];
    const flagKey = (view[1] & 0x01) !== 0;
    const payload = view.subarray(2);

    if (codecByte === 0x01) {
      const blob = new Blob([payload], { type: "image/jpeg" });
      if (rendering) { pendingBlob = blob; return; }
      drawBlob(blob);
      return;
    }

    if (!WEBCODECS_MAP[codecByte]) return;
    if (!ensureWebCodecsDecoder(codecByte)) return;

    const isKey = isLikelyKeyframe(codecByte, payload, flagKey);
    if (waitingForKey) {
      if (!isKey) {
        const now = performance.now();
        if (now - lastRefreshReq > 1000) {
          lastRefreshReq = now;
          wsSend({ type: "refresh" });
        }
        return;
      }
      waitingForKey = false;
    }

    try {
      // Drop non-key frames if decoder queue backs up; wait for next keyframe so inter-frame decode stays valid.
      if (!isKey && videoDecoder.decodeQueueSize > 3) {
        waitingForKey = true;
        const now = performance.now();
        if (now - lastRefreshReq > 1000) {
          lastRefreshReq = now;
          wsSend({ type: "refresh" });
        }
        return;
      }
      if (!firstChunkAt) firstChunkAt = performance.now();
      chunksSinceOutput++;
      if (!softwareDecodeMode && chunksSinceOutput >= 12 && (performance.now() - firstChunkAt) > 2500) {
        triggerSoftwareDecodeFallback(codecByte, "hardware decoder produced no output frames");
        return;
      }
      chunkTimestamp += 33333;
      videoDecoder.decode(new EncodedVideoChunk({
        type: isKey ? "key" : "delta",
        timestamp: chunkTimestamp,
        data: payload,
      }));
    } catch (err) {
      triggerSoftwareDecodeFallback(codecByte, err);
    }
  }

  function drawBlobWithImage(blob) {
    return new Promise((resolve) => {
      const url = URL.createObjectURL(blob);
      const img = new Image();
      img.onload = () => {
        if (canvas.width !== img.naturalWidth || canvas.height !== img.naturalHeight) {
          canvas.width = img.naturalWidth;
          canvas.height = img.naturalHeight;
          remoteWidth = img.naturalWidth;
          remoteHeight = img.naturalHeight;
        }
        ctx.drawImage(img, 0, 0);
        URL.revokeObjectURL(url);
        hasRenderedFrame = true;
        bumpFrameStats("JPEG");
        resolve();
      };
      img.onerror = () => {
        URL.revokeObjectURL(url);
        resolve();
      };
      img.src = url;
    });
  }

  async function drawBlob(blob) {
    rendering = true;
    try {
      if (!useLegacyImgDraw && typeof createImageBitmap === "function") {
        try {
          const bmp = await createImageBitmap(blob);
          if (canvas.width !== bmp.width || canvas.height !== bmp.height) {
            canvas.width = bmp.width;
            canvas.height = bmp.height;
            remoteWidth = bmp.width;
            remoteHeight = bmp.height;
          }
          ctx.drawImage(bmp, 0, 0);
          bmp.close();
          hasRenderedFrame = true;
          bumpFrameStats("JPEG");
        } catch (_) {
          useLegacyImgDraw = true;
          await drawBlobWithImage(blob);
        }
      } else {
        await drawBlobWithImage(blob);
      }
    } catch (err) {
      console.error("[godesk] JPEG draw error:", err);
    }
    rendering = false;
    if (pendingBlob) {
      const next = pendingBlob;
      pendingBlob = null;
      drawBlob(next);
    }
  }

  // --- Mouse & Keyboard Capture ---
  function canvasCoords(e) {
    const r = canvas.getBoundingClientRect();
    const rx = Math.round(((e.clientX - r.left) / Math.max(1, r.width)) * remoteWidth);
    const ry = Math.round(((e.clientY - r.top) / Math.max(1, r.height)) * remoteHeight);
    const clampedX = Math.max(0, Math.min(remoteWidth - 1, rx));
    const clampedY = Math.max(0, Math.min(remoteHeight - 1, ry));
    return {
      x: displayOffsetX + clampedX,
      y: displayOffsetY + clampedY,
    };
  }
  function mapButton(btn) {
    return btn === 2 ? BTN_RIGHT : btn === 1 ? BTN_MIDDLE : BTN_LEFT;
  }

  let lastMoveSent = 0;
  canvas.addEventListener("mousemove", (e) => {
    if (!connected) return;
    const now = performance.now();
    if (now - lastMoveSent < 10) return;
    lastMoveSent = now;
    const { x, y } = canvasCoords(e);
    wsSend({ type: "mouse", mask: MOUSE_MOVE, x, y });
  });
  canvas.addEventListener("mousedown", (e) => {
    if (!connected) return;
    e.preventDefault();
    canvas.focus();
    const { x, y } = canvasCoords(e);
    wsSend({ type: "mouse", mask: (mapButton(e.button) << 3) | MOUSE_DOWN, x, y });
  });
  canvas.addEventListener("mouseup", (e) => {
    if (!connected) return;
    e.preventDefault();
    const { x, y } = canvasCoords(e);
    wsSend({ type: "mouse", mask: (mapButton(e.button) << 3) | MOUSE_UP, x, y });
  });
  canvas.addEventListener("contextmenu", (e) => e.preventDefault());
  canvas.addEventListener("wheel", (e) => {
    if (!connected) return;
    e.preventDefault();
    const dy = e.deltaY < 0 ? 1 : e.deltaY > 0 ? -1 : 0;
    const dx = e.deltaX < 0 ? 1 : e.deltaX > 0 ? -1 : 0;
    wsSend({ type: "mouse", mask: MOUSE_WHEEL, x: dx, y: dy });
  }, { passive: false });

  function isEditableTarget(el) {
    if (!el) return false;
    const tag = el.tagName;
    return tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || el.isContentEditable;
  }

  window.addEventListener("keydown", (e) => {
    if (!connected || activeView !== "session") return;
    if (isEditableTarget(e.target)) return;
    e.preventDefault();
    const ck = CONTROL_KEY_MAP[e.key];
    if (ck) {
      wsSend({ type: "key", down: true, hasControl: true, controlKey: ck });
    } else if (e.key.length === 1) {
      wsSend({ type: "key", down: true, press: true, unicode: e.key.codePointAt(0) });
    }
  });
  window.addEventListener("keyup", (e) => {
    if (!connected || activeView !== "session") return;
    if (isEditableTarget(e.target)) return;
    e.preventDefault();
    const ck = CONTROL_KEY_MAP[e.key];
    if (ck) {
      wsSend({ type: "key", down: false, hasControl: true, controlKey: ck });
    }
  });

  // --- Floating Toolbar Actions ---
  $("toolbarPinBtn").onclick = () => {
    const wrap = $("floatingBarWrap");
    const collapsed = wrap.classList.toggle("collapsed");
    $("toolbarPinBtn").textContent = collapsed ? "▼" : "▲";
  };

  $("displaySelect").onchange = () => {
    const idx = parseInt($("displaySelect").value, 10) || 0;
    const d = remoteDisplays[idx];
    if (d) {
      displayOffsetX = d.x || 0;
      displayOffsetY = d.y || 0;
      remoteWidth = d.width || remoteWidth;
      remoteHeight = d.height || remoteHeight;
    }
    resetVideoDecoder();
    wsSend({ type: "switch_display", display: idx });
  };

  $("qualitySelect").onchange = () => {
    const val = $("qualitySelect").value;
    if (val === "best") wsSend({ type: "option", imageQuality: 4, customQuality: 88, customFps: 25 });
    else if (val === "speed") wsSend({ type: "option", imageQuality: 2, customQuality: 38, customFps: 30 });
    else wsSend({ type: "option", imageQuality: 3, customQuality: 65, customFps: 20 });
    showToast(`Qualidade alterada: ${val}`);
  };

  $("scaleModeBtn").onclick = () => {
    fitCanvas = !fitCanvas;
    canvas.classList.toggle("fit", fitCanvas);
    $("scaleModeBtn").textContent = fitCanvas ? "⛶ Ajustar" : "1:1 Original";
  };

  $("clipSyncBtn").onclick = async () => {
    const txt = await readLocalClipboard();
    if (txt) {
      wsSend({ type: "clipboard", text: txt });
      showToast("Área de transferência enviada para o computador remoto!");
    } else {
      const manual = await appPrompt("Enviar Texto", "Sua área de transferência está vazia. Digite ou cole um texto:", "Texto para enviar...");
      if (manual) wsSend({ type: "clipboard", text: manual });
    }
  };

  $("screenshotBtn").onclick = () => {
    const url = canvas.toDataURL("image/png");
    const a = document.createElement("a");
    a.href = url;
    a.download = `godesk-screenshot-${Date.now()}.png`;
    a.click();
    showToast("Screenshot salvo!");
  };

  $("lockBtn").onclick = () => wsSend({ type: "key", press: true, hasControl: true, controlKey: 101 });
  $("refreshBtn").onclick = () => wsSend({ type: "refresh" });
  $("fullscreenBtn").onclick = () => {
    if (!document.fullscreenElement) $("sessionView").requestFullscreen?.();
    else document.exitFullscreen?.();
  };
  $("disconnectBtn").onclick = disconnectRemote;

  // --- Side Drawer (Chat / Files) ---
  function openDrawerTab(tabId) {
    $("sidePanel").classList.remove("hidden");
    document.querySelectorAll(".tab").forEach((x) => x.classList.toggle("active", x.dataset.tab === tabId));
    document.querySelectorAll(".tab-content").forEach((x) => x.classList.toggle("active", x.id === tabId));
    if (tabId === "chatTab") {
      unreadChats = 0;
      $("chatUnreadBadge").classList.add("hidden");
    }
  }
  $("openFilesDrawerBtn").onclick = () => {
    if (!$("sidePanel").classList.contains("hidden") && $("filesTab").classList.contains("active")) {
      $("sidePanel").classList.add("hidden");
    } else {
      openDrawerTab("filesTab");
    }
  };
  $("openChatDrawerBtn").onclick = () => {
    if (!$("sidePanel").classList.contains("hidden") && $("chatTab").classList.contains("active")) {
      $("sidePanel").classList.add("hidden");
    } else {
      openDrawerTab("chatTab");
    }
  };
  $("closeDrawerBtn").onclick = () => $("sidePanel").classList.add("hidden");
  document.querySelectorAll(".tab").forEach((t) => {
    t.onclick = () => openDrawerTab(t.dataset.tab);
  });

  // --- Chat ---
  function appendRemoteChat(from, text, timeStr) {
    const el = $("remoteChatLog");
    const ts = timeStr || new Date().toTimeString().slice(0, 8);
    const div = document.createElement("div");
    div.className = "chat-msg";
    div.innerHTML = `<span class="ts">${esc(ts)}</span><span class="who">${esc(from)}:</span>${esc(text)}`;
    el.appendChild(div);
    el.scrollTop = el.scrollHeight;
  }
  $("remoteChatSend").onclick = () => {
    const inp = $("remoteChatInput");
    const text = inp.value.trim();
    if (!text) return;
    inp.value = "";
    wsSend({ type: "chat", text });
    appendRemoteChat("Você", text);
  };
  $("remoteChatInput").onkeydown = (e) => { if (e.key === "Enter") $("remoteChatSend").click(); };

  // --- File Manager ---
  function joinRemotePath(base, name) {
    if (!base || base === "/") return name;
    const sep = base.includes("\\") ? "\\" : "/";
    return base.endsWith(sep) ? base + name : base + sep + name;
  }
  function parentRemotePath(p) {
    if (!p || p === "/") return "/";
    const trimmed = p.replace(/[\\/]+$/, "");
    const idx = Math.max(trimmed.lastIndexOf("\\"), trimmed.lastIndexOf("/"));
    if (idx <= 0) return "/";
    if (idx === 2 && trimmed[1] === ":") return trimmed.slice(0, 3);
    return trimmed.slice(0, idx);
  }
  function renderFileList(path, entries) {
    currentPath = path || "";
    $("fsPathInput").value = currentPath;
    const list = $("fsList");
    list.innerHTML = "";
    entries.sort((a, b) => {
      const ad = a.type <= 3 ? 0 : 1;
      const bd = b.type <= 3 ? 0 : 1;
      return ad !== bd ? ad - bd : a.name.localeCompare(b.name);
    });
    for (const e of entries) {
      const isDir = e.type <= 3;
      const fullPath = joinRemotePath(currentPath, e.name);
      const row = document.createElement("div");
      row.className = "fs-item";
      const nameEl = document.createElement("div");
      nameEl.className = "fs-name";
      nameEl.textContent = `${isDir ? "📁" : "📄"} ${e.name}`;
      nameEl.title = fullPath;
      if (isDir) nameEl.onclick = () => wsSend({ type: "fs_list", path: fullPath });

      const sizeEl = document.createElement("span");
      sizeEl.className = "fs-size";
      sizeEl.textContent = isDir ? "" : fmtBytes(e.size);

      const btns = document.createElement("div");
      btns.className = "fs-item-btns";
      if (!isDir) {
        const dl = document.createElement("button");
        dl.className = "btn small"; dl.textContent = "↓"; dl.title = "Baixar";
        dl.onclick = () => {
          $("fsStatus").textContent = `Baixando ${e.name}...`;
          wsSend({ type: "fs_download", path: fullPath });
        };
        btns.appendChild(dl);
      }
      if (e.type !== 3) {
        const del = document.createElement("button");
        del.className = "btn small"; del.textContent = "✕"; del.title = "Excluir";
        del.onclick = async () => {
          const ok = await appConfirm("Excluir Item", `Deseja excluir "${e.name}" no computador remoto?`, "Excluir");
          if (ok) wsSend({ type: "fs_delete", path: fullPath, isDir });
        };
        btns.appendChild(del);
      }
      row.append(nameEl, sizeEl, btns);
      list.appendChild(row);
    }
  }
  $("fsGoBtn").onclick = () => wsSend({ type: "fs_list", path: $("fsPathInput").value.trim() });
  $("fsUpBtn").onclick = () => wsSend({ type: "fs_list", path: parentRemotePath(currentPath) });
  $("fsDrivesBtn").onclick = () => wsSend({ type: "fs_list", path: "/" });
  $("fsRefreshBtn").onclick = () => wsSend({ type: "fs_list", path: currentPath });
  $("fsMkdirBtn").onclick = async () => {
    const name = await appPrompt("Nova Pasta", "Informe o nome da pasta a criar no computador remoto:", "Nova pasta");
    if (name && name.trim()) wsSend({ type: "fs_mkdir", path: joinRemotePath(currentPath, name.trim()) });
  };
  $("fsUploadInput").onchange = async (e) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    $("fsStatus").textContent = `Enviando ${file.name}...`;
    const buf = await file.arrayBuffer();
    wsSend({ type: "fs_upload", path: currentPath, fileName: file.name, dataB64: arrayBufferToBase64(buf) });
  };

  // --- Settings Modal (Geral / Segurança / Rede / Sobre) ---
  function openSettingsModal(tabId) {
    $("settingsModal").classList.remove("hidden");
    document.querySelectorAll(".snav-btn").forEach((b) => b.classList.toggle("active", b.dataset.stab === tabId));
    document.querySelectorAll(".stab-pane").forEach((p) => p.classList.toggle("active", p.id === tabId));
  }
  $("openSettingsBtn").onclick = () => openSettingsModal("stabGeneral");
  $("openSecurityBtn").onclick = () => openSettingsModal("stabSecurity");
  $("closeSettingsModal").onclick = () => $("settingsModal").classList.add("hidden");
  document.querySelectorAll(".snav-btn").forEach((b) => {
    b.onclick = () => openSettingsModal(b.dataset.stab);
  });

  function populateSettingsModal(st, passMode) {
    $("setTheme").value = st.theme || "dark";
    $("setFPS").value = st.fps || 20;
    $("setQuality").value = st.jpegQuality || 65;
    $("setSoftwareVideo").checked = Boolean(st.softwareVideo);
    $("passModeSelect").value = passMode || "both";
    $("permKeyboard").checked = st.permissions?.allowKeyboard ?? true;
    $("permClipboard").checked = st.permissions?.allowClipboard ?? true;
    $("permFiles").checked = st.permissions?.allowFileTransfer ?? true;
    $("permSecureDirect").checked = st.secureDirect ?? true;
    $("setRvServer").value = st.rendezvousServer || "";
    $("setRelayServer").value = st.relayServer || "";
    $("setServerKey").value = st.serverPublicKey || "";
  }

  async function saveSettingsToServer(next) {
    const res = await fetch("/api/host/settings", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(next),
    });
    if (res.ok) cachedSettings = await res.json();
    return res.ok;
  }

  $("saveGeneralBtn").onclick = async () => {
    cachedSettings.theme = $("setTheme").value;
    cachedSettings.fps = parseInt($("setFPS").value, 10) || 20;
    cachedSettings.jpegQuality = parseInt($("setQuality").value, 10) || 65;
    cachedSettings.softwareVideo = $("setSoftwareVideo").checked;
    applyTheme(cachedSettings.theme);
    const ok = await saveSettingsToServer(cachedSettings);
    $("generalFeedback").textContent = ok ? "Configurações salvas!" : "Erro ao salvar";
    setTimeout(() => ($("generalFeedback").textContent = ""), 3000);
  };

  $("saveSecurityBtn").onclick = async () => {
    cachedSettings.permissions = {
      allowKeyboard: $("permKeyboard").checked,
      allowClipboard: $("permClipboard").checked,
      allowFileTransfer: $("permFiles").checked,
    };
    cachedSettings.secureDirect = $("permSecureDirect").checked;
    const ok = await saveSettingsToServer(cachedSettings);
    $("securityFeedback").textContent = ok ? "Permissões salvas!" : "Erro ao salvar";
    setTimeout(() => ($("securityFeedback").textContent = ""), 3000);
    refreshStatus();
  };

  $("saveNetworkBtn").onclick = async () => {
    cachedSettings.rendezvousServer = $("setRvServer").value.trim();
    cachedSettings.relayServer = $("setRelayServer").value.trim();
    cachedSettings.serverPublicKey = $("setServerKey").value.trim();
    const ok = await saveSettingsToServer(cachedSettings);
    $("networkFeedback").textContent = ok ? "Rede salva! (Reinicie o app para aplicar o novo servidor)" : "Erro ao salvar";
    setTimeout(() => ($("networkFeedback").textContent = ""), 4500);
  };

  async function saveFixedPassword(payload, okMsg) {
    const res = await fetch("/api/host/password", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });
    const data = await res.json();
    const fb = $("fixedPassFeedback");
    if (!res.ok) {
      fb.textContent = data.error || "Erro ao salvar senha";
      fb.className = "feedback-text err";
      return false;
    }
    fb.textContent = okMsg;
    fb.className = "feedback-text";
    setTimeout(() => (fb.textContent = ""), 3500);
    refreshStatus();
    return true;
  }

  $("saveFixedPassBtn").onclick = async () => {
    const val = $("fixedPassInput").value;
    const mode = $("passModeSelect").value;
    const payload = { passwordMode: mode };
    if (val.length > 0) payload.fixedPassword = val;
    const ok = await saveFixedPassword(payload, val ? "Senha fixa salva com sucesso!" : "Modo de senha atualizado!");
    if (ok) $("fixedPassInput").value = "";
  };

  $("clearFixedPassBtn").onclick = async () => {
    const mode = $("passModeSelect").value === "permanent" ? "both" : $("passModeSelect").value;
    const ok = await saveFixedPassword({ fixedPassword: "", passwordMode: mode }, "Senha fixa removida.");
    if (ok) $("fixedPassInput").value = "";
  };

  // --- Auto-Updater UI ---
  let latestUpdateInfo = null;
  function renderUpdateBanner(info) {
    latestUpdateInfo = info;
    const pill = $("updatePillBtn");
    const applyBtn = $("applyUpdateBtn");
    const statusTxt = $("updateStatusText");
    if (info && info.updateAvailable) {
      pill.textContent = `✨ Atualizar para ${info.latestVersion}`;
      pill.classList.remove("hidden");
      applyBtn.textContent = `Atualizar para ${info.latestVersion}`;
      applyBtn.classList.remove("hidden");
      statusTxt.textContent = `Nova versão disponível: ${info.latestVersion} (atual: ${info.currentVersion})`;
    } else {
      pill.classList.add("hidden");
      applyBtn.classList.add("hidden");
      if (info && info.currentVersion) {
        statusTxt.textContent = `Você já está na versão mais recente (${info.currentVersion}).`;
      }
    }
  }

  async function runCheckUpdate() {
    $("updateStatusText").textContent = "Verificando atualizações no GitHub...";
    try {
      const res = await fetch("/api/update/check");
      const data = await res.json();
      if (!res.ok) {
        $("updateStatusText").textContent = `Erro ao verificar: ${data.error || res.status}`;
        return;
      }
      renderUpdateBanner(data);
    } catch (e) {
      $("updateStatusText").textContent = "Falha de rede ao verificar atualizações.";
    }
  }

  async function runApplyUpdate() {
    if (!latestUpdateInfo || !latestUpdateInfo.updateAvailable) return;
    const ok = await appConfirm(
      "Atualizar GoDesk",
      `Baixar e instalar a versão ${latestUpdateInfo.latestVersion}? O GoDesk será reiniciado automaticamente.`,
      "Atualizar"
    );
    if (!ok) return;
    showToast(`Baixando ${latestUpdateInfo.latestVersion}...`);
    $("updateStatusText").textContent = `Baixando e verificando SHA-256 de ${latestUpdateInfo.latestVersion}...`;
    $("applyUpdateBtn").disabled = true;
    $("updatePillBtn").disabled = true;
    try {
      const res = await fetch("/api/update/apply", { method: "POST" });
      const data = await res.json();
      if (!res.ok) {
        $("updateStatusText").textContent = `Erro: ${data.error || "falha ao atualizar"}`;
        showToast(data.error || "Falha ao atualizar");
        $("applyUpdateBtn").disabled = false;
        $("updatePillBtn").disabled = false;
        return;
      }
      showToast(`Atualizado para ${data.version}! Reiniciando...`);
      $("updateStatusText").textContent = `Atualizado para ${data.version}. Aguardando reinicialização...`;
      waitForRestartAndReload(data.version);
    } catch (_) {
      waitForRestartAndReload(latestUpdateInfo.latestVersion);
    }
  }

  function waitForRestartAndReload(targetVersion) {
    let attempts = 0;
    const poll = async () => {
      attempts++;
      try {
        const res = await fetch("/api/status", { cache: "no-store" });
        if (res.ok) {
          const st = await res.json();
          if (!targetVersion || st.version === targetVersion || attempts >= 5) {
            location.reload();
            return;
          }
        }
      } catch (_) {}
      if (attempts < 25) {
        setTimeout(poll, 600);
      } else {
        location.reload();
      }
    };
    setTimeout(poll, 900);
  }

  $("checkUpdateBtn").onclick = runCheckUpdate;
  $("applyUpdateBtn").onclick = runApplyUpdate;
  $("updatePillBtn").onclick = () => { openSettingsModal("stabAbout"); };

  $("shutdownBtn").onclick = async () => {
    const ok = await appConfirm("Encerrar GoDesk", "Deseja encerrar o GoDesk e fechar todas as conexões ativas?", "Encerrar");
    if (!ok) return;
    try { await fetch("/api/shutdown", { method: "POST" }); } catch (_) {}
    document.body.innerHTML = `<div style="display:grid;place-items:center;height:100vh;color:#9aa0ab"><h2>GoDesk encerrado.</h2></div>`;
    window.close();
  };

  // --- Utils ---
  function triggerBrowserDownload(name, b64) {
    const bin = atob(b64);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
    const url = URL.createObjectURL(new Blob([bytes]));
    const a = document.createElement("a");
    a.href = url; a.download = name || "arquivo"; a.click();
    setTimeout(() => URL.revokeObjectURL(url), 5000);
  }
  function arrayBufferToBase64(buf) {
    const bytes = new Uint8Array(buf);
    let bin = "";
    for (let i = 0; i < bytes.length; i += 0x8000) {
      bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
    }
    return btoa(bin);
  }
  function fmtBytes(n) {
    if (!n) return "0 B";
    const u = ["B", "KB", "MB", "GB"];
    let i = 0;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return `${n.toFixed(i === 0 ? 0 : 1)} ${u[i]}`;
  }
  function esc(s) {
    return String(s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  }

  // 12/12/2026 Carlos Batista - ponte AmetDesk (internal/web/amet.go): janela aberta pelo Amet com
  // "#amet=<token>" troca o token (uso unico) pelo ID e senha do colega que clicou em Permitir e
  // ja conecta. Nessa janela a marca exibida e AmetDesk (pedido do Carlos: sem mencao ao GoDesk).
  const MARCA_AMET = "AmetDesk";

  function aplicarMarcaAmet(nomeColega) {
    document.title = nomeColega ? `${MARCA_AMET} - ${nomeColega}` : MARCA_AMET;
    document.querySelectorAll(".brand-name").forEach((el) => { el.textContent = MARCA_AMET; });
    document.querySelectorAll("img.rd-logo-img").forEach((el) => { el.alt = MARCA_AMET; });
    const desligar = $("shutdownBtn");
    if (desligar) desligar.title = `Encerrar ${MARCA_AMET}`;
  }

  async function abrirSessaoAmet() {
    const achado = /^#amet=([a-f0-9]{32})$/.exec(location.hash);
    if (!achado) return;
    // Tira o token da barra/historico antes de qualquer coisa: ele so vale uma vez.
    history.replaceState(null, "", location.pathname);
    aplicarMarcaAmet("");
    try {
      const resp = await fetch("/api/amet/sessao", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ token: achado[1] }),
      });
      const dados = await resp.json().catch(() => ({}));
      if (!resp.ok) {
        showHomeError(dados.erro || "O pedido de acesso venceu. Peca acesso de novo pelo Amet.");
        return;
      }
      aplicarMarcaAmet(dados.nome || "");
      // Senha descartavel: nao guarda nos recentes (rememberPassword = false). Sempre pelo servidor
      // do Amet (useRv = true), com a ficha que so o Amet assina para usuario logado.
      startConnection(dados.id, dados.senha, true, "", false, null, dados.ficha);
    } catch (erro) {
      console.error("[amet] falha ao abrir a sessao", erro);
      showHomeError("Nao foi possivel abrir o acesso remoto pedido pelo Amet.");
    }
  }

  setInterval(refreshStatus, 3000);
  refreshStatus();
  abrirSessaoAmet();
})();
