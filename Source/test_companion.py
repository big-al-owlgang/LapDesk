"""Run the shipped companion worker against the Go receiver using mocked tabs.
Pass --browser for a Chromium profile that allows unpacked extensions.
Every HTTPS request is intercepted. No real DataAnnotation session is used.
"""
import os, sys
from contextlib import nullcontext
from pathlib import Path
import subprocess
import tempfile
from playwright.sync_api import sync_playwright

base = Path(__file__).resolve().parent
ext = base.parent / 'Companion'
with tempfile.TemporaryDirectory() as d, (sync_playwright() if '--browser' in sys.argv else nullcontext()) as p:
    program = Path(d) / ('companion-test.exe' if os.name=='nt' else 'companion-test')
    subprocess.run(['go', 'test', '-buildvcs=false', '-c', '-o', str(program), '.'], cwd=base, check=True)
    server = subprocess.Popen([program, '-test.v', '-test.run=^TestLiveCompanion$'],
                              env={**os.environ,'LAPDESK_COMPANION_TEST':'1'},
                              stdout=subprocess.PIPE, text=True)
    try:
        assert 'RUN' in server.stdout.readline()
        assert 'listening' in server.stdout.readline()
        if '--browser' not in sys.argv:
            subprocess.run(['node','test_companion.js'],cwd=base,check=True)
        else:
            context = p.chromium.launch_persistent_context(
                str(Path(d)/'profile'), executable_path=os.getenv('CHROMIUM',p.chromium.executable_path),
                headless=True, ignore_default_args=['--disable-extensions'], args=['--no-sandbox',f'--disable-extensions-except={ext}',f'--load-extension={ext}'])
            context.route('https://**/*', lambda r: r.fulfill(body='<title>Example task</title>', content_type='text/html'))
            worker = (context.service_workers or [context.wait_for_event('serviceworker',timeout=8000)])[0]
            def verify(opened):
                title=worker.evaluate('async()=>{await refresh();return chrome.action.getTitle({})}')
                assert ('Connected' in title and ('tab open' in title)==opened),title
                context.pages[0].wait_for_timeout(250)
            verify(False)
            home=context.pages[0]
            home.goto('https://dataannotation.tech.example.invalid/')
            verify(False)
            task=context.new_page()
            task.goto('https://app.dataannotation.tech/workers/tasks/sample')
            home.bring_to_front()
            verify(True)
            task.close()
            verify(False)
            context.close()
        assert server.wait(timeout=5)==0
        print(server.stdout.read().strip())
        print('Background tab detected, unrelated site ignored and last tab closure received.')
    finally:
        if server.poll() is None:
            server.terminate()
            server.wait(timeout=5)
