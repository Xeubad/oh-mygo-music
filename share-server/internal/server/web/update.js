(function () {
  'use strict';

  var token = '';
  var pollTimer = null;
  var polling = false;
  var restarting = false;

  var authForm = document.getElementById('auth-form');
  var tokenInput = document.getElementById('token-input');
  var authError = document.getElementById('auth-error');
  var statusPanel = document.getElementById('status-panel');
  var startBtn = document.getElementById('start-update');
  var refreshBtn = document.getElementById('refresh-status');
  var panelCurrent = document.getElementById('panel-current');
  var panelLatest = document.getElementById('panel-latest');
  var panelState = document.getElementById('panel-state');
  var panelMessage = document.getElementById('panel-message');
  var currentVersionEl = document.getElementById('current-version');

  if (!authForm || !startBtn || !refreshBtn || !statusPanel) {
    return;
  }

  var STATE_LABELS = {
    idle: '就绪',
    requested: '等待执行',
    pulling: '正在拉取镜像',
    recreating: '正在重启容器',
    succeeded: '升级成功',
    rolled_back: '已自动回滚',
    failed: '升级失败',
    rollback_failed: '回滚失败',
    up_to_date: '已是最新版本'
  };

  var ACTIVE_STATES = {
    requested: true,
    pulling: true,
    recreating: true
  };

  var TERMINAL_STATES = {
    succeeded: true,
    rolled_back: true,
    failed: true,
    rollback_failed: true,
    up_to_date: true
  };

  function setError(message) {
    if (!message) {
      authError.hidden = true;
      authError.textContent = '';
      return;
    }
    authError.hidden = false;
    authError.textContent = message;
  }

  function setMessage(message, kind) {
    if (!message) {
      panelMessage.hidden = true;
      panelMessage.textContent = '';
      panelMessage.className = 'notice';
      return;
    }
    panelMessage.hidden = false;
    panelMessage.textContent = message;
    panelMessage.className = 'notice notice-' + (kind || 'info');
  }

  function api(path, options) {
    options = options || {};
    var headers = options.headers || {};
    headers['Authorization'] = 'Bearer ' + token;
    headers['Accept'] = 'application/json';
    options.headers = headers;
    options.cache = 'no-store';
    return fetch(path, options).then(function (resp) {
      return resp.json().catch(function () { return {}; }).then(function (data) {
        if (!resp.ok) {
          var err = new Error((data && data.error) || ('HTTP ' + resp.status));
          err.status = resp.status;
          err.code = data && data.error;
          throw err;
        }
        return data;
      });
    });
  }

  function render(data) {
    var version = data.version || currentVersionEl.textContent || '';
    if (data.version) {
      currentVersionEl.textContent = data.version;
    }
    panelCurrent.textContent = version || '—';
    panelLatest.textContent = data.latestVersion || '—';
    var state = data.state || 'idle';
    panelState.textContent = STATE_LABELS[state] || state;
    panelState.dataset.state = state;

    if (data.message) {
      var kind = 'info';
      if (state === 'failed' || state === 'rollback_failed') {
        kind = 'error';
      } else if (state === 'rolled_back') {
        kind = 'warn';
      } else if (state === 'succeeded') {
        kind = 'ok';
      }
      setMessage(data.message, kind);
    } else if (data.latestError) {
      setMessage(data.latestError, 'error');
    } else if (data.updaterEnabled === false) {
      setMessage('自动更新未启用：请在服务器重新运行 curl 安装脚本安装宿主机更新器。', 'warn');
    } else if (state === 'idle' || state === 'up_to_date') {
      if (data.updateAvailable) {
        setMessage('发现新版本 ' + data.latestVersion + '，可开始升级。', 'info');
      } else if (data.latestVersion) {
        setMessage('已是最新版本 ' + data.latestVersion + '。', 'ok');
      } else {
        setMessage('', 'info');
      }
    } else {
      setMessage('', 'info');
    }

    var active = !!ACTIVE_STATES[state];
    var canStart = !!token && data.updaterEnabled !== false && !!data.updateAvailable && !active && !data.latestError;
    startBtn.disabled = !canStart;
    startBtn.textContent = active ? '升级进行中…' : (state === 'rolled_back' ? '重试升级' : '开始升级');
    refreshBtn.disabled = polling;
  }

  function stopPolling() {
    polling = false;
    restarting = false;
    if (pollTimer) {
      clearTimeout(pollTimer);
      pollTimer = null;
    }
    refreshBtn.disabled = false;
  }

  function schedulePoll() {
    if (!polling) {
      return;
    }
    pollTimer = setTimeout(pollOnce, 1500);
  }

  function handleTerminal(data, state) {
    stopPolling();
    if (state === 'succeeded') {
      setMessage('升级完成，当前运行 ' + (data.version || data.toVersion || '') + '。', 'ok');
    } else if (state === 'rolled_back') {
      setMessage(data.message || ('升级失败，已自动回滚到 ' + (data.version || data.fromVersion || '') + '。'), 'warn');
    } else if (state === 'failed') {
      setMessage(data.message || '升级失败，当前服务继续运行。', 'error');
    } else if (state === 'rollback_failed') {
      setMessage(data.message || '升级与自动回滚均失败，请登录服务器检查。', 'error');
    }
  }

  function pollOnce() {
    if (!polling) {
      return;
    }
    api('/api/update/status').then(function (data) {
      restarting = false;
      render(data);
      var state = data.state || 'idle';
      if (TERMINAL_STATES[state]) {
        handleTerminal(data, state);
        return;
      }
      schedulePoll();
    }).catch(function (err) {
      if (err && err.status === 401) {
        stopPolling();
        setError('令牌无效或已变更，请重新验证 SHARE_TOKEN。');
        return;
      }
      restarting = true;
      panelState.textContent = '服务正在重启，等待重新连接…';
      panelState.dataset.state = 'recreating';
      startBtn.disabled = true;
      refreshBtn.disabled = true;
      setMessage('容器正在重建，页面会自动重试连接…', 'info');
      schedulePoll();
    });
  }

  function beginPolling() {
    stopPolling();
    polling = true;
    refreshBtn.disabled = true;
    schedulePoll();
  }

  authForm.addEventListener('submit', function (event) {
    event.preventDefault();
    var value = tokenInput.value.trim();
    if (!value) {
      setError('请输入 SHARE_TOKEN');
      return;
    }
    token = value;
    tokenInput.value = '';
    setError('');
    api('/api/update/status').then(function (data) {
      statusPanel.hidden = false;
      setError('');
      render(data);
      if (ACTIVE_STATES[data.state || 'idle']) {
        beginPolling();
      }
    }).catch(function (err) {
      token = '';
      statusPanel.hidden = true;
      if (err && err.status === 401) {
        setError('令牌无效，请检查 SHARE_TOKEN。');
      } else {
        setError('验证失败：' + (err && err.message ? err.message : '网络错误'));
      }
    });
  });

  startBtn.addEventListener('click', function () {
    if (!token || startBtn.disabled) {
      return;
    }
    startBtn.disabled = true;
    startBtn.textContent = '提交升级请求…';
    api('/api/update', { method: 'POST' }).then(function (data) {
      if (data.state === 'up_to_date') {
        setMessage('已是最新版本 ' + (data.version || '') + '。', 'ok');
        api('/api/update/status').then(function (status) {
          render(status);
        }).catch(function () {});
        return;
      }
      render(data);
      setMessage('已提交升级请求，等待宿主机更新器执行…', 'info');
      beginPolling();
    }).catch(function (err) {
      startBtn.disabled = false;
      startBtn.textContent = '开始升级';
      if (err && err.code === 'updater_unavailable') {
        setMessage('自动更新未启用：未检测到宿主机更新器。', 'warn');
      } else if (err && err.code === 'update_in_progress') {
        setMessage('已有升级正在进行中，正在等待结果…', 'info');
        beginPolling();
      } else if (err && err.code === 'latest_version_unavailable') {
        setMessage('无法查询最新版本，请稍后重试。', 'error');
      } else {
        setMessage('提交升级失败：' + (err && err.message ? err.message : '网络错误'), 'error');
      }
    });
  });

  refreshBtn.addEventListener('click', function () {
    if (!token || polling) {
      return;
    }
    refreshBtn.disabled = true;
    api('/api/update/status').then(function (data) {
      setError('');
      render(data);
      if (ACTIVE_STATES[data.state || 'idle']) {
        beginPolling();
      }
    }).catch(function (err) {
      refreshBtn.disabled = false;
      if (err && err.status === 401) {
        setError('令牌无效或已变更，请重新验证 SHARE_TOKEN。');
      } else {
        setMessage('读取状态失败：' + (err && err.message ? err.message : '网络错误'), 'error');
      }
    });
  });
})();
