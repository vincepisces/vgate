import { useEffect, useState } from "react";
import { Download, RefreshCw } from "lucide-react";
import { type Account, bytes, monthly, total, used } from "./accounts";
import { api } from "./api";
import { Modal, Button } from "./ui";

type Day = { Day: string; Up: number; Down: number };
const sum = (d: Day) => d.Up + d.Down;
const iso = (date: Date) => date.toISOString().slice(0, 10);
function shift(day: string, days: number, months = 0) {
  const date = new Date(day + "T00:00:00Z");
  date.setUTCMonth(date.getUTCMonth() + months);
  date.setUTCDate(date.getUTCDate() + days);
  return iso(date);
}
function group(rows: Day[], byMonth: boolean) {
  const buckets = new Map<string, Day>();
  for (const row of rows) {
    const Day = byMonth ? row.Day.slice(0, 7) : row.Day;
    const b = buckets.get(Day) || { Day, Up: 0, Down: 0 };
    b.Up += row.Up;
    b.Down += row.Down;
    buckets.set(Day, b);
  }
  return Array.from(buckets.values()).sort((a, b) =>
    b.Day.localeCompare(a.Day),
  );
}
function download(id: number, start: string, end: string, rows: Day[]) {
  const csv = [
    "日期(UTC),上传(B),下载(B),合计(B)",
    ...rows.map((d) => [d.Day, d.Up, d.Down, sum(d)].join(",")),
  ].join("\r\n");
  const link = document.createElement("a");
  link.href = URL.createObjectURL(
    new Blob(["\ufeff", csv], { type: "text/csv;charset=utf-8" }),
  );
  link.download = `vgate-${id}-${start}_${end}.csv`;
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 1000);
}

function Trend({
  rows,
  start,
  end,
  byMonth,
}: {
  rows: Day[];
  start: string;
  end: string;
  byMonth: boolean;
}) {
  const [hover, setHover] = useState("");
  const values = new Map(rows.map((r) => [r.Day, r]));
  const keys: string[] = [];
  // Keep gaps on the time axis without treating missing samples as observed zeros.
  for (
    let day = byMonth ? start.slice(0, 7) + "-01" : start;
    day <= end;
    day = byMonth ? shift(day, 0, 1) : shift(day, 1)
  )
    keys.push(byMonth ? day.slice(0, 7) : day);
  const peak = Math.max(...rows.map(sum));
  const active = values.get(hover);
  return (
    <div className="trend">
      <div className="row">
        <b>{byMonth ? "月" : "日"}用量趋势</b>
        <small>
          {hover
            ? `${hover} · ${active ? `↑ ${bytes(active.Up)}  ↓ ${bytes(active.Down)}` : "无记录"}`
            : `最高 ${bytes(peak)}`}
        </small>
      </div>
      <div
        className="trend-bars"
        aria-hidden="true"
        onPointerLeave={() => setHover("")}
      >
        {keys.map((key) => {
          const d = values.get(key);
          return (
            <div
              key={key}
              onPointerEnter={() => setHover(key)}
              onPointerDown={() => setHover(key)}
            >
              {d && (
                <>
                  <i style={{ height: `${(d.Up / peak) * 100}%` }} />
                  <i style={{ height: `${(d.Down / peak) * 100}%` }} />
                </>
              )}
            </div>
          );
        })}
      </div>
      <div className="row">
        <small>{start}</small>
        <small>{end}</small>
      </div>
    </div>
  );
}

