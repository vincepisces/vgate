import { useState, useEffect, useRef, type FormEvent } from "react";
import { QRCodeSVG } from "qrcode.react";
import { createRoot } from "react-dom/client";
import { siWireguard, siOpenvpn, siTelegram } from "simple-icons";
import {
  Boxes,
  ChevronsDown,
  Waypoints,
  ShieldEllipsis,
  UsersRound,
  ScrollText,
  ChevronDown,
  Search,
  Download,
  Server,
  Plus,
  MoreHorizontal,
  Settings2,
  Power,
  RefreshCw,
  KeyRound,
  LogOut,
  Copy,
  UserRound,
  LockKeyhole,
  Eye,
  EyeOff,
  LoaderCircle,
  Cpu,
  MemoryStick,
  HardDrive,
  Clock3,
  Info,
  Network as Port,
  Activity,
  Trash2,
  ArrowRight,
  ArrowUpDown,
  ArrowDown,
  ArrowUp,
  Snowflake,
  Sparkles,
  ShieldCheck,
  PackageCheck,
  ArrowUpRight,
  Layers3,
  Send,
  SendHorizontal,
  Waves,
  Zap,
  Fingerprint,
  Cable,
  Globe,
  GlobeLock,
  ShieldHalf,
} from "lucide-react";
import { Network } from "./Network";
import { Modal, Button } from "./ui";
import {
  type Account,
  type Field,
  compareAccounts,
  defaultSort,
  loadSort,
  sortFields,
  sortKey,
  statusOf,
  used,
  monthly,
} from "./accounts";
import "./style.css";

type Protocol = {
  ID: string;
  Name: string;
  Description: string;
  Kind: string;
  Port: number;
  Transport: string;
  Network: string;
};
type Credential = {
  Filename: string;
  Content: string;
  Username: string;
  Password: string;
};
type Data = {
  Demo: boolean;
  Host: string;
  Version: string;
  Catalog: Protocol[];
  Jobs: Record<string, string>;
  Services: Record<string, { State: string; Error: string }>;
  Accounts: Account[];
  Subscriptions: Subscription[];
  Subscribable: string[];
  Events: {
    ID: number;
    Action: string;
    Target: string;
    CreatedAt: string;
    Result: string;
  }[];
  System: {
    OS: string;
    CPU: number;
    Arch: string;
    Ram: number;
    RamGB: number;
    Disk: number;
    DiskGB: number;
    Uptime: number;
    Load: number;
  };
};
type Popup = { kind: string; p?: Protocol; a?: Account; cred?: Credential };
const titles: Record<string, string> = {
  install: "安装",
  start: "启动",
  stop: "停止",
  remove: "卸载",
  restart: "重启",
  create: "创建账号",
  edit: "编辑账号",
  toggle: "更改账号状态",
  reset: "重置凭据",
  delete: "删除账号",
  password: "修改密码",
  export: "连接凭据",
  manage: "服务管理",
};
const states: Record<string, string> = {
  absent: "未安装",
  running: "运行中",
  stopped: "已停止",
  unknown: "连接异常",
};
const tabs = [
  { name: "协议中心", icon: Boxes },
  { name: "账号管理", icon: UsersRound },
  { name: "操作日志", icon: ScrollText },
  { name: "订阅中心", icon: Layers3 },
];
const logos: Record<string, typeof siWireguard> = {
  wireguard: siWireguard,
  openvpn: siOpenvpn,
  mtproxy: siTelegram,
};
const xrayIcons: Record<string, typeof Boxes> = {
  vless: ChevronsDown,
  vmess: Waypoints,
  trojan: ShieldEllipsis,
};
const serviceIcons: Record<string, typeof Boxes> = {
  ...xrayIcons,
  ss: Send,
  ss2022: SendHorizontal,
  hysteria2: Waves,
  tuic: Zap,
  anytls: Fingerprint,
  socks5: Cable,
  http: Globe,
  https: GlobeLock,
  ikev2: ShieldHalf,
};
function Logo({ id }: { id: string }) {
  const icon = logos[id];
  const Symbol = serviceIcons[id] || Boxes;
  return (
    <span className={"protocol-logo " + id}>
      {icon ? (
        <svg viewBox="0 0 24 24" fill={"#" + icon.hex}>
          <path d={icon.path} />
        </svg>
      ) : (
        <Symbol />
      )}
    </span>
  );
}
const date = (v: number | string) =>
  new Date(typeof v === "number" ? v * 1000 : v)
    .toLocaleString("sv-SE")
    .slice(0, 16);
function bytes(n: number) {
  const units = ["B", "KB", "MB", "GB", "TB", "PB"];
  let i = 0;
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024;
    i++;
  }
  return `${Number(n.toFixed(i ? 2 : 0))} ${units[i]}`;
}
function History({ account: x }: { account: Account }) {
  type Day = { Day: string; Up: number; Down: number };
  const [rows, setRows] = useState<Day[]>(),
    [monthly, setMonthly] = useState(false),
    [error, setError] = useState("");
  useEffect(() => {
    api("usage/" + x.ID)
      .then(setRows)
      .catch((e) => setError(e.message));
  }, [x.ID]);
  const buckets = new Map<string, Day>();
  for (const row of rows || []) {
    const Day = row.Day.slice(0, monthly ? 7 : 10);
    const b = buckets.get(Day) || { Day, Up: 0, Down: 0 };
    b.Up += row.Up;
    b.Down += row.Down;
    buckets.set(Day, b);
  }
  return (
    <details>
      <summary className="cursor-pointer text-sm text-blue-700">
        用量统计 · 本月 {bytes(x.MonthUp + x.MonthDown)}
      </summary>
      <div className="row py-2">
        <small>近一年 · UTC · 仅显示有流量的日期</small>
        <select
          aria-label="统计周期"
          value={monthly ? "month" : "day"}
          onChange={(e) => setMonthly(e.target.value === "month")}
        >
          <option value="day">按日</option>
          <option value="month">按月</option>
        </select>
      </div>
      <div className="max-h-52 overflow-auto">
        {error ||
          (!rows
            ? "正在加载"
            : !rows.length
              ? "暂无流量记录"
              : Array.from(buckets.values()).map((d) => (
                  <div className="row py-1 text-sm" key={d.Day}>
                    <span>{d.Day}</span>
                    <span>↑ {bytes(d.Up)}</span>
                    <span>↓ {bytes(d.Down)}</span>
                  </div>
                )))}
      </div>
    </details>
  );
}

