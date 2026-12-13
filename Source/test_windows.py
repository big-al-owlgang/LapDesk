"""Windows-only integration check. Use a disposable desktop and synthetic data.
Run with LAPDESK_DESKTOP_TEST=1 and pass the path to the test build.
"""
import ctypes as c
from ctypes.wintypes import RECT
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time

if os.name != 'nt' or os.getenv('LAPDESK_DESKTOP_TEST') != '1':
    sys.exit('Requires an isolated Windows desktop with LAPDESK_DESKTOP_TEST=1.')

user=c.windll.user32
window_callback=c.WINFUNCTYPE(c.c_int,c.c_void_p,c.c_void_p)
user.IsWindowVisible.argtypes=[c.c_void_p]
user.IsIconic.argtypes=[c.c_void_p]
user.PostMessageW.argtypes=[c.c_void_p,c.c_uint,c.c_size_t,c.c_ssize_t]
user.GetWindowThreadProcessId.argtypes=[c.c_void_p,c.POINTER(c.c_ulong)]
user.GetWindowTextW.argtypes=[c.c_void_p,c.c_wchar_p,c.c_int]
user.GetWindowRect.argtypes=[c.c_void_p,c.POINTER(RECT)]
app=Path(sys.argv[1]).resolve()

def windows(process):
    found={}
    def collect(hwnd,_):
        pid=c.c_ulong()
        user.GetWindowThreadProcessId(hwnd,c.byref(pid))
        if pid.value==process.pid:
            title=c.create_unicode_buffer(300)
            user.GetWindowTextW(hwnd,title,300)
            if title.value:
                found[title.value]=hwnd
        return True
    user.EnumWindows(window_callback(collect),0)
    return found

def until(condition,process,what,seconds=18):
    start=time.monotonic()
    while time.monotonic()-start<seconds:
        if process.poll() is not None:raise RuntimeError('Early exit during '+what)
        result=condition()
        if result:return result
        time.sleep(0.1)
    raise RuntimeError('Timed out on '+what+' '+str(list(windows(process))))

def test_choice(action):
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as temp:
        path=Path(temp)/'Lapdesk-3'/'time.json'
        path.parent.mkdir()
        now=int(time.time()*1000)
        # A previously stopped draft with a saved snooze, due in 6 seconds.
        stop=now-180000
        first={'p':0,'draft':True,'s':stop-330000,'e':stop,'idleStop':5,'resumeAt':now+6000}
        sample={'open':0,'selected':0,'version':2,'projects':['Sample'],'laps':[first],
                'profiles':[{'date':'2026-01-01','rate':3000,'book':{}}],'log':[],'tray':True}
        path.write_text(json.dumps(sample))
        def read():
            return json.loads(path.read_text(encoding='utf-8'))
        process=subprocess.Popen([app],env={**os.environ,'LOCALAPPDATA':temp})
        try:
            hwnd=until(lambda:next((h for k,h in windows(process).items() if 'Last lap' in k),0),process,'open draft')
            until(lambda:'resumePrompt' in read(),process,'WebView initialization')
            area,window=RECT(),RECT()
            assert user.SystemParametersInfoW(0x30,0,c.byref(area),0)
            assert user.GetWindowRect(hwnd,c.byref(window))
            assert area.left<=window.left and area.top<=window.top and window.right<=area.right and window.bottom<=area.bottom
            assert user.PostMessageW(hwnd,0x112,0xf020,0) # SC_MINIMIZE
            until(lambda:user.IsIconic(hwnd),process,'minimize')
            popup=until(lambda:windows(process).get('Lapdesk · Inactivity'),process,'native popup')
            until(lambda:user.IsWindowVisible(popup),process,'show prompt')
            at=int(time.time()*1000)
            assert user.PostMessageW(popup,0x111,action,0) # WM_COMMAND to this test dialog
            if action==6:
                until(lambda:len(read()['laps'])==2,process,'start fresh lap')
                assert at<=read()['laps'][1]['s']<=int(time.time()*1000)
            elif action==2:
                until(lambda:read()['laps'][0]['resumeAt']>=at+120000,process,'snooze')
            else:
                until(lambda:read()['laps'][0].get('reviewIdle'),process,'manual review')
                until(lambda:user.IsWindowVisible(hwnd) and not user.IsIconic(hwnd),process,'restore window')
            state=read()
            assert state['laps'][0]['e']==stop and state['open']==0 and not state['log']
            assert len(state['laps'])==(2 if action==6 else 1)
            print('Verified native response and on-disk entry',action)
        finally:
            # A test entry intentionally remains unsaved. This process always
            # owns only the synthetic records in the temporary directory.
            if process.poll() is None:process.terminate()
            process.wait(timeout=8)

for action in (2,4,6):
    test_choice(action)

def test_work_window():
    from playwright.sync_api import sync_playwright
    with sync_playwright() as p, tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as temp:
        browser=p.chromium.launch(headless=False)
        page=browser.new_page()
        page.set_content('<title>DataAnnotation · Sample work</title><p>Synthetic browser window</p>')
        path=Path(temp)/'Lapdesk-3'/'time.json'
        path.parent.mkdir()
        state={'version':2,'projects':[],'profiles':[],'laps':[],'log':[],'tray':True,'daMode':'titles','daInterval':1}
        path.write_text(json.dumps(state))
        process=subprocess.Popen([app],env={**os.environ,'LOCALAPPDATA':temp})
        try:
            hwnd=until(lambda:next((h for k,h in windows(process).items() if 'Project timer' in k),0),process,'open timer')
            until(lambda:'resumePrompt' in json.loads(path.read_text()),process,'WebView initialization')
            user.PostMessageW(hwnd,0x112,0xf020,0)
            until(lambda:user.IsIconic(hwnd),process,'minimize')
            popup=until(lambda:windows(process).get('Lapdesk · Work reminder'),process,'browser title reminder',78)
            assert user.PostMessageW(popup,0x111,6,0)
            until(lambda:user.IsWindowVisible(hwnd) and not user.IsIconic(hwnd),process,'open timer')
            saved=json.loads(path.read_text())
            assert saved.get('open') is None and saved['laps']==[] and saved['log']==[]
            print('Verified browser title reminder, tray restore and no automatic lap')
        finally:
            if process.poll() is None:process.terminate()
            process.wait(timeout=8)
            browser.close()

test_work_window()
