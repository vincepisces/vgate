import assert from "node:assert/strict";

// Isolated browser context with synthetic traffic, never edits accounts.
export async function testAccounts(browser, url, first) {
  assert.equal(first.Demo, true);
  const page = await browser.newPage();
  page.setDefaultTimeout(5000);
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const data = structuredClone(first);
  data.Services.wireguard.State = "running";
  data.Services.openvpn.State = "running";
  const base = {
    Protocol: "wireguard",
    Login: "",
    Note: "",
    Enabled: true,
    Expires: 0,
    Quota: 0,
    Monthly: false,
    Uploaded: 0,
    Downloaded: 0,
    MonthUp: 0,
    MonthDown: 0,
    LastSeen: 0,
    Connection: { State: "offline" },
    UploadMbps: 0,
    DownloadMbps: 0,
    MaxIPs: 0,
  };
  data.Accounts = [
    {
      ...base,
      ID: 3,
      Name: "user-10",
      CreatedAt: "2027-01-03T00:00:00Z",
      Uploaded: 100,
      Downloaded: 5000,
      MonthUp: 100,
      MonthDown: 200,
      Monthly: true,
      Quota: 600,
      LastSeen: 1799000000,
      Connection: { State: "online" },
    },
    {
      ...base,
      ID: 2,
      Name: "user-2",
      CreatedAt: "2027-01-02T00:00:00Z",
      Expires: 1805000000,
      Protocol: "openvpn",
      AuthMode: "certificate",
      Downloaded: 4000,
      MonthDown: 4000,
      Quota: 5000,
      Note: "test",
    },
    {
      ...base,
      ID: 1,
      Name: "user-1",
      CreatedAt: "2027-01-01T00:00:00Z",
      Expires: 1800000000,
      Enabled: false,
      Uploaded: 800,
      MonthUp: 800,
    },
  ];
  await page.route("**/api/overview", (r) => r.fulfill({ json: data }));
  await page.clock.setFixedTime(new Date("2027-01-03T23:30:00Z"));
  await page.goto(url);
  const accounts = () =>
    page.getByRole("button", { name: "账号管理", exact: true }).click();
  await accounts();
  const order = page.getByLabel("账号排序");
  const names = async (...ids) =>
    assert.deepEqual(
      await page.locator(".accounts td strong").allTextContents(),
      ids.map((i) => "user-" + i),
    );
  await names(10, 2, 1);
  await page.getByRole("button", { name: "账号名称" }).click();
  await names(1, 2, 10);
  await page.getByLabel("切换为降序").click();
  await names(10, 2, 1);
  for (const [field, ids] of Object.entries({
    protocol: [2, 10, 1],
    status: [10, 2, 1],
    connection: [10, 2, 1],
    last: [10, 2, 1],
    expiry: [1, 2, 10],
    up: [1, 10, 2],
    down: [10, 2, 1],
    total: [10, 2, 1],
    quota: [2, 10, 1],
    month: [2, 1, 10],
  })) {
    await order.selectOption(field);
    await names(...ids);
    if (field === "expiry") {
      await page.getByLabel("切换为降序").click();
      await names(2, 1, 10);
    }
  }
  await page.reload();
  await accounts();
  await names(2, 1, 10);
  await page.getByLabel("筛选协议").selectOption("wireguard");
  await names(1, 10);
  await page.getByLabel("筛选状态").selectOption("offline");
  await names(1);
  await page.getByLabel("筛选状态").selectOption("");
  await page.getByRole("searchbox").fill("user-10");
  await names(10);
  await page.getByRole("searchbox").clear();
  await page.getByLabel("筛选协议").selectOption("");
  for (const width of [320, 375, 768, 1024, 1280]) {
    await page.setViewportSize({ width, height: 880 });
    assert.ok(
      await page.evaluate(
        () =>
          document.documentElement.scrollWidth <= innerWidth &&
          document.querySelector(".accounts").scrollWidth <=
            document.querySelector(".accounts").clientWidth,
      ),
      `account overflow ${width}`,
    );
  }
  let fail = true;
  await page.route("**/api/usage/3", (r) =>
    fail
      ? r.fulfill({ status: 500, json: { error: "查询失败" } })
      : r.fulfill({
          json: [
            { Day: "2027-01-03", Up: 60, Down: 150 },
            { Day: "2027-01-01", Up: 40, Down: 50 },
            { Day: "2026-12-28", Up: 0, Down: 400 },
            { Day: "2026-12-27", Up: 0, Down: 4400 },
          ],
        }),
  );
  await page.getByRole("button", { name: "用量明细 · user-10" }).click();
  const dialog = page.getByRole("dialog", { name: "用量明细" });
  await dialog.getByRole("alert").waitFor();
  fail = false;
  await dialog.getByLabel("刷新明细").click();
  await dialog.locator("table").waitFor();
  const totals = () => dialog.locator(".usage-totals b").allTextContents();
  assert.deepEqual(await totals(), ["700 B", "100 B", "600 B"]);
  assert.equal(
    await dialog.getByRole("progressbar").getAttribute("value"),
    "50",
  );
  assert.equal(await dialog.locator(".trend-bars > div").count(), 7);
  await dialog.getByText("单日峰值 2026-12-28 · 400 B").waitFor();
  const range = dialog.getByLabel("统计范围");
  await range.selectOption("本月");
  assert.deepEqual(await totals(), ["300 B", "100 B", "200 B"]);
  await range.selectOption("上月");
  assert.equal(await dialog.locator("tbody tr").count(), 2);
  await range.selectOption("近一年");
  assert.equal(await dialog.locator("tbody tr").count(), 2);
  const event = page.waitForEvent("download");
  await dialog.getByRole("button", { name: "CSV" }).click();
  const csv = await event;
  const { readFile } = await import("node:fs/promises");
  assert.deepEqual(
    (await readFile(await csv.path(), "utf8")).split("\r\n").slice(1),
    ["2027-01,100,200,300", "2026-12,0,4800,4800"],
  );
  await range.selectOption("自定义");
  const from = dialog.getByLabel("起始日期"),
    to = dialog.getByLabel("结束日期");
  await from.fill("2027-01-02");
  await to.fill("2027-01-01");
  await dialog.getByText("请选择近一年内有效的起止日期。").waitFor();
  assert.ok(await dialog.getByRole("button", { name: "CSV" }).isDisabled());
  await to.fill("2027-01-02");
  await dialog.getByText("所选时间段暂无流量记录").waitFor();
  await from.fill("2026-12-27");
  await to.fill("2027-01-03");
  assert.equal(await dialog.locator("tbody tr").count(), 4);
  for (const width of [1280, 375, 320]) {
    await page.setViewportSize({ width, height: 880 });
    assert.ok(
      await dialog.evaluate((el) => el.scrollWidth <= el.clientWidth),
      `usage overflow ${width}`,
    );
    if (process.env.VGATE_SCREEN_DIR)
      await page.screenshot({
        path: `${process.env.VGATE_SCREEN_DIR}/usage-${width}.png`,
      });
  }
  await dialog.getByLabel("关闭").click();
  await page
    .locator(".accounts tr")
    .filter({ hasText: "user-10" })
    .getByLabel("更多操作")
    .click();
  const edit = page.getByRole("dialog", { name: "编辑账号" });
  await edit.locator("[name=Note]").fill("unsaved");
  await edit.getByRole("button", { name: /用量明细/ }).click();
  await dialog.locator("table").waitFor();
  await dialog.getByLabel("关闭").click();
  assert.equal(await edit.locator("[name=Note]").inputValue(), "unsaved");
  await edit.getByLabel("关闭").click();
  if (process.env.VGATE_SCREEN_DIR) {
    for (const name of ["账号管理", "协议中心"]) {
      await page.getByRole("button", { name, exact: true }).click();
      for (const width of [1280, 375, 320]) {
        await page.setViewportSize({ width, height: 880 });
        await page.screenshot({
          path: `${process.env.VGATE_SCREEN_DIR}/${name}-${width}.png`,
        });
      }
    }
  }
  assert.deepEqual(errors, []);
  await page.close();
  console.log(
    "Account sorting, persistence, filters, UTC usage, CSV export and responsive layout OK",
  );
}