function Traffic({ account: x }: { account: Account }) {
  const { State, Since } = x.Connection;
  const online = State === "online";
  const wg = x.Protocol === "wireguard";
  const recent = wg || !!xrayIcons[x.Protocol];
  const pending =
    State === "unknown" && !x.LastSeen && !x.Uploaded && !x.Downloaded;
  return (
    <>
      <td className="connection">
        <span className={`badge ${online ? "running" : State}`}>
          <i className="dot" />
          {online
            ? recent
              ? "近期活跃"
              : "在线"
            : State === "unknown"
              ? "待采集"
              : "离线"}
        </span>
        {Since ? (
          <small>连接于 {date(Since)}</small>
        ) : x.LastSeen && (!online || recent) ? (
          <small>
            {wg ? "握手" : "最近"} {date(x.LastSeen)}
          </small>
        ) : null}
      </td>
      <td className="traffic">
        <b>{pending ? "—" : bytes(x.Uploaded + x.Downloaded)}</b>
        <span>
          <ArrowUp aria-label="上传" />
          {pending ? "—" : bytes(x.Uploaded)}
        </span>
        <span>
          <ArrowDown aria-label="下载" />
          {pending ? "—" : bytes(x.Downloaded)}
        </span>
      </td>
    </>
  );
}
async function api(path: string, body?: object) {
  const r = await fetch("/api/" + path, {
    method: body ? "POST" : "GET",
    headers: { "X-Vgate": "1", "Content-Type": "application/json" },
    body: body ? JSON.stringify(body) : undefined,
  });
  if (r.status === 401 && path !== "login") throw Error("登录已过期");
  const v = await r.json().catch(() => ({ error: "服务暂不可用" }));
  if (!r.ok) throw Error(v.error || "操作失败");
  return v;
}
function Brand() {
  return (
    <span className="brand">
      <img src="/logo.svg" alt="" />
      vgate
    </span>
  );
}
function Login({ refresh }: { refresh: () => void }) {
  const [visible, show] = useState(false),
    [busy, setBusy] = useState(false),
    [err, setErr] = useState("");
  async function login(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setBusy(true);
    try {
      await api("login", Object.fromEntries(new FormData(e.currentTarget)));
      refresh();
    } catch (e) {
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <main className="login">
      <div className="login-box">
        <section>
          <Brand />
          <h1>网络管理面板</h1>
          <p>集中管理 VPN 协议、代理服务与访问账号</p>
          <Network />
        </section>
        <form onSubmit={login}>
          <h2>管理员登录</h2>
          <label>
            用户名
            <div className="input">
              <UserRound />
              <input
                name="Name"
                defaultValue="admin"
                autoComplete="username"
                required
              />
            </div>
          </label>
          <label>
            密码
            <div className="input">
              <LockKeyhole />
              <input
                name="Password"
                autoFocus
                type={visible ? "text" : "password"}
                placeholder="请输入登录密码"
                autoComplete="current-password"
                required
              />
              <button
                type="button"
                aria-label={visible ? "隐藏密码" : "显示密码"}
                onClick={() => show(!visible)}
              >
                {visible ? <EyeOff /> : <Eye />}
              </button>
            </div>
          </label>
          {err && <p className="err">{err}</p>}
          <Button className="w-full h-11" disabled={busy}>
            {busy ? (
              <LoaderCircle className="spin" />
            ) : (
              <>
                登录
                <ArrowRight />
              </>
            )}
          </Button>
        </form>
      </div>
      <small>vgate · 完全开源的 VPN 管理面板 · MIT</small>
    </main>
  );
}
function Host({ data: d }: { data: Data }) {
  const s = d.System;
  return (
    <section className="host card">
      <div className="row">
        <h2>
          <Server />
          服务器状态
        </h2>
        <span>
          {s.OS} · {s.Arch}
        </span>
      </div>
      <div className="meters">
        {[
          {
            icon: Cpu,
            name: "系统负载",
            v: s.Load.toFixed(2),
            suffix: s.CPU + " 核",
          },
          {
            icon: MemoryStick,
            name: "内存占用",
            v: s.Ram != null ? s.Ram.toFixed(1) + "%" : "—",
            suffix: s.RamGB ? s.RamGB.toFixed(1) + " GB" : "",
          },
          {
            icon: HardDrive,
            name: "磁盘占用",
            v: s.Disk?.toFixed(1) + "%",
            suffix: s.DiskGB?.toFixed(1) + " GB",
          },
          {
            icon: Clock3,
            name: "运行时间",
            v: !s.Uptime
              ? "—"
              : s.Uptime < 3600
                ? `${Math.floor(s.Uptime / 60)} 分钟`
                : s.Uptime < 86400
                  ? `${Math.floor(s.Uptime / 3600)} 小时 ${Math.floor((s.Uptime % 3600) / 60)} 分钟`
                  : `${Math.floor(s.Uptime / 86400)} 天 ${Math.floor((s.Uptime % 86400) / 3600)} 小时`,
            suffix: "",
          },
        ].map((x) => (
          <div key={x.name}>
            <span>
              <x.icon />
              {x.name}
            </span>
            <strong>{x.v}</strong> <small>{x.suffix}</small>
          </div>
        ))}
      </div>
    </section>
  );
}
function OpenVPNFields({ account }: { account?: Account }) {
  const wasPassword = !!account && account.AuthMode !== "certificate";
  const existing = wasPassword ? account.Login || account.Name : "";
  const [enabled, setEnabled] = useState(wasPassword);
  const [login, setLogin] = useState(existing);
  const keepPassword = wasPassword && login === existing;
  return (
    <div className="vpn-auth">
      <input
        type="hidden"
        name="AuthMode"
        value={enabled ? "password" : "certificate"}
      />
      <label className="auth-toggle">
        <input
          type="checkbox"
          checked={enabled}
          onChange={(e) => setEnabled(e.target.checked)}
        />
        使用用户名和密码
      </label>
      {enabled ? (
        <>
          <label>
            用户名
            <input
              name="Login"
              autoComplete="off"
              value={login}
              onChange={(e) => setLogin(e.target.value)}
              required
              minLength={2}
              maxLength={32}
              placeholder="2–32 位，可与账号名称不同"
            />
          </label>
          <label>
            {keepPassword ? "新密码（留空保留原密码）" : "密码"}
            <input
              type="password"
              name="Password"
              autoComplete="new-password"
              required={!keepPassword}
              minLength={8}
              maxLength={72}
              placeholder="8–72 位，支持英文字母、数字和符号"
            />
          </label>
        </>
      ) : (
        <p>
          使用独立客户端证书，导入 .ovpn 文件即可连接，无需输入用户名和密码。
        </p>
      )}
      {account && enabled !== wasPassword && (
        <p className="auth-warning">
          切换后原凭据将失效，请重新下载并导入 .ovpn 文件。
        </p>
      )}
    </div>
  );
}
function AccountFields({
  account,
  installed,
  selected,
}: {
  account?: Account;
  installed: Protocol[];
  selected: string;
}) {
  const [protocol, setProtocol] = useState(
    account?.Protocol || selected || installed[0]?.ID,
  );
  return (
    <>
      {!account && (
        <label>
          协议
          <select
            name="Protocol"
            value={protocol}
            onChange={(e) => setProtocol(e.target.value)}
          >
            {installed.map((p) => (
              <option value={p.ID} key={p.ID}>
                {p.Name}
              </option>
            ))}
          </select>
        </label>
      )}
      <label>
        账号名称
        <input
          name="Name"
          disabled={!!account}
          defaultValue={account?.Name}
          required
          maxLength={32}
          placeholder="例如 my-phone"
        />
      </label>
      {protocol === "openvpn" && <OpenVPNFields account={account} />}
      {!account && protocol !== "openvpn" && (
        <label>
          创建数量（批量时追加 -01、-02…）
          <input name="Count" type="number" min={1} max={50} defaultValue={1} />
        </label>
      )}
      <label>
        流量配额（GiB，0 不限）
        <input
          name="Quota"
          type="number"
          step="any"
          min={0}
          max={4194304}
          defaultValue={(account?.Quota || 0) / 2 ** 30}
        />
      </label>
      <label className="auth-toggle">
        <input
          type="checkbox"
          name="Monthly"
          defaultChecked={account?.Monthly}
        />
        每月 1 日重置配额（UTC）
      </label>
      {protocol === "wireguard" &&
        (["UploadMbps", "DownloadMbps"] as const).map((field) => (
          <label key={field}>
            {field === "UploadMbps" ? "上传" : "下载"}限速（Mbps，0 不限）
            <input
              name={field}
              type="number"
              min={0}
              max={10000}
              defaultValue={account?.[field] || 0}
            />
          </label>
        ))}
      {installed.some(
        (p) => p.ID === protocol && p.Kind === "sing-box 代理",
      ) && (
        <label>
          同时在线来源 IP 数（0 不限）
          <input
            name="MaxIPs"
            type="number"
            min={0}
            max={256}
            defaultValue={account?.MaxIPs || 0}
          />
          <small>
            约每 5 秒检查，保留较早的连接。共享公网 IP 的设备算作一个。
          </small>
        </label>
      )}
      {account && <History account={account} />}
    </>
  );
}
type Subscription = {
  ID: number;
  Name: string;
  Enabled: boolean;
  Accounts: number[];
  Expires: number;
};
function Subscriptions({
  data,
  refresh,
  notify,
}: {
  data: Data;
  refresh: () => Promise<void>;
  notify: (text: string) => void;
}) {
  const [edit, show] = useState<Subscription>(),
    [path, setPath] = useState(""),
    [format, setFormat] = useState("auto"),
    [err, setError] = useState(""),
    [waiting, busy] = useState(false),
    [query, search] = useState("");
  const url =
    location.origin + path + (format === "auto" ? "" : "?format=" + format);
  const accounts = data.Accounts.filter((x) =>
    data.Subscribable.includes(x.Protocol),
  );
  const eligible = (x: Account) => statusOf(x, Date.now()) === "已启用";
  function close() {
    show(undefined);
    setError("");
    setPath("");
    setFormat("auto");
  }
  async function act(action: string, s: Subscription) {
    const caution: Record<string, string> = {
      reset: "重置后，所有旧订阅链接将立即失效。",
      delete: "删除后无法恢复此订阅。",
      toggle: s.Enabled ? "停用后将无法更新订阅。" : "",
    };
    if (
      caution[action] &&
      !confirm(caution[action] + " 已下载的账号凭据仍有效。继续吗？")
    )
      return;
    busy(true);
    setError("");
    try {
      const result = await api("subscriptions/" + action, s);
      if (action === "link") {
        setPath(result.Path);
        show(s);
      } else {
        close();
        notify("订阅已更新");
        await refresh();
      }
    } catch (e) {
      setError((e as Error).message);
    } finally {
      busy(false);
    }
  }
  function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!edit) return;
    const fd = new FormData(e.currentTarget);
    const expires = String(fd.get("Expires"));
    void act(edit.ID ? "edit" : "create", {
      ...edit,
      Name: String(fd.get("Name")),
      Accounts: fd.getAll("Account").map(Number),
      Expires: expires ? Math.floor(new Date(expires).getTime() / 1000) : 0,
    });
  }
  const rows = data.Subscriptions.filter((s) =>
    s.Name.toLowerCase().includes(query.trim().toLowerCase()),
  );
  return (
    <>
      <div className="row heading">
        <h1>订阅中心</h1>
        <Button
          disabled={waiting || !accounts.length}
          onClick={() =>
            show({ ID: 0, Name: "", Accounts: [], Enabled: true, Expires: 0 })
          }
        >
          <Plus />
          创建订阅
        </Button>
      </div>
      <div className="toolbar row">
        <span>共 {data.Subscriptions.length} 个订阅</span>
        <div className="input search">
          <Search />
          <input
            type="search"
            placeholder="搜索订阅名称"
            value={query}
            onChange={(e) => search(e.target.value)}
          />
        </div>
      </div>
      {!edit && err && <p className="err">{err}</p>}
      {!rows.length && (
        <div className="card empty">
          {query
            ? "未找到匹配的订阅"
            : accounts.length
              ? "选择多个代理账号，生成一个可更新的订阅链接。"
              : "请先在账号管理中创建支持订阅的代理账号。"}
        </div>
      )}
      <div className="cards">
        {rows.map((s) => {
          const members = accounts.filter(
            (x) => s.Accounts.includes(x.ID) && eligible(x),
          );
          const state = !s.Enabled
            ? "已停用"
            : s.Expires && s.Expires * 1000 <= Date.now()
              ? "已过期"
              : members.length
                ? "有效"
                : "无可用账号";
          return (
            <article className="card sub-card" key={s.ID}>
              <div className="row">
                <h2>{s.Name}</h2>
                <span className={state === "有效" ? "ok" : ""}>{state}</span>
              </div>
              <p>
                {members.length} 个可用账号 · 累计{" "}
                {bytes(
                  members.reduce((n, x) => n + x.Uploaded + x.Downloaded, 0),
                )}
              </p>
              <p>{s.Expires ? date(s.Expires) + " 到期" : "永久有效"}</p>
              <div className="row">
                <Button
                  size="sm"
                  disabled={waiting || state !== "有效"}
                  onClick={() => act("link", s)}
                >
                  订阅链接
                </Button>
                <Button
                  size="sm"
                  disabled={waiting}
                  variant="secondary"
                  onClick={() => show(s)}
                >
                  管理订阅
                </Button>
              </div>
            </article>
          );
        })}
      </div>
      {edit && (
        <Modal
          title={path ? "订阅链接" : edit.ID ? "管理订阅" : "创建订阅"}
          close={() => !waiting && close()}
        >
          {path ? (
            <div className="stack">
              <label>
                客户端格式
                <select
                  value={format}
                  onChange={(e) => setFormat(e.target.value)}
                >
                  {Object.entries({
                    auto: "自动识别",
                    clash: "Clash / Mihomo YAML",
                    "sing-box": "sing-box JSON",
                    base64: "Base64",
                    uri: "URI 列表",
                  }).map(([k, v]) => (
                    <option value={k} key={k}>
                      {v}
                    </option>
                  ))}
                </select>
              </label>
              <QRCodeSVG
                className="mx-auto"
                value={url}
                size={178}
                marginSize={2}
              />
              <textarea
                readOnly
                value={url}
                onFocus={(e) => e.target.select()}
              />
              <p className="auth-warning">
                链接内含访问凭据，请勿公开。撤销订阅不会停用已导入的账号。
              </p>
              <div className="row">
                <Button
                  onClick={() =>
                    navigator.clipboard
                      .writeText(url)
                      .then(() => notify("已复制到剪贴板"))
                      .catch(() => setError("请手动复制"))
                  }
                >
                  <Copy />
                  复制链接
                </Button>
                <a href={url} download rel="noreferrer">
                  下载配置
                </a>
              </div>
            </div>
          ) : (
            <form onSubmit={save}>
              <label>
                订阅名称
                <input
                  required
                  maxLength={48}
                  name="Name"
                  defaultValue={edit.Name}
                />
              </label>
              <label>
                订阅到期时间（留空永久有效）
                <input
                  type="datetime-local"
                  name="Expires"
                  defaultValue={
                    edit.Expires ? date(edit.Expires).replace(" ", "T") : ""
                  }
                />
              </label>
              <fieldset className="stack max-h-56 overflow-auto">
                <legend>关联账号 · 仅下发有效凭据</legend>
                {accounts.map((x) => (
                  <label key={x.ID} className="auth-toggle">
                    <input
                      type="checkbox"
                      name="Account"
                      value={x.ID}
                      defaultChecked={edit.Accounts.includes(x.ID)}
                    />
                    {x.Name} · {x.Protocol}
                    {!eligible(x) && "（不可用）"}
                  </label>
                ))}
              </fieldset>
              {!!edit.ID && (
                <div className="row">
                  {["toggle", "reset", "delete"].map((k, i) => (
                    <Button
                      type="button"
                      key={k}
                      variant="ghost"
                      size="sm"
                      disabled={waiting}
                      onClick={() => act(k, edit)}
                    >
                      {
                        [
                          edit.Enabled ? "停用" : "启用",
                          "重置链接",
                          "删除订阅",
                        ][i]
                      }
                    </Button>
                  ))}
                </div>
              )}
              <Button disabled={waiting}>
                {edit.ID ? "保存修改" : "创建订阅"}
              </Button>
            </form>
          )}
          {err && <p className="err">{err}</p>}
        </Modal>
      )}
    </>
  );
}

