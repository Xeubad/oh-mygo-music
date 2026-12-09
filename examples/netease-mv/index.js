// 网易云音乐 MV 源：weapi 加密放在插件里做，不需要另外跑 API 服务。
//
// 只导出 MV 能力，不导出 search 等音乐源方法，所以它不会出现在侧边栏，
// 只在设置里作为「首选 MV 源」可选。

// 网易 weapi 的固定参数：presetKey 与 iv 都是公开常量，不是密钥。
const PRESET_KEY = "0CoJUm6Qyw8W8jud";
const IV = "0102030405060708";
// 社区公钥，只用于加密每次请求随机生成的会话密钥。
const PUBLIC_KEY = `-----BEGIN PUBLIC KEY-----
MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQDgtQn2JZ34ZC28NWYpAUd98iZ37BUrX/aKzmFbt7clFSs6sXqHauqKWqdtLkF2KexO40H1YTX8z2lSgBBOAxLsvaklV8k4cBFK9snQXE9/DDaFt6Rr7iVZMldczhC0JNgTz+SHXT6CBHuX3e9SdB1Ua44oncaTWz7OBGLbCiK45wIDAQAB
-----END PUBLIC KEY-----`;
const BASE = "https://music.163.com";
const USER_AGENT =
  "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36";

// 16 位会话密钥，字符集与官方实现一致。
function secretKey() {
  const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789";
  const random = host.crypto.randomHex();
  let key = "";
  for (let i = 0; i < 16; i++) {
    key += chars[parseInt(random.slice(i * 2, i * 2 + 2), 16) % chars.length];
  }
  return key;
}

// 两层 AES-CBC：先套公开的 presetKey，再套本次的会话密钥；会话密钥反转后 RSA 加密。
function weapi(data) {
  const text = JSON.stringify(data);
  const key = secretKey();
  const params = host.crypto.aesCbcEncrypt(
    host.crypto.aesCbcEncrypt(text, PRESET_KEY, IV),
    key,
    IV,
  );
  const encSecKey = host.crypto.rsaEncrypt(key.split("").reverse().join(""), PUBLIC_KEY);
  return form({ params, encSecKey });
}

// 不依赖 URLSearchParams：运行时不一定有。
function form(data) {
  return Object.entries(data)
    .map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(v)}`)
    .join("&");
}

function fail(code, message) {
  const e = new Error(message);
  e.code = code;
  return e;
}

async function post(path, data) {
  const response = await fetch(`${BASE}${path}`, {
    method: "POST",
    headers: {
      "Content-Type": "application/x-www-form-urlencoded",
      Referer: `${BASE}/`,
      "User-Agent": USER_AGENT,
    },
    body: weapi(data),
  });
  if (!response.ok) throw fail("unavailable", `netease answered ${response.status}`);
  const body = await response.json();
  // 301/401 是登录失效：换源修不好，交给上层提示重新登录。
  if (body.code === 301 || body.code === 401) {
    throw fail("signIn", "netease needs a sign-in");
  }
  return body;
}

// 网易的歌手字段有两种写法，空的时候从 artists 拼。
function artistNames(mv) {
  if (mv.artistName) return mv.artistName;
  return (mv.artists || [])
    .map((a) => a.name)
    .filter(Boolean)
    .join(" / ");
}

export async function mvSearch({ query }) {
  const body = await post("/weapi/cloudsearch/pc", {
    s: query,
    type: 1004, // MV
    limit: 30,
    offset: 0,
    total: true,
  });
  const mvs = (body.result && body.result.mvs) || [];
  return mvs.map((mv) => ({
    id: String(mv.id),
    title: mv.name || "",
    uploader: artistNames(mv),
    duration: mv.duration || 0, // 毫秒
    thumbnail: mv.cover || "",
  }));
}

export async function mvResolve({ id }) {
  const body = await post("/weapi/song/enhance/play/mv/url", { id, r: 1080 });
  // 接口有时给对象、有时给数组。
  const data = (Array.isArray(body.data) ? body.data[0] : body.data) || {};
  // 版权受限的 MV 只给试看片段，不当作可播放，交给上层换源。
  if (data.freeTrialInfo) throw fail("unavailable", "only a trial clip is available");
  if (!data.url) throw fail("unavailable", "no playable stream");
  return {
    url: data.url,
    // expi 是秒，不是时间戳。
    expiresAt: data.expi ? new Date(Date.now() + data.expi * 1000).toISOString() : undefined,
  };
}

export function mvPageURL({ id }) {
  return `https://music.163.com/mv?id=${encodeURIComponent(id)}`;
}
