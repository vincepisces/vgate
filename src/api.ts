export async function api(path: string, body?: object) {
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