function App() {
  const [d, set] = useState<Data>(),
    [auth, login] = useState(true),
    [tab, setTab] = useState(0),
    [menu, setMenu] = useState(false),
    [filter, choose] = useState("全部协议"),
    [q, search] = useState(""),
    [selected, select] = useState(""),
    [accountFilter, filterAccounts] = useState(""),
    [order, setOrder] = useState(loadSort),
    [modal, popup] = useState<Popup>(),
    [loading, wait] = useState(false),
    [err, error] = useState(""),
    [toast, notify] = useState(""),
    [failure, setFailure] = useState("");
  const latest = useRef(0);
  const pending = useRef<
    Record<string, { name: string; action: string; after: number }>
  >({});
  function open(m?: Popup) {
    error("");
    popup(m);
    setMenu(false);
  }
  function go(i: number, protocol = "") {
    setTab(i);
    select(protocol);
    filterAccounts("");
    search("");
    setMenu(false);
    open();
  }
  async function refresh() {
    const id = ++latest.current;
    try {
      const r = await api("overview");
      if (id !== latest.current) return;
      for (const [key, job] of Object.entries(pending.current)) {
        if (!r.Jobs[key]) {
          const result = (r as Data).Events.find(
            (x) =>
              x.ID > job.after &&
              x.Target === job.name &&
              x.Action === job.action &&
              x.Result !== "开始",
          );
          if (result) {
            notify(`${job.name} ${job.action}：${result.Result}`);
            delete pending.current[key];
          }
        }
      }
      set(r);
      login(true);
      setFailure("");
    } catch (e) {
      const msg = (e as Error).message;
      if (msg === "登录已过期") {
        login(false);
        set(undefined);
        open();
      } else setFailure(msg);
    }
  }
  useEffect(() => {
    void refresh();
  }, []);
  useEffect(() => {
    if (!d) return;
    const t = setInterval(
      refresh,
      Object.keys(d.Jobs).length ? 2500 : tab === 1 ? 5000 : 20000,
    );
    return () => clearInterval(t);
  }, [d, tab]);
  useEffect(() => {
    if (!toast) return;
    const t = setTimeout(() => notify(""), 3200);
    return () => clearTimeout(t);
  }, [toast]);
  if (!auth) return <Login refresh={refresh} />;
  if (!d)
    return (
      <div className="empty">
        {failure ? (
          <Button onClick={refresh}>重新连接</Button>
        ) : (
          <LoaderCircle className="spin" />
        )}
      </div>
    );
  const {
    Accounts: accounts,
    Services: services,
    Catalog: list,
    Jobs: jobs,
  } = d;
  const installed = list.filter((x) =>
    ["stopped", "running"].includes(services[x.ID].State),
  );
  const today = new Date();
  const december = today.getMonth() === 11;
  const christmas = december && today.getDate() <= 25;
  const newYear =
    (december && !christmas) || (today.getMonth() === 0 && today.getDate() <= 7)
      ? today.getFullYear() + Number(december)
      : undefined;
  const ports = (p: Protocol) =>
    p.ID === "ikev2" ? "UDP 500 / 4500" : `${p.Transport} ${p.Port}`;
  const has = (p: Protocol) => installed.includes(p);
  const visible = list.filter(
    (p) =>
      (filter === "全部协议" ||
        (filter === "已安装" ? has(p) : services[p.ID].State === "absent")) &&
      (
        p.Name +
        " " +
        p.ID +
        " " +
        ports(p) +
        " " +
        p.Kind +
        " " +
        p.Description +
        (xrayIcons[p.ID] ? " v2ray vray" : "")
      )
        .toLowerCase()
        .includes(q.toLowerCase().trim()),
  );
  const now = today.getTime();
  const names = new Map(list.map((p) => [p.ID, p.Name]));
  function sortBy(field: Field) {
    const next =
      field === order.field ? { field, desc: !order.desc } : defaultSort(field);
    setOrder(next);
    try {
      localStorage.setItem(sortKey, JSON.stringify(next));
    } catch {
      /* Sorting still works when storage is disabled. */
    }
  }
  const Direction = order.desc ? ArrowDown : ArrowUp;
  const rows =
    tab !== 1
      ? []
      : accounts
          .filter(
            (x) =>
              (!selected || x.Protocol === selected) &&
              (!accountFilter ||
                x.Connection.State === accountFilter ||
                statusOf(x, now) === accountFilter) &&
              (x.Name + x.Login + x.Note)
                .toLowerCase()
                .includes(q.trim().toLowerCase()),
          )
          .sort(compareAccounts(order, names, now));
  const { kind = "", p, a, cred } = modal || {};
  async function task(fn: () => Promise<void>) {
    wait(true);
    error("");
    try {
      await fn();
    } catch (e) {
      error((e as Error).message);
    } finally {
      wait(false);
    }
  }
  async function view(x: Account) {
    open({ kind: "export", a: x });
    await task(async () => {
      const v = await api("accounts/export", x);
      open({ kind: "export", a: x, cred: v });
      void refresh();
    });
  }
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const data = Object.fromEntries(new FormData(e.currentTarget));
    await task(async () => {
      if (kind === "password") {
        if (data.New !== data.Confirm) throw Error("两次新密码不一致");
        await api("password", data);
        location.reload();
        return;
      }
      if (p && kind !== "create") {
        await api(`service/${p.ID}/${kind}`, {});
        pending.current[p.ID] = {
          name: p.Name,
          action: titles[kind],
          after: d?.Events[0]?.ID || 0,
        };
        open();
        notify("任务已提交，可在操作日志查看结果");
        const ws = new WebSocket(
          (location.protocol === "https:" ? "wss://" : "ws://") +
            location.host +
            "/api/progress",
        );
        ws.onmessage = ({ data }) => {
          if (!Object.keys(JSON.parse(data)).length) void refresh();
        };
        ws.onclose = () => void refresh();
      } else {
        await api("accounts/" + kind, {
          ID: a?.ID,
          Protocol: a?.Protocol,
          ...data,
          Count: Number(data.Count || 1),
          UploadMbps: Number(data.UploadMbps || 0),
          DownloadMbps: Number(data.DownloadMbps || 0),
          MaxIPs: Number(data.MaxIPs || 0),
          Quota: Math.round(Number(data.Quota || 0) * 2 ** 30),
          Monthly: data.Monthly === "on",
          Expires:
            typeof data.Expires === "string"
              ? data.Expires
                ? Math.floor(new Date(data.Expires).valueOf() / 1000)
                : 0
              : a?.Expires,
        });
        notify(`${titles[kind]}成功`);
        open();
      }
      await refresh();
    });
  }
  function copy(text: string) {
    navigator.clipboard
      .writeText(text)
      .then(() => notify("已复制到剪贴板"))
      .catch(() => error("请手动复制"));
  }
  return (
    <>
      <header>
        <div className="shell bar">
          <button onClick={() => go(0)}>
            <Brand />
          </button>
          <nav>
            {tabs.map(({ name, icon: Icon }, i) => (
              <button
                className={tab === i ? "active" : ""}
                key={i}
                onClick={() => go(i)}
              >
                <Icon />
                {name}
              </button>
            ))}
          </nav>
          <div className="identity">
            <span className="domain">
              <i className={failure ? "dot" : "dot green"} />
              {d.Demo ? "本地演示" : d.Host}
            </span>
            <button onClick={() => setMenu(!menu)}>
              <b>A</b>admin
              <ChevronDown size={15} />
            </button>
            {menu && (
              <>
                <div className="dismiss" onClick={() => setMenu(false)} />
                <div className="menu card">
                  {d.Demo ? (
                    <span>模拟模式，不修改系统</span>
                  ) : (
                    <>
                      <button onClick={() => open({ kind: "password" })}>
                        <KeyRound />
                        修改密码
                      </button>
                      <button
                        onClick={async () => {
                          await api("logout", {});
                          location.reload();
                        }}
                      >
                        <LogOut />
                        退出登录
                      </button>
                    </>
                  )}
                </div>
              </>
            )}
          </div>
        </div>
      </header>
      <main className="shell content">
        {failure && <p className="err">连接中断，正在重试。{failure}</p>}
        {tab === 0 && (
          <section
            className={
              newYear
                ? "hero festive new-year"
                : christmas
                  ? "hero festive"
                  : "hero"
            }
          >
            <Network christmas={christmas} newYear={newYear} />
            <div>
              <h1>
                协议中心
                {newYear && (
                  <span className="greeting">
                    <Sparkles />
                    {december ? `喜迎 ${newYear}` : `${newYear} 新年快乐`}
                  </span>
                )}
                {christmas && (
                  <span className="greeting">
                    <Snowflake />
                    圣诞快乐
                  </span>
                )}
              </h1>
              <p>按需安装和管理 VPN 与代理服务</p>
              <div className="stats">
                {[
                  { icon: PackageCheck, name: "已安装", n: installed.length },
                  {
                    icon: Activity,
                    name: "运行中",
                    n: installed.filter(
                      (x) => services[x.ID].State === "running",
                    ).length,
                  },
                  { icon: UsersRound, name: "账号总数", n: accounts.length },
                ].map((x) => (
                  <span key={x.name}>
                    <x.icon />
                    {x.name}
                    <b>{x.n}</b>
                  </span>
                ))}
              </div>
            </div>
          </section>
        )}
        {tab === 3 ? (
          <Subscriptions data={d} notify={notify} refresh={refresh} />
        ) : (
          <>
            {tab !== 0 && (
              <div className="row heading">
                <h1>{tabs[tab].name}</h1>
                {tab === 1 ? (
                  <Button
                    onClick={() =>
                      installed.length ? open({ kind: "create" }) : go(0)
                    }
                  >
                    <Plus />
                    {installed.length ? "创建账号" : "安装协议"}
                  </Button>
                ) : (
                  <Button variant="secondary" onClick={refresh}>
                    <RefreshCw />
                    刷新
                  </Button>
                )}
              </div>
            )}
            <div
              className={
                tab === 1 ? "toolbar row account-toolbar" : "toolbar row"
              }
            >
              {tab === 0 ? (
                <div className="filters">
                  {["全部协议", "已安装", "未安装"].map((x, i) => (
                    <button
                      className={filter === x ? "chosen" : ""}
                      onClick={() => choose(x)}
                      key={x}
                    >
                      {x}
                      {i === 0 && <small>{list.length}</small>}
                    </button>
                  ))}
                </div>
              ) : tab === 1 ? (
                <div className="account-controls">
                  <select
                    aria-label="筛选协议"
                    value={selected}
                    onChange={(e) => select(e.target.value)}
                  >
                    <option value="">全部协议</option>
                    {installed.map((p) => (
                      <option key={p.ID} value={p.ID}>
                        {p.Name}
                      </option>
                    ))}
                  </select>
                  <select
                    aria-label="筛选状态"
                    value={accountFilter}
                    onChange={(e) => filterAccounts(e.target.value)}
                  >
                    <option value="">全部状态</option>
                    <option value="online">在线 / 近期活跃</option>
                    <option value="offline">离线</option>
                    <option value="unknown">待采集</option>
                    {["已启用", "已停用", "已过期", "配额已用尽"].map((s) => (
                      <option key={s}>{s}</option>
                    ))}
                  </select>
                  <div className="flex gap-1 items-center">
                    <select
                      aria-label="账号排序"
                      value={order.field}
                      onChange={(e) => sortBy(e.target.value as Field)}
                    >
                      {Object.entries(sortFields).map(([key, label]) => (
                        <option key={key} value={key}>
                          {label}
                        </option>
                      ))}
                    </select>
                    <Button
                      variant="secondary"
                      size="icon"
                      className="shrink-0"
                      title={
                        order.desc
                          ? "当前降序，切换为升序"
                          : "当前升序，切换为降序"
                      }
                      aria-label={order.desc ? "切换为升序" : "切换为降序"}
                      onClick={() => sortBy(order.field)}
                    >
                      <Direction />
                    </Button>
                  </div>
                </div>
              ) : (
                <span>最近 200 条操作记录</span>
              )}
              <div className="input search">
                <Search />
                <input
                  type="search"
                  placeholder={
                    ["搜索协议", "搜索账号、用户名或备注", "搜索操作记录"][tab]
                  }
                  value={q}
                  onChange={(e) => search(e.target.value)}
                />
              </div>
            </div>
            {tab === 0 ? (
              <>
                <section className="cards">
                  {visible.map((x) => {
                    const st = services[x.ID].State;
                    const job = jobs[x.ID];
                    return (
                      <article key={x.ID} className="card">
                        <div className="top">
                          <Logo id={x.ID} />
                          <div>
                            <h2>{x.Name}</h2>
                            <small>{x.Kind}</small>
                          </div>
                          <span className={"badge " + st}>
                            <i className="dot" />
                            {states[st]}
                          </span>
                        </div>
                        <p>{services[x.ID].Error || x.Description}</p>
                        <div className="actions row">
                          <span>
                            <Port />
                            {ports(x)}
                          </span>
                          {job ? (
                            <Button size="sm" disabled>
                              <LoaderCircle className="spin" />
                              {job}中
                            </Button>
                          ) : has(x) ? (
                            <div className="flex gap-1">
                              <Button
                                variant="ghost"
                                size="sm"
                                onClick={() => go(1, x.ID)}
                              >
                                账号 <ArrowUpRight />
                              </Button>
                              <Button
                                size="sm"
                                variant="secondary"
                                onClick={() => open({ kind: "manage", p: x })}
                              >
                                <Settings2 />
                                管理
                              </Button>
                            </div>
                          ) : (
                            <Button
                              size="sm"
                              disabled={st === "unknown"}
                              onClick={() => open({ kind: "install", p: x })}
                            >
                              <Download />
                              安装
                            </Button>
                          )}
                        </div>
                      </article>
                    );
                  })}
                </section>
                {!visible.length && (
                  <div className="empty card">
                    <Layers3 />
                    暂无符合条件的协议
                    <Button
                      variant="secondary"
                      onClick={() => {
                        choose("全部协议");
                        search("");
                      }}
                    >
                      查看全部协议
                    </Button>
                  </div>
                )}
                <Host data={d} />
              </>
            ) : tab === 1 ? (
              <div className="card table-wrap accounts">
                {rows.length > 0 && (
                  <div className="traffic-summary">
                    <span>
                      在线 / 账号{" "}
                      <b>
                        {
                          rows.filter((x) => x.Connection.State === "online")
                            .length
                        }{" "}
                        / {rows.length}
                      </b>
                    </span>
                    <span>
                      本月用量{" "}
                      <b>{bytes(rows.reduce((n, x) => n + monthly(x), 0))}</b>
                    </span>
                    <span>
                      累计上传{" "}
                      <b>{bytes(rows.reduce((n, x) => n + x.Uploaded, 0))}</b>
                    </span>
                    <span>
                      累计下载{" "}
                      <b>{bytes(rows.reduce((n, x) => n + x.Downloaded, 0))}</b>
                    </span>
                  </div>
                )}
                {!rows.length ? (
                  <div className="empty">
                    <UsersRound />
                    {accounts.length
                      ? "未找到匹配的账号"
                      : installed.length
                        ? "还没有账号"
                        : "安装协议后即可创建账号"}
                  </div>
                ) : (
                  <table>
                    <thead>
                      <tr>
                        {(
                          [
                            "name",
                            "protocol",
                            "status",
                            "connection",
                            "total",
                            "expiry",
                          ] as const
                        ).map((field) => {
                          const active = order.field === field;
                          const Icon = active ? Direction : ArrowUpDown;
                          return (
                            <th
                              key={field}
                              aria-sort={
                                active
                                  ? order.desc
                                    ? "descending"
                                    : "ascending"
                                  : undefined
                              }
                            >
                              <button onClick={() => sortBy(field)}>
                                {sortFields[field]}
                                <Icon />
                              </button>
                            </th>
                          );
                        })}
                        <th>操作</th>
                      </tr>
                    </thead>
                    <tbody>
                      {rows.map((x) => {
                        const status = statusOf(x, now);
                        return (
                          <tr key={x.ID}>
                            <td>
                              <strong>{x.Name}</strong>
                              {order.field === "created" && (
                                <small className="block">
                                  创建于 {date(x.CreatedAt)}
                                </small>
                              )}
                              {order.field === "last" && (
                                <small className="block">
                                  {x.LastSeen
                                    ? `最近 ${date(x.LastSeen)}`
                                    : "暂无活跃记录"}
                                </small>
                              )}
                              {x.Protocol === "openvpn" && (
                                <small className="block">
                                  {x.AuthMode === "certificate"
                                    ? "证书免密"
                                    : `用户名：${x.Login || x.Name}`}
                                </small>
                              )}
                              <small className="block">{x.Note}</small>
                              {(x.UploadMbps > 0 || x.DownloadMbps > 0) && (
                                <small className="block">
                                  限速 ↑{x.UploadMbps || "∞"} ↓
                                  {x.DownloadMbps || "∞"} Mbps
                                </small>
                              )}
                              {x.MaxIPs > 0 && (
                                <small className="block">
                                  同时在线 ≤ {x.MaxIPs} 个 IP
                                </small>
                              )}
                              {x.Quota > 0 && (
                                <small className="block">
                                  {x.Monthly ? "本月" : "累计"} {bytes(used(x))}{" "}
                                  / {bytes(x.Quota)} ·{" "}
                                  {Math.floor((used(x) / x.Quota) * 100)}%
                                </small>
                              )}
                            </td>
                            <td>
                              <span className="flex items-center gap-2">
                                <Logo id={x.Protocol} />
                                {names.get(x.Protocol)}
                              </span>
                            </td>
                            <td>
                              <span
                                className={
                                  "badge " +
                                  (status === "已启用" ? "running" : "stopped")
                                }
                              >
                                <i className="dot" />
                                {status}
                              </span>
                            </td>
                            <Traffic account={x} />
                            <td className="expiry">
                              {x.Expires ? date(x.Expires) : "永久有效"}
                            </td>
                            <td>
                              <Button
                                variant="ghost"
                                size="sm"
                                disabled={status !== "已启用"}
                                onClick={() => view(x)}
                              >
                                <KeyRound />
                                凭据
                              </Button>
                              <Button
                                variant="ghost"
                                size="icon"
                                aria-label="更多操作"
                                onClick={() => open({ kind: "edit", a: x })}
                              >
                                <MoreHorizontal />
                              </Button>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                )}
                {rows.length > 0 && (
                  <p className="sampling">
                    每 5 秒刷新 · 从客户端角度统计上传和下载，短连接可能漏计。
                    {rows.some((x) => x.Protocol === "wireguard") &&
                      "WireGuard 在 3 分钟内有握手视为在线。"}
                    {rows.some((x) => xrayIcons[x.Protocol]) &&
                      "Xray 账号在 3 分钟内有流量视为近期活跃。"}
                  </p>
                )}
              </div>
            ) : (
              <div className="card table-wrap">
                <table>
                  <thead>
                    <tr>
                      {["操作时间", "操作类型", "目标", "结果"].map((s) => (
                        <th key={s}>{s}</th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {d.Events.filter((x) =>
                      (x.Action + x.Target + x.Result)
                        .toLowerCase()
                        .includes(q.toLowerCase()),
                    ).map((x) => (
                      <tr key={x.ID}>
                        <td>{date(x.CreatedAt)}</td>
                        <td>{x.Action}</td>
                        <td>{x.Target}</td>
                        <td
                          className={
                            x.Result === "成功"
                              ? "ok"
                              : x.Result === "开始"
                                ? ""
                                : "err"
                          }
                        >
                          {x.Result}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
                {!d.Events.length && <div className="empty">暂无操作记录</div>}
              </div>
            )}
          </>
        )}
        <footer>
          <span>
            vgate <span>v{d.Version} · </span>
            <a
              href="https://github.com/vincepisces/vgate"
              target="_blank"
              rel="noopener noreferrer"
            >
              GitHub · MIT 开源
            </a>
          </span>
          <button onClick={refresh}>
            <RefreshCw />
            刷新状态
          </button>
        </footer>
      </main>
      {modal && (
        <Modal
          title={(p ? p.Name + " · " : "") + titles[kind]}
          close={() => !loading && open()}
        >
          <form onSubmit={submit}>
            {p && kind === "manage" ? (
              <>
                <div className="info">
                  {states[services[p.ID].State]} · {ports(p)} ·{" "}
                  {accounts.filter((x) => x.Protocol === p.ID).length} 个账号
                </div>
                <div className="stack">
                  <Button type="button" onClick={() => go(1, p.ID)}>
                    <UsersRound />
                    管理账号
                  </Button>
                  {(services[p.ID].State === "running"
                    ? ["restart", "stop"]
                    : ["start"]
                  ).map((k) => (
                    <Button
                      key={k}
                      type="button"
                      variant="secondary"
                      onClick={() => open({ kind: k, p })}
                    >
                      <Power />
                      {titles[k]}服务
                    </Button>
                  ))}
                  <Button
                    variant="ghost"
                    type="button"
                    className="text-red-600"
                    onClick={() => open({ kind: "remove", p })}
                  >
                    <Trash2 />
                    卸载协议
                  </Button>
                </div>
              </>
            ) : p ? (
              <>
                <p>
                  确定要{titles[kind]} {p.Name} 服务吗？
                </p>
                <div className="info">
                  <Info />
                  {d.Demo
                    ? "本地模拟操作，不会修改服务器。"
                    : kind === "install"
                      ? p.Kind === "本机代理"
                        ? `将校验并安装 sing-box。仅监听 127.0.0.1:${p.Port}，不开放公网端口。`
                        : p.Kind === "sing-box 代理"
                          ? `将校验并安装 sing-box，放行 ${ports(p)}。TLS 服务读取站点证书，续签后请重启对应服务。`
                          : xrayIcons[p.ID]
                            ? "将从 GitHub 下载并校验 Xray-core。服务通过站点的 HTTPS 443 端口接入，不新增公网端口。请确保域名证书有效并支持 WebSocket。"
                            : `将安装依赖并启动服务，放行 ${ports(p)} 端口。${p.Network ? `启用 IPv4 转发与 NAT，使用网段 ${p.Network}。` : ""}请确认云防火墙允许该端口。`
                      : kind === "remove"
                        ? "移除托管服务和网络规则，保留系统依赖与配置归档。"
                        : "操作可能中断现有连接。"}
                </div>
              </>
            ) : kind === "password" ? (
              <>
                {[
                  ["Old", "原密码"],
                  ["New", "新密码（至少 12 位）"],
                  ["Confirm", "确认新密码"],
                ].map(([n, l]) => (
                  <label key={n}>
                    {l}
                    <input
                      name={n}
                      type="password"
                      required
                      autoComplete={
                        n === "Old" ? "current-password" : "new-password"
                      }
                      minLength={n === "Old" ? 1 : 12}
                    />
                  </label>
                ))}
              </>
            ) : kind === "export" ? (
              cred ? (
                <>
                  <p>{a?.Name} · 仅向账号本人提供以下内容</p>
                  {a && d.Subscribable.includes(a.Protocol) && (
                    <div className="info">
                      在支持 {list.find((x) => x.ID === a.Protocol)?.Name}{" "}
                      的客户端中扫码或复制链接导入。使用 WebSocket +
                      TLS，请保持证书校验开启。
                      <details className="mt-2">
                        <summary className="cursor-pointer font-medium">
                          扫码导入
                        </summary>
                        <QRCodeSVG
                          className="mx-auto mt-2 h-auto max-w-full"
                          title="客户端导入二维码"
                          value={cred.Content}
                          level="M"
                          marginSize={4}
                          size={288}
                        />
                        <p className="mt-1 text-center">
                          二维码包含完整凭据，请勿公开。
                        </p>
                      </details>
                    </div>
                  )}
                  {a?.Protocol === "openvpn" && !cred.Password && (
                    <p className="info">
                      证书免密连接。配置文件包含私钥，请妥善保管。
                    </p>
                  )}
                  {[
                    ["用户名", cred.Username],
                    ["密码", cred.Password],
                  ].map(
                    ([label, value]) =>
                      value && (
                        <label key={label}>
                          {label}
                          <button
                            type="button"
                            className="flex items-center gap-2 text-left break-all"
                            onClick={() => copy(value)}
                          >
                            {value}
                            <Copy className="shrink-0" />
                          </button>
                        </label>
                      ),
                  )}
                  <textarea readOnly rows={7} value={cred.Content} />
                  <div className="flex justify-end gap-2">
                    <Button
                      type="button"
                      variant="secondary"
                      onClick={() => copy(cred.Content)}
                    >
                      <Copy />
                      复制
                    </Button>
                    {cred.Filename && (
                      <Button
                        type="button"
                        onClick={() => {
                          const url = URL.createObjectURL(
                            new Blob([cred.Content], { type: "text/plain" }),
                          );
                          const link = document.createElement("a");
                          link.href = url;
                          link.download = cred.Filename;
                          link.click();
                          setTimeout(() => URL.revokeObjectURL(url), 1000);
                        }}
                      >
                        <Download />
                        下载配置
                      </Button>
                    )}
                  </div>
                </>
              ) : loading ? (
                <LoaderCircle className="spin" />
              ) : null
            ) : kind === "create" || kind === "edit" ? (
              <>
                <AccountFields
                  account={a}
                  installed={installed}
                  selected={selected}
                />
                <label>
                  备注
                  <input
                    name="Note"
                    maxLength={100}
                    defaultValue={a?.Note}
                    placeholder="选填"
                  />
                </label>
                <label>
                  到期时间（留空永久有效）
                  <input
                    type="datetime-local"
                    name="Expires"
                    defaultValue={
                      a?.Expires ? date(a.Expires).replace(" ", "T") : ""
                    }
                  />
                </label>
                {a && (
                  <div className="row">
                    {["toggle", "reset", "delete"].map((k) => (
                      <Button
                        key={k}
                        type="button"
                        variant="ghost"
                        size="sm"
                        className={k === "delete" ? "text-red-600" : ""}
                        onClick={() => open({ kind: k, a })}
                      >
                        {k === "toggle"
                          ? a.Enabled
                            ? "停用"
                            : "启用"
                          : titles[k]}
                      </Button>
                    ))}
                  </div>
                )}
              </>
            ) : (
              <p>
                确定要
                {kind === "toggle"
                  ? a?.Enabled
                    ? "停用"
                    : "启用"
                  : titles[kind]}
                「{a?.Name}」吗？{kind !== "toggle" && " 原凭据将立即失效。"}
              </p>
            )}
            {err && <p className="err">{err}</p>}
            {!["manage", "export"].includes(kind) && (
              <div className="buttons">
                <Button
                  type="button"
                  disabled={loading}
                  variant="secondary"
                  onClick={() => open()}
                >
                  取消
                </Button>
                <Button
                  disabled={loading}
                  variant={
                    ["remove", "delete", "stop"].includes(kind)
                      ? "danger"
                      : "primary"
                  }
                >
                  {loading && <LoaderCircle className="spin" />}
                  {kind === "edit"
                    ? "保存修改"
                    : "确认" + (p ? titles[kind] : "")}
                </Button>
              </div>
            )}
          </form>
        </Modal>
      )}
      {toast && (
        <div className="toast">
          <Info />
          {toast}
        </div>
      )}
    </>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
