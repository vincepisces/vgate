// Requires a fresh local VGATE_DEMO process. Never run actions against a real agent.
import { testAccounts } from "./account-test.mjs";
import { chromium } from "playwright-core";
import assert from "node:assert/strict";
const browser = await chromium.launch({ channel: "chrome", headless: true });
try {
  const page = await browser.newPage();
  page.setDefaultTimeout(7000);
  const url = "http://127.0.0.1:8788/";
  const first = await (await page.request.get(url + "api/overview")).json();
  assert.equal(first.Demo, true);
  assert.equal(first.Accounts.length, 0);
  await testAccounts(browser, url, first);
  await page.clock.setFixedTime(new Date(2026, 11, 25, 12));
  await page.goto(url);
  await page.getByText("圣诞快乐").waitFor();
  for (const [day, greeting] of [
    [new Date(2026, 11, 26), "喜迎 2027"],
    [new Date(2027, 0, 1), "2027 新年快乐"],
    [new Date(2027, 0, 8), ""],
    [new Date(2027, 11, 31), "喜迎 2028"],
  ]) {
    await page.clock.setFixedTime(day);
    await page.reload();
    await page.locator(".hero").waitFor();
    assert.equal(await page.locator(".greeting").count(), Number(!!greeting));
    if (greeting)
      assert.equal(await page.locator(".greeting").innerText(), greeting);
  }
  const click = (name, root = page) =>
    root.getByRole("button", { name, exact: true }).click();
  const dialog = page.getByRole("dialog");
  const confirm = async (label = "") => {
    await click("确认" + label, dialog);
    await dialog.waitFor({ state: "hidden" });
  };
  const desktop = page.viewportSize();
  for (const width of [375, 768]) {
    await page.setViewportSize({ width, height: 812 });
    for (const name of ["账号管理", "订阅中心", "协议中心"]) {
      await click(name, page.locator("nav"));
      assert.equal(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= window.innerWidth,
        ),
        true,
        `${name} overflows at ${width}`,
      );
    }
  }
  await page.setViewportSize(desktop);
  for (const p of first.Catalog) {
    const card = page.locator("article").filter({
      has: page.getByRole("heading", { name: p.Name, exact: true }),
    });
    await click("安装", card);
    await confirm("安装");
    await click("账号", card);
    await click("创建账号");
    await dialog.locator("[name=Name]").fill("demo-user");
    const vpn = p.ID === "openvpn";
    const wg = p.ID === "wireguard",
      ips = p.Kind === "sing-box 代理";
    for (const [field, enabled] of [
      ["UploadMbps", wg],
      ["DownloadMbps", wg],
      ["MaxIPs", ips],
    ]) {
      const input = dialog.locator(`[name=${field}]`);
      assert.equal(await input.count(), Number(enabled));
      if (enabled) await input.fill("3");
    }
    const usePassword = dialog.getByRole("checkbox", {
      name: "使用用户名和密码",
    });
    if (vpn) {
      assert.equal(await usePassword.isChecked(), false);
      assert.equal(await dialog.locator("[name=Login]").count(), 0);
    } else assert.equal(await usePassword.count(), 0);
    await confirm();
    await page
      .locator(".accounts")
      .getByText("离线", { exact: true })
      .waitFor();
    assert.equal(await page.locator("td.traffic span").count(), 2);
    assert.equal(
      await page.locator("td.traffic span").first().innerText(),
      "0 B",
    );
    if (wg) {
      await click("用量明细 · demo-user");
      await dialog.getByText("所选时间段暂无流量记录").waitFor();
      await click("关闭", dialog);
    }
    await click("凭据");
    await dialog.locator("textarea").waitFor();
    const content = await dialog.locator("textarea").inputValue();
    const qr = dialog.locator("details svg");
    if (first.Subscribable.includes(p.ID)) {
      assert.equal(await qr.isVisible(), false);
      await dialog.getByText("扫码导入", { exact: true }).click();
      await qr.waitFor({ state: "visible" });
      assert.ok(
        (await qr.locator("path").last().getAttribute("d")).length > 100,
      );
      await dialog.getByText("扫码导入", { exact: true }).click();
    } else assert.equal(await qr.count(), 0);
    if (p.ID === "vmess") {
      assert.ok(content.startsWith("vmess://"));
      const node = JSON.parse(
        Buffer.from(content.slice(8), "base64").toString(),
      );
      assert.equal(node.add, "localhost");
      assert.equal(node.path, "/vgate-ws/vmess");
    } else
      assert.ok(
        content.includes(p.Kind === "本机代理" ? "127.0.0.1" : "localhost"),
      );
    if (p.ID === "vless" || p.ID === "trojan") {
      const node = new URL(content);
      assert.equal(node.protocol, `${p.ID}:`);
      assert.equal(node.searchParams.get("path"), `/vgate-ws/${p.ID}`);
      assert.equal(node.searchParams.get("security"), "tls");
    }
    if (vpn) {
      const profile = await dialog.locator("textarea").inputValue();
      assert.ok(
        profile.includes("<cert>") &&
          profile.includes("<key>") &&
          !profile.includes("auth-user-pass"),
      );
      await click("关闭", dialog);
      await click("更多操作");
      await usePassword.check();
      const login = dialog.locator("[name=Login]"),
        password = dialog.locator("[name=Password]");
      assert.ok(
        (await login.evaluate((el) => el.required)) &&
          (await password.evaluate((el) => el.required)),
      );
      await login.fill("demo-login");
      await password.fill("demo-test-only");
      await click("保存修改");
      await page.getByText("用户名：demo-login", { exact: true }).waitFor();
      await click("凭据");
      await dialog.getByText("demo-login", { exact: true }).waitFor();
      await dialog.getByText("demo-test-only", { exact: true }).waitFor();
      const profile2 = await dialog.locator("textarea").inputValue();
      assert.ok(
        profile2.includes("auth-user-pass") &&
          !profile2.includes("<key>") &&
          !profile2.includes("demo-test-only"),
      );
      await click("关闭", dialog);
      await click("更多操作");
      await usePassword.uncheck();
      await click("保存修改");
      await page.getByText("证书免密", { exact: true }).waitFor();
    } else await click("关闭", dialog);
    if (p.ID === "vless") {
      await click("订阅中心");
      await click("创建订阅");
      await dialog.locator("[name=Name]").fill("demo-sub");
      await dialog.locator("[name=Account]").check();
      await click("创建订阅", dialog);
      await click("订阅链接");
      for (const format of ["auto", "clash", "sing-box", "base64", "uri"]) {
        await dialog.locator("select").selectOption(format);
        const link = await dialog.locator("textarea").inputValue();
        assert.ok(link.startsWith(url + "sub/"));
        const res = await page.request.get(link);
        assert.equal(res.status(), 200);
        if (format === "sing-box")
          assert.equal((await res.json()).outbounds[1].type, "vless");
      }
      await click("关闭", dialog);
      await click("管理订阅");
      page.once("dialog", (d) => d.accept());
      await click("删除订阅", dialog);
      await dialog.waitFor({ state: "hidden" });
      await click("账号管理");
    }
    await click("更多操作");
    if (wg || ips)
      assert.equal(
        await dialog
          .locator(wg ? "[name=UploadMbps]" : "[name=MaxIPs]")
          .inputValue(),
        "3",
      );
    await dialog.locator("[name=Note]").fill("test");
    await click("保存修改");
    await page.getByText("test", { exact: true }).waitFor();
    await click("更多操作");
    await click("停用", dialog);
    await confirm();
    await page
      .locator(".accounts")
      .getByText("已停用", { exact: true })
      .waitFor();
    await click("更多操作");
    await click("删除账号", dialog);
    await confirm();
    await page.getByText("还没有账号").waitFor();
    await click("协议中心");
    for (const action of ["停止", "启动", "重启", "卸载"]) {
      await click("管理", card);
      await click(action + (action === "卸载" ? "协议" : "服务"), dialog);
      await confirm(action);
      await card
        .getByRole("button", {
          name: action === "卸载" ? "安装" : "管理",
          exact: true,
        })
        .waitFor();
    }
    console.log(p.Name, "demo OK");
  }
} finally {
  await browser.close();
}
