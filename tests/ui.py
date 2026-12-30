import os,subprocess,time,tempfile,pathlib,cv2,base64,numpy as np,sys,json,urllib.request
from playwright.sync_api import sync_playwright
from PIL import Image
path=pathlib.Path(__file__).resolve().parent
def qa(d):
 with sync_playwright() as pw:
  br=pw.chromium.launch(args=['--no-proxy-server'])
  pc=br.new_page(viewport={'width':1320,'height':850})
  phoneBr=pw.webkit.launch(executable_path=os.environ['WEBKIT'],proxy={"server":"http://127.0.0.1:1","bypass":"localhost,127.0.0.1," + os.getenv("TEST_HOST","127.0.0.1") + ""}) if os.getenv('WEBKIT') else br
  ph=phoneBr.new_page(viewport={'width':390,'height':844},is_mobile=True,has_touch=True,user_agent='Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1')
  errors=[]
  for pg in (pc,ph):
   pg.on('pageerror',lambda e:errors.append(str(e)))
   pg.on('console',lambda m: print('console',m.text[:180]) if m.type=='error' else None)
   pg.set_default_timeout(9000)
  def snap(pg,fn):
   pg.screenshot(path=path/(fn+'.png'),full_page=True)
   assert pg.evaluate("document.documentElement.scrollWidth<=window.innerWidth"),fn
  try:
   pc.goto((d/'local').read_text())
   pc.wait_for_selector('#wifi')
   snap(pc,'pc')
   pc.click('#bt');pc.wait_for_timeout(300);snap(pc,'bt')
   assert pc.is_disabled('#start')
   pc.click('#usb');pc.wait_for_timeout(300);snap(pc,'usb')
   pc.click('#wifi');pc.wait_for_timeout(350)
   pc.click('#start')
   pc.wait_for_selector('#qr')
   b64=pc.get_attribute('#qr','src').split(',')[1]
   img=cv2.imdecode(np.frombuffer(base64.b64decode(b64),dtype=np.uint8),0)
   url=cv2.QRCodeDetector().detectAndDecode(img)[0]
   assert url and url.startswith('http://') and len(url.split('#')[1])==64
   ph.goto(url)
   ph.click('#join')
   pc.wait_for_selector('#allow')
   assert ph.inner_text('#verify')==pc.inner_text('#code') and len(pc.inner_text('#code'))==6
   print('QR verified')
   pc.click('#allow')
   ph.wait_for_selector('#transfer')
   assert ph.evaluate("api('frame').catch(e=>e.message)")=='请先在电脑允许控制'
   assert ph.evaluate("api('input',{key:'none'}).catch(e=>e.message)")=='请先在电脑允许控制'
   assert ph.evaluate("api('exit').catch(e=>e.message)")=='操作不可用'
   print('permissions OK')
   ph.reload();ph.wait_for_selector('#transfer')
   payload=os.urandom(2256789)
   ph.set_input_files('#picker',[{'name':'测试文件.bin','mimeType':'application/octet-stream','buffer':payload},{'name':'空文件.txt','mimeType':'text/plain','buffer':b''}])
   pc.wait_for_selector('text=空文件.txt')
   assert (d/'测试文件.bin').read_bytes()==payload and (d/'空文件.txt').stat().st_size==0
   pc.set_input_files('#picker',{'name':'电脑文件.bin','mimeType':'application/octet-stream','buffer':payload})
   ph.wait_for_selector('text=电脑文件.bin')
   with ph.expect_download() as dl:ph.get_by_text('保存',exact=True).click()
   assert pathlib.Path(dl.value.path()).read_bytes()==payload
   print('multichunk file and empty OK')
   pc.click('#textTab');pc.fill('#content','来自电脑 <img onerror=alert(1)>');pc.click('#send');ph.wait_for_selector('text=来自电脑')
   ph.click('#textTab');ph.fill('#content','来自手机');ph.click('#send');pc.wait_for_selector('text=来自手机')
   pc.click('#fileTab');ph.click('#fileTab');snap(pc,'linked');snap(ph,'phone')
   pc.click('#controlTab');ph.click('#controlTab');snap(pc,'controls');snap(ph,'pcontrol')
   ph.click('#present');pc.wait_for_selector('#next');pc.click('#next');ph.wait_for_selector('#stage');assert ph.inner_text('#slideText').startswith('来自电脑')
   pc.click('#deskTab')
   import io
   buf=io.BytesIO()
   Image.new("RGB",(32,32),"#87cdce").save(buf,format="PNG")
   pc.set_input_files('#picker',{'name':'sample.png','mimeType':'image/png','buffer':buf.getvalue()})
   pc.wait_for_selector('text=sample.png');pc.click('#controlTab');pc.click('#next')
   ph.wait_for_selector('#slide[src^="blob:"]');ph.wait_for_timeout(200)
   assert ph.evaluate("document.querySelector('#slide').naturalWidth===32")
   ph.click('#endStage');print('presentation OK')
   pc.click('#grant');pc.click('#ok')
   ph.wait_for_selector('#frame[src^="blob:"]');ph.wait_for_timeout(300);assert ph.evaluate("document.querySelector('#frame').naturalWidth>0")
   print('screen size',ph.evaluate("[document.querySelector('#frame').naturalWidth,document.querySelector('#frame').naturalHeight]"))
   pc.click('#stopControl');ph.wait_for_selector('#pad',state='hidden')
   assert ph.evaluate("api('frame').catch(e=>e.message)")=='请先在电脑允许控制'
   print('revoke OK')
   pc.reload();pc.wait_for_selector('#detach')
   pc.click('#detach');pc.click('#ok');ph.wait_for_selector('#welcome')
   pc.click('#stop');pc.wait_for_selector('#wifi')
   pc.click('#exit');pc.click('#ok');pc.wait_for_selector('#welcome')
   assert not errors,errors
   print('UI PASS')
  finally:
   print('errors',errors)
   for pg in (pc,ph):print(pg.locator('body').inner_text()[:450])
   br.close()
with tempfile.TemporaryDirectory(dir=path) as d:
 d=pathlib.Path(d)
 exe=path.parent/'harness.test.exe'
 proc=subprocess.Popen([exe,'-test.run','TestDashboard'],env=dict(os.environ,NEAR_UI=str(d)))
 try:
  for i in range(100):
   if (d/'local').exists():break
   time.sleep(.05)
  qa(d)
 finally:
  (d/'finish').touch()
  proc.wait(10)
