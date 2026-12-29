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
    expiry: [1, 2, 10],
    up: [1, 10, 2],
    down: [10, 2, 1],
    total: [10, 2, 1],
    quota: [2, 10, 1],
    month: [2, 1, 10],
  })) {
    await order.selectOption(field);
    await names(...ids);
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
  assert.deepEqual(errors, []);
  await page.close();
  console.log("Account sorting, persistence, filters and responsive layout OK");
}
