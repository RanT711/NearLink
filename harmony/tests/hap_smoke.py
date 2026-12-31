"""Protocol test only. ArkWeb, the native picker and HTTP bridge are simulated."""
import argparse
import base64
import json
import os
import subprocess
import tempfile
import time
import urllib.error
import urllib.request
import zipfile
from pathlib import Path

from playwright.sync_api import sync_playwright


def check(hap, harness):
    with tempfile.TemporaryDirectory() as work:
        folder = Path(work)
        with zipfile.ZipFile(hap) as z:
            assert z.testzip() is None
            assert z.getinfo("ets/modules.abc").file_size > 0
            page = folder / "index.html"
            page.write_bytes(z.read("resources/rawfile/index.html"))
        server = subprocess.Popen([str(harness.resolve()), "-test.run", "^TestDashboard$"],
                                  env=dict(os.environ, NEAR_UI=str(folder)))
        try:
            for _ in range(160):
                if (folder / "local").exists():
                    break
                time.sleep(.05)
            with sync_playwright() as pw:
                browser = pw.chromium.launch(args=["--no-proxy-server"])
                desktop = browser.new_page()
                phone = browser.new_page(viewport={"width": 388, "height": 826}, has_touch=True)
                errors = []
                phone.on("pageerror", lambda e: errors.append(str(e)))
                phone.on("console", lambda m: print(m.text[:150]) if m.type == 'error' else None)
                phone.set_default_timeout(12000)
                desktop.goto((folder / "local").read_text())
                desktop.click("#start", timeout=6000)
                desktop.wait_for_selector("#qr")
                address = desktop.inner_text("#address").strip()
                opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
                html = opener.open(address, timeout=4).read().decode()
                key = html.split('data-mode="')[1].split('"')[0]
                assert len(key) == 64
                sample = os.urandom(2 * 1048576 + 83)
                target = bytearray()
                def bridge(packet):
                    c = json.loads(packet)
                    op = c['op']
                    if op == 'post':
                        req = urllib.request.Request(address+'api', data=base64.b64decode(c['data']),
                                   headers={'X-NearLink':'1','X-Peer':c['peer'],
                                            'Content-Type':'application/octet-stream'})
                        try:
                            with opener.open(req,timeout=10) as response:
                                return dict(status=response.status,data=base64.b64encode(response.read()).decode())
                        except urllib.error.HTTPError as e:
                            return dict(status=e.code)
                    if op == 'choose':
                        return dict(items=[dict(name="手机测试.bin",size=len(sample)),dict(name="空文件.txt",size=0)])
                    if op == 'read':
                        start = c['offset']
                        return dict(data=base64.b64encode(sample[start:start+c['length']]).decode())
                    if op == 'save':
                        target.clear()
                        return dict(opened=True)
                    if op == 'write':
                        target.extend(base64.b64decode(c['data']))
                    return {}
                phone.expose_function("testBridge",bridge)
                phone.add_init_script("""(()=>{
                  const parts=new Map()
                  globalThis.NearDevice={
                    identity:()=>'%s',
                    send:(id,data,last)=>{
                      if(data.length>65536)throw Error('Oversized frame')
                      parts.set(id,(parts.get(id)||'')+data)
                      if(last){
                        testBridge(parts.get(id)).then(result=>{
                          const s=JSON.stringify(result)
                          for(let i=0;i<s.length;i+=65536)nearReply(id,s.slice(i,i+65536),i+65536>=s.length)
                        })
                        parts.delete(id)
                      }
                    }
                  }
                })()""" % key)
                phone.goto(page.as_uri())
                phone.click("#join")
                desktop.wait_for_selector("#allow",timeout=7500)
                assert phone.inner_text("#verify") == desktop.inner_text("#code")
                print("pairing OK",desktop.inner_text('#peerName'))
                desktop.click("#allow")
                phone.wait_for_selector("#transfer")
                assert "请先" in phone.evaluate("api('frame').catch(e=>e.message)")
                phone.click("#drop")
                desktop.wait_for_selector("text=空文件.txt",timeout=16000)
                assert (folder/'手机测试.bin').read_bytes()==sample
                assert (folder/'空文件.txt').stat().st_size==0
                desktop.set_input_files('#picker',{'name':'电脑测试.bin','mimeType':'application/octet-stream','buffer':sample})
                phone.get_by_text('保存',exact=True).click()
                phone.get_by_text('文件已保存',exact=True).wait_for(timeout=15000)
                assert target==sample,(len(target),len(sample))
                print("bidirectional",len(sample),"bytes and empty OK")
                desktop.click('#textTab')
                desktop.fill('#content','来自电脑的测试')
                desktop.click('#send')
                phone.wait_for_selector('text=来自电脑的测试')
                phone.click('#textTab')
                phone.fill('#content','鸿蒙发出文字')
                phone.click('#send')
                desktop.wait_for_selector('text=鸿蒙发出文字')
                phone.click('#controlTab')
                desktop.click('#controlTab')
                phone.click('#present')
                desktop.click('#next',timeout=6000)
                phone.wait_for_selector('#stage')
                assert phone.inner_text("#slideText")=='来自电脑的测试'
                phone.click('#endStage')
                desktop.click('#grant')
                desktop.click('#ok')
                phone.wait_for_selector('#frame[src^="blob:"]')
                for _ in range(60):
                    if phone.evaluate("document.getElementById('frame').naturalWidth>0"):
                        break
                    phone.wait_for_timeout(100)
                phone.wait_for_timeout(200)
                assert phone.evaluate("document.querySelector('#frame').naturalWidth>0")
                desktop.click('#stopControl')
                desktop.wait_for_selector('#warning',state='hidden',timeout=5000)
                print('revoke sent')
                phone.wait_for_selector('#pad',state='hidden')
                assert "请先" in phone.evaluate("api('frame').catch(e=>e.message)")
                phone.evaluate("nearLeave()")
                desktop.wait_for_selector("#qr",timeout=6000)
                assert not errors,errors
                print('PASS text, presentation, preview, revoke, leave')
                browser.close()
        finally:
            (folder/'finish').touch()
            server.wait(10)


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('hap',type=Path)
    parser.add_argument('harness',type=Path)
    args = parser.parse_args()
    check(args.hap,args.harness)
