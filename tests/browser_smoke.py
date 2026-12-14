"""Run against a fresh local demo database: python tests/browser_smoke.py."""
import os
import io
import zipfile
from pathlib import Path
from playwright.sync_api import sync_playwright

base = os.getenv("LEGALSTUDIO_TEST_URL", "http://127.0.0.1:18767")
channel = os.getenv("LEGALSTUDIO_BROWSER", "chromium")
with sync_playwright() as p:
    browser = p.chromium.launch(headless=True, **({"channel": channel} if channel != "chromium" else {}))
    page = browser.new_page(viewport={"width": 1500, "height": 950}, accept_downloads=True)
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.on("dialog", lambda d: d.accept())
    button = lambda name: page.get_by_role("button", name=name, exact=True)
    page.goto(base)
    button("项目负责人").click()
    page.wait_for_selector(".shell")
    button("任务与文书").click()
    page.wait_for_selector("table")
    page.locator("input[type=search]").fill("不存在的文书")
    assert page.locator("tbody tr:visible").count() == 0
    page.locator("input[type=search]").fill("")
    button("我的标注").click()
    button("继续标注").click()
    page.wait_for_selector("#paper")
    assert page.locator(".graphnode").count() == 9
    if page.locator("#component-select").count():
        page.locator("#component-select").select_option("0")
        assert page.locator(".graphnode").count() < 9
        page.locator("#component-select").select_option("-1")
    # Unicode character selections use DOM Range rather than simulated text input.
    page.evaluate("""()=>{let p=document.querySelector('#paper'),n=p.firstChild;
       let r=document.createRange();r.setStart(n,0);r.setEnd(n,17);
       let s=getSelection();s.removeAllRanges();s.addRange(r);
       p.dispatchEvent(new MouseEvent('mouseup',{bubbles:true}))}""")
    button("＋ 非命题").click()
    page.locator("dialog select[name=tag]").select_option("争议焦点")
    button("保存标注").click()
    page.wait_for_function("!document.querySelector('#modal').open")
    button("正式提交").click()
    page.wait_for_function("document.querySelector('.workhead .pill')?.textContent==='已提交'")
    button("← 返回").click()
    button("人工裁定").click()
    button("查看候选与裁定").click()
    button("采用全部").first.click()
    page.wait_for_selector(".workhead")
    button("发布最终版").click()
    page.wait_for_function("document.querySelector('.workhead .pill')?.textContent==='已发布'")
    button("← 返回").click()
    button("任务与文书").click()
    button("新建重标").wait_for()
    button("我的标注").click()
    button("对照").click()
    page.wait_for_selector("dialog[open] .comparison")
    button("×").click()
    button("成果中心").click()
    button("生成成果包").click()
    button("生成成果").click()
    button("下载 ZIP").wait_for(timeout=20000)
    with page.expect_download() as d:
        button("下载 ZIP").click()
    with zipfile.ZipFile(d.value.path()) as z:
        required = {"annotation.json", "annotation.xlsx", "diagram.svg", "diagram.png", "diagram.jpg",
                    "working-text.txt", "manifest.json", "guideline.json"}
        assert required <= set(z.namelist())
        with zipfile.ZipFile(io.BytesIO(z.read("annotation.xlsx"))) as x:
            assert all(f"xl/worksheets/sheet{i}.xml" in x.namelist() for i in range(1, 4))
    assert not errors, errors
    print(f"{channel}: task search, annotation, components, submit, review, comparison and export passed")
    browser.close()