export function Usage({
  account: x,
  protocol,
  close,
}: {
  account: Account;
  protocol: string;
  close: () => void;
}) {
  const today = iso(new Date()),
    first = today.slice(0, 7) + "-01",
    earliest = shift(today, 0, -12);
  const [range, setRange] = useState("近 7 天"),
    [byMonth, setByMonth] = useState(false),
    [from, setFrom] = useState(shift(today, -6)),
    [to, setTo] = useState(today),
    [rows, setRows] = useState<Day[]>(),
    [error, setError] = useState(""),
    [retry, setRetry] = useState(0);
  const ranges: Record<string, [string, string]> = {
    "近 7 天": [shift(today, -6), today],
    "近 30 天": [shift(today, -29), today],
    本月: [first, today],
    上月: [shift(first, 0, -1), shift(first, -1)],
    近一年: [earliest, today],
    自定义: [from, to],
  };
  const [start, end] = ranges[range];
  const valid =
    start.length === 10 &&
    end.length === 10 &&
    start >= earliest &&
    end <= today &&
    start <= end;
  useEffect(() => {
    let current = true;
    api("usage/" + x.ID)
      .then((data: Day[]) => {
        if (!Array.isArray(data)) throw Error("用量数据不可用");
        if (current) {
          setRows(data);
          setError("");
        }
      })
      .catch((e) => {
        if (current) setError(e.message);
      });
    return () => {
      current = false;
    };
  }, [x.ID, x.Uploaded, x.Downloaded, today, retry]);
  const days = (rows || []).filter((d) => d.Day >= start && d.Day <= end);
  const buckets = group(days, byMonth);
  const up = days.reduce((n, d) => n + d.Up, 0),
    down = days.reduce((n, d) => n + d.Down, 0);
  const peak = days.reduce<Day | undefined>(
    (best, d) => (!best || sum(d) > sum(best) ? d : best),
    undefined,
  );
  const percent = x.Quota ? (used(x) * 100) / x.Quota : 0;
  return (
    <Modal title="用量明细" close={close}>
      <div className="usage-panel">
        <div className="row usage-identity">
          <strong>{x.Name}</strong>
          <small>{protocol}</small>
        </div>
        <div className="usage-quota">
          <div className="row">
            <span>本月 {bytes(monthly(x))}</span>
            <span>累计 {bytes(total(x))}</span>
          </div>
          {x.Quota > 0 ? (
            <>
              <progress
                aria-label="配额使用率"
                value={Math.min(100, percent)}
                max="100"
              />
              <div className="row">
                <span>
                  {x.Monthly ? "月度" : "累计"}配额 {bytes(x.Quota)} · 已用{" "}
                  {Math.floor(percent)}%
                </span>
                <span>剩余 {bytes(Math.max(0, x.Quota - used(x)))}</span>
              </div>
            </>
          ) : (
            <small>不限流量</small>
          )}
        </div>
        <div className="usage-controls">
          <select
            aria-label="统计范围"
            value={range}
            onChange={(e) => {
              setRange(e.target.value);
              setByMonth(e.target.value === "近一年");
            }}
          >
            {Object.keys(ranges).map((r) => (
              <option key={r}>{r}</option>
            ))}
          </select>
          <select
            aria-label="统计周期"
            value={byMonth ? "month" : "day"}
            onChange={(e) => setByMonth(e.target.value === "month")}
          >
            <option value="day">按日</option>
            <option value="month">按月</option>
          </select>
          <Button
            size="icon"
            variant="ghost"
            aria-label="刷新明细"
            onClick={() => setRetry((n) => n + 1)}
          >
            <RefreshCw />
          </Button>
          <Button
            size="sm"
            variant="secondary"
            disabled={!valid || !buckets.length || !!error}
            onClick={() => download(x.ID, start, end, buckets)}
          >
            <Download />
            CSV
          </Button>
        </div>
        {range === "自定义" && (
          <div className="usage-dates">
            <label>
              起始日期
              <input
                type="date"
                min={earliest}
                max={today}
                value={from}
                onChange={(e) => setFrom(e.target.value)}
              />
            </label>
            <label>
              结束日期
              <input
                type="date"
                min={earliest}
                max={today}
                value={to}
                onChange={(e) => setTo(e.target.value)}
              />
            </label>
          </div>
        )}
        {!valid ? (
          <p className="err">请选择近一年内有效的起止日期。</p>
        ) : error ? (
          <p className="err" role="alert">
            {error}，请刷新明细重试。
          </p>
        ) : !rows ? (
          <p>正在加载…</p>
        ) : !peak ? (
          <p>所选时间段暂无流量记录</p>
        ) : (
          <>
            <div className="usage-totals">
              <div>
                区间合计<b>{bytes(up + down)}</b>
              </div>
              <div>
                ↑ 上传<b>{bytes(up)}</b>
              </div>
              <div>
                ↓ 下载<b>{bytes(down)}</b>
              </div>
            </div>
            <Trend
              key={`${start}-${end}-${byMonth}`}
              rows={buckets}
              start={start}
              end={end}
              byMonth={byMonth}
            />
            <div className="row usage-peak">
              <span>有流量 {days.length} 天</span>
              <span>
                单日峰值 {peak.Day} · {bytes(sum(peak))}
              </span>
            </div>
            <div
              className="usage-table"
              key={`${range}-${start}-${end}-${byMonth}`}
            >
              <table aria-label="流量记录">
                <thead>
                  <tr>
                    <th>{byMonth ? "月份" : "日期"} (UTC)</th>
                    <th>上传</th>
                    <th>下载</th>
                    <th>合计</th>
                  </tr>
                </thead>
                <tbody>
                  {buckets.map((d) => (
                    <tr key={d.Day}>
                      <td>{d.Day}</td>
                      {[d.Up, d.Down, sum(d)].map((v, i) => (
                        <td key={i} title={`${v} B`}>
                          {bytes(v)}
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </>
        )}
        <small>
          按 UTC 汇总客户端流量。表格和 CSV
          仅含有流量的日期，采样中断或短连接可能漏计。
        </small>
      </div>
    </Modal>
  );
}
