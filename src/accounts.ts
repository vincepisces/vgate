export type Account = {
  ID: number;
  Name: string;
  Protocol: string;
  AuthMode: string;
  Login: string;
  Note: string;
  Enabled: boolean;
  Expires: number;
  Quota: number;
  UploadMbps: number;
  DownloadMbps: number;
  MaxIPs: number;
  MonthUp: number;
  MonthDown: number;
  Monthly: boolean;
  Uploaded: number;
  Downloaded: number;
  LastSeen: number;
  Connection: { State: "online" | "offline" | "unknown"; Since: number };
  CreatedAt: string;
};
export const monthly = (x: Account) => x.MonthUp + x.MonthDown;
export const total = (x: Account) => x.Uploaded + x.Downloaded;
export const used = (x: Account) => (x.Monthly ? monthly(x) : total(x));
export function statusOf(x: Account, now: number) {
  return !x.Enabled
    ? "已停用"
    : x.Expires && x.Expires * 1000 <= now
      ? "已过期"
      : x.Quota > 0 && used(x) >= x.Quota
        ? "配额已用尽"
        : "已启用";
}
export const sortFields = {
  created: "创建时间",
  name: "账号名称",
  protocol: "协议",
  status: "账号状态",
  connection: "连接状态",
  last: "最近活跃",
  month: "本月用量",
  total: "累计用量",
  up: "累计上传",
  down: "累计下载",
  quota: "配额使用率",
  expiry: "到期时间",
};
export type Field = keyof typeof sortFields;
export type Sort = { field: Field; desc: boolean };
export function defaultSort(field: Field): Sort {
  return {
    field,
    desc: !["name", "protocol", "expiry", "status"].includes(field),
  };
}
export const sortKey = "vgate.accountSort";
export function loadSort(): Sort {
  try {
    const value = JSON.parse(localStorage.getItem(sortKey) || "null");
    if (
      typeof value?.field === "string" &&
      Object.hasOwn(sortFields, value.field) &&
      typeof value.desc === "boolean"
    )
      return value;
  } catch {
    /* Private browser or invalid stored preference. */
  }
  return defaultSort("created");
}
const collator = new Intl.Collator("zh-CN", {
  numeric: true,
  sensitivity: "base",
});
export function compareAccounts(
  { field, desc }: Sort,
  protocols: Map<string, string>,
  now: number,
) {
  function value(x: Account) {
    switch (field) {
      case "name":
        return x.Name;
      case "protocol":
        return protocols.get(x.Protocol) || x.Protocol;
      case "status":
        return ["已启用", "已停用", "已过期", "配额已用尽"].indexOf(
          statusOf(x, now),
        );
      case "connection":
        return { online: 2, offline: 1, unknown: 0 }[x.Connection.State];
      case "created":
        return Date.parse(x.CreatedAt);
      case "last":
        return x.LastSeen || null;
      case "month":
        return monthly(x);
      case "total":
        return total(x);
      case "up":
        return x.Uploaded;
      case "down":
        return x.Downloaded;
      case "quota":
        return x.Quota ? used(x) / x.Quota : null;
      case "expiry":
        return x.Expires || null;
    }
  }
  return (a: Account, b: Account) => {
    const x = value(a),
      y = value(b);
    // Missing dates and unlimited quotas always sort last, in either direction.
    if (x === null || y === null)
      return Number(x === null) - Number(y === null) || b.ID - a.ID;
    const diff =
      typeof x === "number" && typeof y === "number"
        ? x - y
        : collator.compare(String(x), String(y));
    return (
      (desc ? -diff : diff) ||
      (field === "created" && !desc ? a.ID - b.ID : b.ID - a.ID)
    );
  };
}

export function bytes(n: number) {
  const units = ["B", "KB", "MB", "GB", "TB", "PB"];
  let i = 0;
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024;
    i++;
  }
  return `${Number(n.toFixed(i ? 2 : 0))} ${units[i]}`;
}
