"""Browser integration checks for the Windows UI, using simulated native bindings."""
from pathlib import Path
from playwright.sync_api import sync_playwright
import os, csv, io, json
base=Path(__file__).resolve().parent
html=(base/'app.html').read_text()
for marker,name in [('/*DESIGN*/','design.css'),('/*PLANCSS*/','planner.css'),('/*PLAN*/','plan.js'),('/*PLANNER*/','planner.js'),('/*LEDGER*/','ledger.js'),('/*UI*/','ui.js')]:
    html=html.replace(marker,(base/name).read_text())
errors=[]
def receive_dialog(d):
    if d.type!='confirm':errors.append(d.message)
    d.accept()
with sync_playwright() as tool:
    b=tool.chromium.launch(executable_path=os.environ.get('CHROMIUM','/usr/bin/chromium'),args=['--no-sandbox'])
    page=b.new_page(viewport={'width':1090,'height':790},timezone_id='America/New_York')
    page.set_default_timeout(3500)
    page.context.grant_permissions(['clipboard-write','clipboard-read'],origin='http://localhost:3617')
    page.on('pageerror',lambda e:errors.append(str(e)))
    page.on('dialog',receive_dialog)
    page.add_init_script("""
    window.mock=+new Date(2026,10,4,9)
    Date.now=()=>mock
    window.planReminder=async(key,plan)=>{window.nativePlan=plan}
    window.showResume=async(key,id)=>{window.lastPrompt=id}
    window.showSaveFailure=async()=>{window.revealFailedSave=true}
    window.testCount=0
    window.testWorkPopup=async()=>testCount++
    window.workStatus=async()=>({text:JSON.parse(window.name).daMode==='extension'?'Connected. DataAnnotation tab found. Next reminder in about 25m 00s.':'Matching browser window found. Next reminder in about 8m 55s.',canTest:true})
    window.idleChecks=0
    window.idleStatus=async()=>{idleChecks++;return {stop:window.pendingIdle,issue:window.idleWarning}}
    window.makeStop=e=>{
        const d=JSON.parse(window.name),i=d.laps.length-1
        return {i,p:d.open,s:d.laps[i].s,e,minutes:d.idleMinutes}
    }
    window.recordNativeStop=stop=>{
        const d=JSON.parse(window.name)
        Object.assign(d.laps[stop.i],{e:stop.e,idleStop:stop.minutes})
        window.name=JSON.stringify(d)
    }
    window.setNotesOpen=async(key,open)=>window.notesGuard=open
    window.readState=async()=>window.name||'{"version":2,"projects":[],"laps":[],"multi":false}'
    window.persist=async(key,s,restoring)=>{
        if(window.fail)throw 'Simulated failure'
        window.name=s
        window.restored=restoring
        if(window.racingStop){
            const stop=window.racingStop
            window.racingStop=null
            recordNativeStop(stop)
            return stop
        }
    }
    window.clearLapHistory=async(key,s,p)=>{window.cleared=p;await persist(key,s,false)}
    window.backupStatus=async()=>({timestamp:mock,issue:''})
    window.listBackups=async()=>['Lapdesk-20261104T144000.000Z.json']
    window.loadBackup=async()=>window.snapshot
    window.showBackups=async()=>window.shown=true
    window.exportFile=async(key,kind,s)=>window.result=s
    """)
    page.route('http://localhost:3617/',lambda route:route.fulfill(body=html,content_type='text/html'))
    page.goto('http://localhost:3617/')
    def click(selector):
        page.click(selector)
        for n in range(800):
            if page.evaluate('!busy && (!editor||(!editor.closing&&!editor.writing))'): return
            page.wait_for_timeout(15)
        raise Exception('Save not complete: '+selector)
    ev=page.evaluate
    fill=page.fill
    def screenshot(name):
        if os.getenv('PREVIEW'):
            ev("document.getElementById('msg').textContent='';latestBackup.timestamp=mock-mock%60000;updateFoot()")
            page.screenshot(path=str(Path(os.environ['PREVIEW'])/(name+'.png')),full_page=not page.locator('#modal').is_visible())
    def add(name,rate):
        click('#new');fill('#name',name)
        assert page.input_value('#beginDate')==ev('localDate(mock)')
        fill('#rate',rate);click('#confirm')
        assert page.is_disabled('#project')
    def lap(ms):
        click('#toggle')
        assert page.is_disabled('#save')
        ev('mock+='+str(ms));click('#toggle')
        assert page.is_enabled('#save')
    def load(data):
        ev('s=>window.name=s',json.dumps(data));page.reload()
        page.wait_for_function("document.getElementById('project').options.length>0")
    def copy_entry(index):
        btn=page.locator('.copyEntry').nth(index)
        btn.click()
        page.wait_for_function('n=>document.querySelectorAll(".copyEntry")[n].innerText.trim()==="Copied"',arg=index)
        # Paste with the keyboard into a separate field inside the modal.
        ev('''()=>{const field=document.createElement("textarea");field.id="pasteTest";document.getElementById("form").append(field);field.focus()}''')
        page.keyboard.press('Control+v')
        page.wait_for_function('document.getElementById("pasteTest").value.length>0')
        result=page.input_value('#pasteTest')
        ev("document.getElementById('pasteTest').remove()")
        return result
    def export(kind):
        click('#export');page.select_option('#which',kind);click('#confirm')
        return list(csv.DictReader(io.StringIO(ev('result'))))
    assert ev('roundMinutes(30000,"even")===0 && roundMinutes(30001,"even")===1 && roundMinutes(90000,"even")===2')
    assert ev('roundMinutes(30999,"31")===0 && roundMinutes(31000,"31")===1 && roundMinutes(90000,"31")===1')
    assert ev('rateCents("25.50")===2550 && rateCents(".40")===40 && breakdown(10000).deposit===6000')
    click('#settings');page.select_option('#rule','31');click('#confirm')
    add('Response review','30.00')
    assert ev('db.open===0 && db.log.length===0 && selected().date==="2026-11-04"')
    assert page.is_hidden('#new') and page.is_disabled('#settings')
    click('#toggle')
    assert ev('!!running(db) && db.open===0')
    assert ev('''()=>{try{begin(db,1);return false}catch(e){return true}}''')
    assert ev('''()=>{try{saveProject(db,mock);return false}catch(e){return true}}''')
    ev('window.snapshot=window.name;mock+=1800000+20000')
    click('#toggle')
    assert ev('db.log.length===0 && db.open===0 && !running(db)')
    assert page.inner_text('#clock')=='00:30:20' and page.inner_text('#status').lower()=='last lap'
    lap(1800000+20000)
    assert ev('db.log.length===0 && db.laps.length===2')
    assert page.inner_text('#gross')=='$30.50'
    screenshot('open')
    click('#save')
    assert ev('db.log.length===1 && db.open==null && db.log[0].minutes===61')
    assert page.is_enabled('#project')
    assert ev('db.log[0].gross===3050 && db.log[0].tax===1068 && db.log[0].other===763 && db.log[0].deposit===1831')
    click('#toggle');lap(29*60000+10000);click('#save')
    assert ev('db.log[1].minutes===90 && db.log[1].change===1450 && db.log[1].gross===4500')
    assert page.inner_text('#deposit')=='$27.00'
    screenshot('preview2')
    before=ev("window.name")
    click('#log');assert '$45.00' in page.inner_text('.logs');screenshot('log21')
    assert page.locator('.copyEntry').count()==2
    current=copy_entry(0)
    assert 'Project · Response review' in current and '1h 30m (90 min)' in current and '$45.00' in current
    assert 'Tax (35%) · $15.75' in current and 'Other (25%) · $11.25' in current and '$27.00' in current
    assert 'Change in deposit · $8.69' in current and 'Work dates updated' in current and '$30.50' not in current
    print(current)
    ev("Object.defineProperty(navigator, 'clipboard',{value:undefined,configurable:true});true")
    first=copy_entry(1)
    assert '$30.50' in first and '1h 1m (61 min)' in first and '$45.00' not in first
    assert '$18.31' in first and ev('window.name')==before and ev('db.open===null')
    assert page.locator('.copyEntry.copied').count()==1
    assert copy_entry(0)==current
    ev("document.execCommand=()=>false")
    click('.copyEntry >> nth=1')
    assert page.input_value('.manualCopy')==first and 'Ctrl+C' in page.inner_text('#formError')
    assert ev('document.activeElement.selectionEnd===document.activeElement.value.length')
    ev("delete document.execCommand;delete navigator.clipboard")
    click('#cancel')
    print('Individual log copy, paste, fallback selection and unchanged storage passed.')
    a=export('Laps');assert len(a)==3 and a[0]['Daily total minutes']=='90' and a[0]['Daily earnings USD']=='45.00' and a[1]['Daily earnings USD']==''
    c=export('Project-log');assert len(c)==2 and c[1]['Deposit to withholdings USD']=='27.00'
    print('Two closes, three laps, project totals, rounding, separate tax/other and CSV passed.')
    click('.row .flat >> nth=0');fill('#dayRate','20');fill('#why','Correcting the hourly rate on this work date.');click('#confirm')
    assert ev('db.log[2].gross===3000 && db.log[1].gross===4500')
    click('.row .flat >> nth=0');click('#delete');fill('#why','Removed a duplicate interval.');click('#confirm')
    assert ev('db.laps.length===2 && db.log[3].minutes===61 && db.log[3].gross===2033')
    click('#details');fill('#rate','45');click('#confirm')
    assert ev('selected().rate===4500 && selected().book["2026-11-04"].rate===2000')
    ev('mock=+new Date(2026,10,4,23,58)')
    click('#toggle');lap(240000);click('#save')
    assert ev('selected().book["2026-11-05"].gross===150 && selected().book["2026-11-04"].gross===2100 && db.log.at(-1).gross===2250')
    click('#prev');click('#next');click('[data-day="4"]')
    assert '24:00:00' in page.inner_text('#report')
    add('=Project, "Two"','25')
    click('#toggle');ev('mock+=3600000')
    assert page.is_disabled('#project')
    page.reload();page.wait_for_function('db?.open===1')
    ev('mock=+new Date(2026,10,5,2)')
    assert ev('!!running(db) && db.open===1 && db.laps.filter(l=>!l.e).length===1')
    assert page.is_disabled('#save')
    click('#toggle')
    assert page.is_disabled('#project')
    ev('window.fail=true')
    click('#save')
    assert ev('db.open===1 && db.log.length===5')
    assert errors==['Changes were not saved. Simulated failure'],errors
    errors.clear();ev('window.fail=false')
    click('#save')
    assert page.is_enabled('#project')
    click('#log')
    assert page.locator('.copyEntry').count()==1
    other=copy_entry(0)
    assert '=Project, "Two"' in other and 'Response review' not in other
    click('#cancel')
    page.select_option('#project','0')
    click('#log')
    assert page.locator('.copyEntry').count()==5
    latest=copy_entry(0)
    assert 'Nov 4, 2026' in latest and 'Nov 5, 2026' in latest and 'Two' not in latest
    assert 'Lap deleted' in copy_entry(1)
    assert 'Lap corrected' in copy_entry(2)
    assert copy_entry(3)==current
    assert copy_entry(4)==first
    page.set_viewport_size({'width':440,'height':660})
    assert ev('document.querySelector(".logs").scrollWidth<=document.querySelector(".logs").clientWidth')
    assert copy_entry(4)==first
    click('#cancel')
    print('Project isolation, corrections, deletions, history and narrow window passed.')
    rows=export('Laps')
    assert any(r['Project'].startswith("'=") for r in rows)
    print('Correction, delete, rate change, midnight split, resume, save failure and CSV escaping passed.')
    for w in [440,490,620,800,871,990,1040,1090]:
        page.set_viewport_size({'width':w,'height':760})
        assert ev('document.body.scrollWidth<=innerWidth'),(w,ev('document.body.scrollWidth'))
    ev('window.snapshot=JSON.stringify({projects:["Backup"],laps:[{p:0,s:+new Date(2026,10,4,9,20)}],selected:0})')
    click('#backups');click('#folder');assert ev('window.shown');click('#confirm')
    assert ev('restored && db.open===0 && !running(db) && db.laps[0].e-db.laps[0].s===1200000')
    click('#save');fill('#rate','30');click('#confirm')
    assert ev('db.log[0].gross===1000 && db.open==null')
    old={'projects':['A','B'],'selected':1,'multi':True,'rule':'31','laps':[{'p':0,'s':1793628000000,'e':1793631600000}]}
    load(old)
    assert ev('db.laps.length===1 && db.version===2 && db.open===null && db.multi===false && db.selected===1')
    page.select_option('#project','0');click('#toggle')
    fill('#rate','25.00');click('#confirm');click('#save')
    assert ev('db.log[0].gross===2500 && selected().date==="2026-11-02"')
    old['laps']=[{'p':0,'s':1793628100000},{'p':1,'s':1793628200000}]
    load(old)
    assert ev('!running(db)&& db.review && db.laps.length===2 && db.open==null')
    assert not errors,errors
    print('Widths, backup list and restore, legacy data conversion and single-project enforcement passed.')
    load({'projects':[],'laps':[],'version':2})
    assert page.is_disabled('#manage')
    for name,pay,m in [('Response review','30',90),('Language evaluation','25',36),('Research notes','40',18)]:
        add(name,pay)
        assert page.is_disabled('#manage')
        assert ev('''()=>{try{deleteProject(db,0);return false}catch(e){return true}}''')
        lap(m*60000)
        assert page.is_disabled('#manage')
        click('#save')
    page.select_option('#project','1')
    old=ev('JSON.parse(window.name)')
    origRows=export('Laps')
    origLog=export('Project-log')
    click('#manage')
    assert page.locator('.manageRow').count()==3
    screenshot('manage22')
    click('[data-archive="1"]')
    assert ev('db.profiles[1].archived && db.selected===0 && db.open===null')
    assert page.locator('#project option').count()==2
    assert 'Archived' in page.inner_text('#report')
    click('#archiveList')
    screenshot('archived22')
    click('[data-history="1"]')
    assert 'Language evaluation' in copy_entry(0)
    assert ev('db.selected===0 && db.open===null')
    click('#cancel')
    assert page.locator('[data-archive="1"]').inner_text()=='Restore'
    click('#cancel')
    assert origRows==export('Laps') and origLog==export('Project-log')
    page.reload()
    page.wait_for_function('db?.profiles[1]?.archived')
    assert ev('''()=>{try{begin(db,1);return false}catch(e){return true}}''')
    click('#manage');click('#archiveList');click('[data-archive="1"]')
    assert ev('db.selected===1 && !db.profiles[1].archived')
    click('#activeList')
    click('[data-remove="1"]')
    assert 'Language evaluation' in page.inner_text('#form')
    assert '$15.00' in page.inner_text('#form') and ev('document.activeElement.id==="cancel"')
    screenshot('delete22')
    click('#cancel')
    assert page.locator('.manageRow').count()==3
    click('#cancel')
    page.select_option('#project','2')
    click('#manage');click('[data-archive="1"]');click('#archiveList')
    beforeDelete=ev('window.name')
    click('[data-remove="1"]')
    ev('window.fail=true')
    click('#confirm')
    assert errors==['Changes were not saved. Simulated failure'],errors
    errors.clear()
    assert ev('window.name')==beforeDelete and ev('db.projects.length===3')
    ev('window.fail=false')
    click('#confirm')
    assert ev('db.projects.length===2 && db.selected===1 && db.profiles.length===2 && db.log.length===2')
    assert ev('db.projects[1]==="Research notes" && db.log[1].p===1 && db.laps[1].p===1 && selected().rate===4000')
    click('#cancel')
    assert 'Language evaluation' not in ev('window.name')
    assert export('Laps')==[origRows[0],origRows[2]]
    assert export('Project-log')==[origLog[0],origLog[2]]
    click('#log');assert 'Research notes' in copy_entry(0);click('#cancel')
    ev("window.listBackups=async()=>['Before-delete-20261104T214000.000Z.json']")
    ev('s=>window.snapshot=s',beforeDelete)
    click('#backups')
    assert 'Before deletion' in page.inner_text('#copy')
    click('#confirm')
    assert ev('db.projects.length===3 && db.profiles[1].archived')
    assert export('Laps')==origRows
    print('Archive, restore, history, cancellation, failed save, reindex and deletion recovery passed.')
    click('#manage')
    click('[data-archive="0"]');click('[data-archive="2"]');click('#cancel')
    assert ev('db.selected==null && db.projects.length===3')
    assert page.is_hidden('#finance') and page.is_disabled('#project')
    page.reload();page.wait_for_function('document.getElementById("toggle").innerText==="View archived"')
    click('#toggle')
    assert page.locator('.manageRow').count()==3
    for w in [440,490,620,761,800,871,990,1090]:
        page.set_viewport_size({'width':w,'height':760})
        assert ev('document.body.scrollWidth<=innerWidth && document.getElementById("roster").scrollWidth<=document.getElementById("roster").clientWidth'),w
    for _ in range(3):
        click('[data-remove="0"]');click('#confirm')
    click('#cancel')
    assert ev('db.selected==null && db.projects.length===0 && !db.log.length && !db.laps.length && !db.profiles.length')
    assert page.is_disabled('#manage') and page.is_hidden('#finance')
    add('Research notes','32');click('#save')
    assert ev('db.selected===0 && selected().rate===3200 && db.laps.length===0 && !db.log.length && db.open===null')
    assert page.is_enabled('#project') and 'unchanged' in page.inner_text('#msg')
    click('#log')
    assert page.locator('.logCard').count()==0 and 'reportable minutes' in page.inner_text('.logs')
    click('#cancel')
    click('#settings');page.select_option('#rule','31');click('#confirm')
    click('#toggle');click('#notes');fill('#noteText','Keep these notes without posting a new charge.');click('#noteDone')
    click('#save')
    assert ev('db.open===null && !db.log.length && selected().notes.startsWith("Keep these")')
    click('#toggle');lap(30000);click('#save')
    assert ev('!db.log.length && db.laps.length===1 && !db.laps[0].draft && selected().book["2026-11-04"].ms===30000')
    assert export('Laps')[0]['Lap seconds']=='30'
    click('#export');page.select_option('#which','Project-log');click('#confirm')
    assert 'No changes' in page.inner_text('#formError')
    click('#cancel')
    page.reload();page.wait_for_selector('#notes.hasNotes');ev('mock+=30000')
    click('#toggle');lap(1000);click('#save')
    assert ev('db.log.length===1 && db.log[0].minutes===1 && db.log[0].gross===53')
    assert 'saved and logged' in page.inner_text('#msg')
    before=export('Project-log')
    assert len(before)==1
    click('#toggle');click('#save')
    click('#toggle');lap(8000);click('#save')
    assert ev('db.open===null && db.log.length===1 && selected().book["2026-11-04"].ms===39000')
    assert export('Project-log')==before
    click('#log');assert page.locator('.copyEntry').count()==1;click('#cancel')
    click('[data-edit="1"]');fill('#from','08:00:00');fill('#to','08:00:01')
    fill('#why','Corrected the clock time only.');click('#confirm')
    assert ev('selected().lapChanges.length===1 && db.log.length===1')
    assert export('Project-log')==before
    click('[data-edit="1"]');fill('#dayRate','60');fill('#why','Correcting the rate.');click('#confirm')
    assert ev('db.log.length===2 && db.log[1].minutes===1 && db.log[1].change===47')
    add('Unpaid review','0');lap(60000);click('#save')
    assert ev('db.log.length===3 && db.log[2].change===0 && db.log[2].minutes===1')
    click('#toggle');click('#save')
    assert ev('db.open===null && db.log.length===3')
    click('[data-edit="3"]');fill('#fromDate','2026-11-03');fill('#toDate','2026-11-03')
    fill('#why','Corrected the work date.');click('#confirm')
    assert ev('db.log.length===4 && db.log[3].minutes===1 && db.log[3].days.length===2 && db.log[3].days[1].minutes===0')
    assert not errors,errors
    print('Empty closes, notes only, carried seconds, unchanged CSV, protected corrections, pay only, zero rate and moved dates passed.')
    load({'projects':['One','Two','Gamma <test>','Four','Five','Six'],'laps':[],'version':2})
    click('#manage');fill('#findProject','gamma')
    assert page.locator('.manageRow').count()==1 and 'Gamma <test>' in page.inner_text('#roster')
    assert not errors,errors
    print('All archived, empty roster, last project deletion, fresh start, widths and search passed.')
    click('#cancel')
    load({'projects':[],'laps':[],'version':2})
    def eventually(condition):
        from time import monotonic
        end=monotonic()+10
        while not ev(condition):
            assert monotonic()<end,(condition,errors)
            page.wait_for_timeout(50)
    add('Response review','30.00')
    click('#toggle');ev('mock+=935000')
    click('#notes')
    assert ev('notesGuard && !!running(db) && db.open===0 && editor.p===0')
    sample='Friday, November 6\n\nPick up where I left off after lunch.\n\n• Check the remaining examples against the updated guide.\n• Keep a separate list of questions for the next review.\n• Take a break at 11 and stop the timer first.\n\nNext session\nReview the last batch and compare my notes from Wednesday.'
    fill('#noteText',sample)
    eventually('db.profiles[0].notes!==undefined && !editor.writing')
    assert ev('selected().notes')==sample
    assert page.inner_text('#wordCount')==str(len(sample.split()))+' words'
    assert page.inner_text('#noteClock')=='00:15:35'
    screenshot('notes23')
    ev('mock+=25000')
    click('#stopNoteLap')
    eventually('!running(db)')
    assert ev('db.laps[0].e-db.laps[0].s===960000 && db.log.length===0 && db.open===0')
    plain='Résumé 🐈\n\n☘ <b>plain text</b> & </textarea><script>window.bad=1</script>'
    fill('#noteText',plain)
    page.keyboard.press('Control+s')
    eventually('selected().notes.startsWith("Résumé")')
    assert ev('selected().notes')==plain and ev("document.getElementById('noteCapacity').value")==len(plain.encode())
    assert ev('!window.bad && notesGuard')
    page.keyboard.press('Escape')
    eventually('!notesGuard && !editor')
    click('#save')
    page.reload()
    page.wait_for_selector('#notes.hasNotes')
    click('#notes')
    assert page.input_value('#noteText')==plain
    click('#noteDone')
    assert ev('!window.bad && !db.open && db.log.length===1 && !lapsCSV(db).includes("Résumé") && !logCSV(db).includes("Résumé")')
    click('#log')
    assert 'Résumé' not in copy_entry(0)
    click('#cancel')
    add('Another project','42.00')
    click('#notes')
    assert page.input_value('#noteText')==''
    fill('#noteText','one two three')
    click('#noteDone')
    click('#save')
    assert ev('db.profiles[1].notes==="one two three"')
    print('Notes autosave, timer, manual save, Unicode, calendar, plain text, export isolation and project separation passed.')
    page.select_option('#project','0')
    click('#notes')
    page.set_default_timeout(12000)
    def setLarge(k):
        ev("""k=>{const area=document.getElementById('noteText');area.value='word notes. '.repeat(43690)+'🌱abcd'+'x'.repeat(k);area.dispatchEvent(new Event('input'))}""",k)
    setLarge(0)
    assert ev('document.getElementById("noteCapacity").value===524288')
    assert page.is_enabled('#noteDone')
    page.keyboard.press('Control+s')
    eventually('selected().notes.endsWith("🌱abcd") && !editor.writing')
    setLarge(1)
    assert page.is_disabled('#noteDone')
    assert 'Over the limit by 1' in page.inner_text('#noteWarning')
    assert ev('selected().notes.endsWith("🌱abcd") && document.getElementById("noteText").value.endsWith("abcdx")')
    click('#noteDiscard')
    page.reload()
    page.wait_for_selector('#notes.hasNotes')
    click('#notes')
    assert ev('document.getElementById("noteText").value==="word notes. ".repeat(43690)+"🌱abcd"')
    for w in [440,660,1090]:
        page.set_viewport_size({'width':w,'height':700})
        assert ev('document.getElementById("noteWindow").scrollWidth<=document.getElementById("noteWindow").clientWidth')
    ev("window.fail=true")
    fill('#noteText','Test a disk error')
    click('#noteDone')
    page.wait_for_selector('#noteWarning')
    assert ev('selected().notes.endsWith("🌱abcd") && notesGuard')
    assert page.input_value('#noteText')=='Test a disk error'
    ev('window.fail=false')
    click('#noteDone')
    assert ev('selected().notes==="Test a disk error" && !notesGuard')
    click('#manage')
    click('[data-archive="0"]')
    click('#archiveList')
    click('[data-notes="0"]')
    assert page.input_value('#noteText')=='Test a disk error'
    fill('#noteText','Archive me')
    click('#noteDone')
    assert ev('db.profiles[0].notes==="Archive me" && db.profiles[1].notes==="one two three" && db.selected===1')
    ev("window.snapshot=window.name")
    click('[data-remove="0"]');click('#confirm');click('#cancel')
    assert ev('!window.name.includes("Archive me") && selected().notes==="one two three" && db.selected===0')
    click('#backups');click('#confirm')
    assert ev('db.profiles[0].notes==="Archive me" && db.profiles[0].archived')
    click('#notes');fill('#noteText','');click('#noteDone')
    assert ev('selected().notes===""')
    assert not errors,errors
    print('512 KiB save and reopen, over-limit preservation, failed write retry, archive, deletion, backup and clearing passed.')
    page.set_viewport_size({'width':1090,'height':800})
    load({'version':2,'projects':[],'laps':[]})
    add('Response review','30')
    assert page.is_disabled('#addLap')
    lap(5*60000)
    assert page.is_disabled('#addLap')
    click('#save')
    click('#notes');fill('#noteText','Remember to submit my time once the review is complete.');click('#noteDone')
    def manual(start,end,reason):
        click('#addLap')
        fill('#from',start);fill('#to',end);fill('#why',reason)
    firstReason='I started reviewing at 7 and forgot to start the timer. I checked my work log for the end time.'
    manual('07:00:00','07:30:00','  \n ')
    assert page.is_disabled('#confirm') and '00:30:00' in page.inner_text('#lapPreview')
    fill('#why','word '*301)
    assert page.is_disabled('#confirm') and '301 / 300' in page.inner_text('#whyCount')
    fill('#why',firstReason)
    screenshot('manual24')
    beforeSave=ev('window.name')
    ev('window.fail=true')
    click('#confirm')
    assert ev('window.name')==beforeSave and ev('db.laps.length===1 && !selected().lapChanges')
    assert 'Simulated failure' in errors.pop() and page.input_value('#why')==firstReason
    ev('window.fail=false')
    click('#confirm')
    assert ev('db.laps.length===2 && db.laps[1].manual && db.log.at(-1).gross===1750')
    assert ev('selected().lapChanges[0].recorded.time===mock && selected().lapChanges[0].recorded.offset===-300')
    assert ev('selected().lapChanges[0].explanation')==firstReason
    assert ev('!lapsCSV(db).includes("I started reviewing") && !logCSV(db).includes("I started reviewing")')
    click('#log');assert firstReason not in copy_entry(0);click('#cancel')
    ev('mock+=180000')
    click('[data-edit="1"]')
    assert page.is_disabled('#confirm')
    fill('#to','07:35:00');fill('#dayRate','32')
    fill('#why','Included the last five minutes of review and corrected the pay rate for this date.')
    assert '00:35:00' in page.inner_text('#lapPreview')
    click('#delete');click('#cancel')
    assert page.input_value('#dayRate')=='32' and '00:35:00' in page.inner_text('#lapPreview')
    assert page.input_value('#why').startswith('Included')
    screenshot('edit24')
    click('#confirm')
    assert ev('db.log.at(-1).gross===2133 && selected().lapChanges.length===2')
    assert ev('selected().lapChanges[1].rateChange.before===3000 && selected().lapChanges[1].rateChange.after===3200')
    assert ev('selected().lapChanges[1].before.end.time===selected().lapChanges[0].after.end.time')
    ev('mock+=60000')
    click('[data-edit="0"]');click('#delete')
    assert page.is_disabled('#confirm')
    fill('#why','I left the timer on while I was away from my desk.')
    click('#confirm')
    assert ev('db.laps.length===1 && db.log.at(-1).gross===1867 && selected().lapChanges.length===3')
    page.reload()
    page.wait_for_selector('#notes.hasNotes')
    click('#notes');click('#changeTab')
    page.wait_for_selector('.changeRecord')
    assert page.locator('.changeRecord').count()==3
    assert page.locator('.changeRecord button,.changeRecord input,.changeRecord [contenteditable]').count()==0
    assert 'Lap deleted' in page.inner_text('#changes') and firstReason in page.inner_text('#changes')
    screenshot('changes24')
    for w in [440,660,1090]:
        page.set_viewport_size({'width':w,'height':730})
        assert ev('document.getElementById("noteWindow").scrollWidth<=document.getElementById("noteWindow").clientWidth')
    click('#personalTab');fill('#noteText','Updated my personal reminder.');click('#noteDone')
    assert ev('selected().lapChanges.length===3')
    add('Second project','20');click('#save')
    manual('07:10:00','07:20:00','Check for overlapping time.')
    assert 'Response review' in page.inner_text('#lapPreview')
    click('#confirm')
    assert 'overlaps' in page.inner_text('#formError')
    fill('#from','08:30:00');fill('#to','08:00:00')
    assert 'later' in page.inner_text('#lapPreview')
    fill('#to','09:10:00')
    assert 'future' in page.inner_text('#lapPreview')
    fill('#fromDate','2026-11-03');fill('#toDate','2026-11-04')
    fill('#from','23:50:00');fill('#to','00:10:00')
    fill('#why','word '*299+'<b>test</b>')
    assert 'midnight' in page.inner_text('#lapPreview') and page.is_enabled('#confirm')
    click('#confirm')
    assert ev('db.log.at(-1).days.length===2 && db.log.at(-1).minutes===20 && selected().lapChanges.length===1')
    click('#notes');click('#changeTab')
    assert page.locator('.reasonText b').count()==0 and '<b>test</b>' in page.inner_text('.reasonText')
    click('#noteDone')
    page.select_option('#project','0')
    click('#notes');click('#changeTab')
    ev('window.keep=JSON.stringify([db.log,db.laps,db.profiles[1]]);window.confirmSaved=window.confirm;window.confirm=()=>false')
    click('#clearChangeLog')
    assert ev('selected().lapChanges.length===3 && window.cleared===undefined')
    ev('window.confirm=window.confirmSaved;window.fail=true')
    click('#clearChangeLog')
    page.wait_for_selector('#noteWarning')
    assert page.locator('.changeRecord').count()==3 and ev('selected().lapChanges.length===3')
    ev('window.fail=false')
    click('#clearChangeLog')
    eventually('selected().lapChanges.length===0 && !editor.writing')
    assert ev('cleared===0 && keep===JSON.stringify([db.log,db.laps,db.profiles[1]])')
    assert page.is_hidden('#clearChangeLog')
    click('#personalTab');assert page.input_value('#noteText')=='Updated my personal reminder.'
    click('#noteDone')
    page.reload()
    page.wait_for_selector('#notes.hasNotes')
    assert ev('db.profiles[0].lapChanges.length===0 && db.profiles[1].lapChanges.length===1 && db.laps.length===2')
    assert not errors,errors
    print('Manual add, edit, delete, time stamps, rate and totals, overlap, midnight, 300 words, failure recovery, privacy and whole-log deletion passed.')
    # Old files have no idle preference. The default applies to active laps
    # only and can be changed or disabled between projects.
    load({'version':2,'projects':[],'laps':[]})
    page.set_viewport_size({'width':1090,'height':790})
    assert ev('db.idleMinutes===5')
    click('#settings')
    assert page.is_checked('#idleEnabled') and page.input_value('#idleLimit')=='5'
    screenshot('idleSettings27')
    for invalid in ['0','1441','1.5','']:
        fill('#idleLimit',invalid)
        assert ev('!document.getElementById("idleLimit").checkValidity()')
    fill('#idleLimit','12')
    click('#confirm')
    assert ev('JSON.parse(window.name).idleMinutes===12')
    page.reload();page.wait_for_function('db?.idleMinutes===12')
    click('#settings');click('#idleEnabled')
    assert page.is_disabled('#idleLimit')
    click('#confirm')
    assert ev('db.idleMinutes===0')
    add('Review','30.00');click('#toggle')
    ev('mock+=20*60000')
    ev('syncIdle()')
    assert ev('!!running(db) && idleChecks===0') and 'Auto-stop' not in page.inner_text('#entryHint')
    click('#toggle');click('#save')
    click('#settings');click('#idleEnabled');fill('#idleLimit','5');click('#confirm')
    assert ev('db.idleMinutes===5')
    click('#toggle');click('#toggle')
    assert 'Auto-stop after 5 min' in page.inner_text('#entryHint')
    ev('window.idleWarning="Windows could not check inactivity."')
    ev('syncIdle()')
    assert page.is_visible('#idleAlert') and ev('!!running(db)')
    ev('window.idleWarning=""')
    ev('syncIdle()')
    assert page.is_hidden('#idleAlert')
    ev('mock+=8*60000+7000;window.pendingIdle=makeStop(mock-7000);recordNativeStop(pendingIdle)')
    ev('syncIdle()')
    eventually('!running(db)')
    assert ev('db.open===0 && db.laps.at(-1).draft && db.laps.at(-1).idleStop===5 && db.log.length===1')
    assert ev('db.laps.at(-1).e-db.laps.at(-1).s===8*60000')
    assert '5 minutes' in page.inner_text('#idleAlert') and '9:28:00' in page.inner_text('#idleAlert')
    assert 'Auto-stop' in page.inner_text('#report') and page.is_enabled('#save')
    assert page.inner_text('#toggle')=='Start lap' and page.is_disabled('#project')
    assert page.inner_text('#clock')=='00:08:00' and page.inner_text('#status').lower()=='auto-stopped'
    screenshot('autoStop27')
    for w in [440,625,1090]:
        page.set_viewport_size({'width':w,'height':760})
        assert ev('document.body.scrollWidth<=innerWidth')
    ev('mock+=60*60000;window.dispatchEvent(new Event("focus"))')
    assert ev('!running(db) && db.open===0 && db.log.length===1')
    page.reload();page.wait_for_selector('#idleAlert')
    assert ev('db.open===0 && !running(db) && db.laps.at(-1).e-db.laps.at(-1).s===8*60000')
    ev('mock=+new Date(2026,10,4,11)')
    click('#toggle')
    assert page.is_hidden('#idleAlert') and ev('!!running(db)')
    click('#notes')
    fill('#noteText','Carry on from item twelve.')
    ev('mock+=6*60000;window.pendingIdle=makeStop(mock);recordNativeStop(pendingIdle)')
    ev('syncIdle()')
    eventually('!running(db)')
    assert page.is_visible('#idleInNotes') and page.is_hidden('#noteTimer')
    assert page.input_value('#noteText')=='Carry on from item twelve.'
    click('#noteDone')
    assert ev('selected().notes==="Carry on from item twelve." && !running(db) && db.open===0')
    click('#toggle')
    ev('syncIdle()')
    assert ev('!!running(db)') # notification for prior lap must be ignored
    ev('mock+=6*60000+2390;window.racingStop=makeStop(mock-2390)')
    click('#toggle')
    assert ev('!running(db) && db.laps.at(-1).e-db.laps.at(-1).s===6*60000 && db.laps.at(-1).idleStop===5')
    assert page.is_visible('#idleAlert')
    click('#save')
    assert ev('db.log.length===2 && db.log.at(-1).minutes===40 && db.log.at(-1).gross===2000 && db.open===null')
    assert page.is_hidden('#idleAlert') and page.is_enabled('#project')
    assert len(export('Laps'))==4
    assert not errors, errors
    print('Idle settings, exact cutoff, later return, restart, open project, unsaved notes, overlapping Stop and correct pay passed.')
    # Return prompt, timer isolation, manual review, work reminder settings.
    load({'version':2,'projects':[],'laps':[]})
    assert ev('db.daMode==="off"&&db.daInterval===30&&db.resumePrompt')
    click('#settings');click('#daPrefs')
    assert page.input_value('#daMode')=='off' and page.is_hidden('#daInterval')
    assert 'off' in page.inner_text('#daState') and page.is_hidden('#daTest')
    page.select_option('#daMode','titles')
    assert page.input_value('#daInterval')=='30'
    for invalid in ['0','1441','2.5','']:
        fill('#daInterval',invalid)
        assert ev('!$("daInterval").checkValidity()')
    fill('#daInterval','9');click('#confirm')
    page.reload()
    eventually('db?.daMode==="titles"&&db.daInterval===9')
    click('#settings');click('#daPrefs')
    assert 'Matching browser' in page.inner_text('#daState')
    assert '8m 55s' in page.inner_text('#daState')
    stored=ev('window.name')
    click('#daTest')
    assert ev('testCount===1 && db.open===null && !db.laps.length && !db.log.length')
    assert ev('window.name')==stored and page.is_visible('#modal')
    fill('#daInterval','11')
    assert page.is_hidden('#daTest') and 'Save' in page.inner_text('#daState')
    fill('#daInterval','9')
    assert page.is_visible('#daTest')
    page.select_option('#daMode','extension')
    assert page.is_hidden('#daTest')
    fill('#daInterval','30')
    assert 'Load unpacked' in page.inner_text('#daHelp')
    click('#confirm')
    assert ev('db.daMode==="extension"&&db.daInterval===30')
    click('#settings');click('#daPrefs')
    screenshot('detection301')
    assert page.is_visible('#daTest') and 'DataAnnotation tab found' in page.inner_text('#daState')
    ev('window.workStatus=async()=>({text:"Waiting for the extension.",canTest:false})')
    click('#timerPrefs');click('#daPrefs')
    assert page.is_hidden('#daTest') and 'Waiting' in page.inner_text('#daState')
    page.select_option('#daMode','off');click('#confirm')
    assert ev('db.daMode==="off"')
    add('Response review','30')
    lap(10*60000)
    ev('askResume(1,{...makeStop(mock),until:0})')
    assert page.is_hidden('#resumeAlert') and ev('!running(db)&&!db.laps.at(-1).idleStop')
    click('#toggle')
    ev('''mock+=12*60000;window.pendingIdle=makeStop(mock-60000);recordNativeStop(pendingIdle);
        window.offer={...pendingIdle,until:0};askResume(2,offer)''')
    assert page.is_visible('#resumeAlert') and ev('lastPrompt===2&&!running(db)&&db.open===0&&db.log.length===0')
    screenshot('resume301')
    for w in [440,625,1090]:
        page.set_viewport_size({'width':w,'height':790})
        assert ev('$("resumeAlert").scrollWidth<=$("resumeAlert").clientWidth&&$("resumeExit").getBoundingClientRect().right<=innerWidth')
    click('#resumeLater')
    assert ev('db.laps.at(-1).resumeAt===mock+120000&&!running(db)&&!resumeOffer&&db.log.length===0')
    ev('mock+=119999;askResume(2,offer);askResume(3,{...offer,until:mock+1})')
    assert page.is_hidden('#resumeAlert')
    ev('mock++;askResume(3,{...offer,until:mock})')
    assert page.is_visible('#resumeAlert')
    at=ev('mock')
    page.reload()
    ev('''at=>{mock=at;const lap=db.laps.at(-1);askResume(4,{...makeStop(lap.e),until:lap.resumeAt})}''',at)
    assert page.is_visible('#resumeAlert')
    ev('window.fail=true;mock+=30000')
    click('#resumeYes')
    assert page.is_visible('#resumeError') and ev('!running(db)&&db.laps.length===2')
    assert ev('window.revealFailedSave===true')
    ev('window.fail=false;mock+=1000')
    click('#resumeYes')
    assert ev('running(db).s===mock&&db.laps.length===3&&db.laps[1].e===mock-211000&&!db.laps[1].resumeAt')
    ev('answerResume(4,6)')
    assert page.is_hidden('#resumeAlert') and ev('db.laps.length===3')
    click('#notes');fill('#noteText','Pick up at example 14.')
    ev('''mock+=6*60000;window.pendingIdle=makeStop(mock-30000);recordNativeStop(pendingIdle);
        window.offer={...pendingIdle,until:0};askResume(5,offer)''')
    assert page.is_visible('#resumeAlert') and page.is_hidden('#noteTimer')
    click('#resumeExit')
    eventually('!editor&&!busy')
    assert page.is_visible('#reviewLaps') and page.locator('#reviewLaps li').count()==3
    assert page.is_enabled('#save') and page.is_disabled('#project') and ev('db.open===0&&!running(db)&&db.log.length===0')
    assert ev('selected().notes==="Pick up at example 14."&&db.laps.at(-1).reviewIdle')
    screenshot('review301')
    ev('askResume(6,offer);answerResume(5,6)')
    assert page.is_hidden('#resumeAlert')
    page.reload();page.wait_for_selector('#reviewLaps')
    click('#save')
    assert page.is_hidden('#reviewLaps') and ev('db.open===null&&db.log.length===1&&db.log[0].minutes===26&&db.log[0].gross===1300&&!db.laps.at(-1).reviewIdle')
    click('#planTab')
    ev('showWorkTimer()')
    assert page.is_visible('#workView') and ev('db.open==null&&!running(db)')
    click('#settings');click('#resumeEnabled');click('#confirm')
    assert ev('!db.resumePrompt')
    ev('mock+=2*3600000');click('#toggle');click('#toggle')
    ev('mock+=6*60000;window.pendingIdle=makeStop(mock);recordNativeStop(pendingIdle);syncIdle()')
    eventually('!running(db)')
    ev('askResume(7,{...pendingIdle,until:0})')
    assert page.is_hidden('#resumeAlert')
    click('#save')
    # A deadline during a prompt cancels it, even for a delayed tray response.
    ev('''db.resumePrompt=true;selected().task=makeTask(mock,10);begin(db,0);toggleLap(db,mock);
        window.name=JSON.stringify(db);mock+=6*60000;window.pendingIdle=makeStop(mock);recordNativeStop(pendingIdle);
        askResume(8,{...pendingIdle,until:0})''')
    assert page.is_visible('#resumeAlert')
    ev('mock+=4*60000;answerResume(8,6,mock-10)')
    eventually('!busy&&taskComplete(selected())&&!resumeOffer')
    assert page.is_disabled('#toggle') and page.is_enabled('#save') and ev('!running(db)&&db.open===0')
    assert not errors,errors
    print('Return prompt, DA settings, exact snooze, stale replies, restart, write failure, explicit resume, notes, review, daily pay and expiry passed.')
    # Simulate old logs with empty saves before work and after a paid
    # session. Include an unpaid session, a real correction, notes, an
    # archived project and two entries sharing the same timestamp.
    load({'version':2,'projects':[],'laps':[]})
    add('Response review','30');lap(1800000);click('#save')
    add('Training','0');lap(60000);click('#save')
    legacy=ev('''()=>{
        const [paid,unpaid]=db.log
        const noChange={change:0,taxChange:0,otherChange:0,depositChange:0,days:[]}
        const blank={...paid,...noChange,when:paid.when-3600000,minutes:0,gross:0,tax:0,other:0,deposit:0}
        const same={...paid,...noChange,when:mock+60000}
        const other={...unpaid,...noChange,when:same.when}
        db.log=[blank,paid,unpaid,same,other,{...same,when:mock+360000}]
        db.profiles[0].notes='Please keep this note.'
        manualLap(db,{kind:'add',p:0,from:mock-2700000,to:mock-2100000,explanation:'Recorded the earlier session.'},mock+420000)
        setArchived(db,1,true)
        return db
    }''')
    load(legacy)
    assert ev('db.log.length===7 && emptySaveRows(db,0).length===3 && emptySaveRows(db,1).length===1')
    assert ev('''()=>{
        const s=structuredClone(db)
        const chosen=i=>[{index:i,value:JSON.stringify(s.log[i])}]
        for (const i of [1,2,4,6]){try{deleteEmptySaves(s,0,chosen(i));return false}catch{}}
        const stale=chosen(0)
        s.log[0].when++
        try{deleteEmptySaves(s,0,stale);return false}catch{}
        const original=s.log[0]
        for(const patch of [{days:[{ms:1000,minutes:0}]},{reason:'Lap corrected'},{reason:'Lap deleted'},{taxChange:1},{minutes:1}]){
            s.log[0]={...original,...patch}
            if(emptySaveRows(s,0).length!==2)return false
        }
        return s.log.length===7
    }''')
    click('#toggle');click('#log')
    assert page.is_disabled('#cleanLog') and 'save the open project' in page.inner_text('.cleanupBar')
    click('#cancel');click('#save')
    assert ev('db')==legacy
    lapRows=export('Laps');logRows=export('Project-log')
    assert len(logRows)==7
    click('#log')
    assert '3 empty saves' in page.inner_text('.cleanupBar')
    copied=copy_entry(0)
    screenshot('beforeClean28')
    click('#cleanLog')
    assert page.locator('.emptyPick').count()==3 and page.is_disabled('#confirm')
    click('#allEmpty')
    assert '3 of 3' in page.inner_text('#emptyCount')
    click('.emptyPick >> nth=1')
    assert ev('document.getElementById("allEmpty").indeterminate')
    for width in [385,620,1090]:
        page.set_viewport_size({'width':width,'height':790})
        assert ev('["modal","emptyList"].every(id=>$(id).scrollWidth<=$(id).clientWidth)')
    screenshot('clean28')
    click('#cancel')
    assert ev('db')==legacy
    click('#cleanLog');click('.emptyPick >> nth=1')
    ev('window.origConfirm=window.confirm;window.confirm=()=>false')
    click('#confirm')
    assert page.is_visible('#emptyList') and ev('db')==legacy
    ev('window.confirm=origConfirm;window.fail=true')
    click('#confirm')
    assert errors==['Changes were not saved. Simulated failure'],errors
    errors.clear()
    assert ev('db')==legacy and ev('JSON.parse(window.name)')==legacy
    ev('window.fail=false')
    click('#confirm')
    assert 'Deleted 1 empty save' in page.inner_text('#form')
    assert ev('db.log')==[r for i,r in enumerate(legacy['log']) if i!=3]
    click('#cleanLog');click('#allEmpty');click('#confirm')
    assert page.is_hidden('#cleanLog') and 'Deleted 2 empty saves' in page.inner_text('#form')
    assert copy_entry(0)==copied
    click('#cancel')
    page.reload();page.wait_for_selector('#notes.hasNotes')
    assert ev('db')==dict(legacy,log=[legacy['log'][i] for i in [1,2,4,6]])
    assert export('Laps')==lapRows and export('Project-log')==[logRows[i] for i in [1,2,4,6]]
    click('#manage');click('#archiveList');click('[data-history="1"]')
    click('#cleanLog');click('#allEmpty');click('#confirm');click('#cancel')
    assert page.is_visible('[data-history="1"]')
    click('#cancel')
    assert ev('db')==dict(legacy,log=[legacy['log'][i] for i in [1,2,6]])
    ev("window.listBackups=async()=>['Before-cleanup-20261104T214000.000Z.json']")
    ev("s=>window.snapshot=s",json.dumps(legacy))
    click('#backups')
    assert 'Before log cleanup' in page.inner_text('#copy') and '1,440' in page.inner_text('#form')
    screenshot('backup28')
    click('#confirm')
    assert ev('window.restored') and ev('db')==legacy
    assert not errors,errors
    print('Selective and bulk cleanup, unpaid time, archived projects, stale rows, cancel, failed write, protected notes, totals, CSV, copy, restart and recovery passed.')
    # The mocked bridge exposes every planned native wake-up. Wall time is
    # independent from work laps, even with another project selected.
    def move_to(t):
        ev('t=>{mock=t;tick(true)}',t)
        page.wait_for_function('!busy&&!taskWriting')
    def dismiss():
        click('.alarmCard button:not([data-snooze]) >> nth=0')
    def project_with_task(name,days,hours,minutes,accepted):
        click('#new');fill('#name',name);fill('#rate','30')
        assert not page.is_checked('#taskEnabled') and page.is_hidden('#taskFields')
        click('#taskEnabled')
        for selector,value in [('#taskDays',days),('#taskHours',hours),('#taskMinutes',minutes)]:
            if value:fill(selector,str(value))
        if accepted:fill('#acceptedAt',accepted)
    load({'version':2,'projects':[],'laps':[]})
    page.set_viewport_size({'width':1090,'height':790})
    project_with_task('Response review',1,2,0,'2026-11-04T08:30')
    screenshot('taskSetup29')
    click('#confirm')
    assert ev('db.open===0&&!running(db)&&selected().task.acceptedAt===+new Date(2026,10,4,8,30)')
    assert page.is_hidden('#taskStrip') and page.is_hidden('#taskAlerts')
    target=ev('selected().task.dueAt')
    assert target==ev('+new Date(2026,10,5,10,30)') and ev('window.nativePlan.next')==target-1440*60000
    lap(90000);click('#save')
    assert ev('db.log.length===1&&db.log[0].minutes===2&&db.log[0].gross===100')
    click('#details');fill('#rate','35');click('#confirm')
    assert ev('selected().task.dueAt')==target
    for m,expected in [(1440,'1-day'),(720,'12-hour'),(360,'6-hour'),(120,'2-hour'),(60,'1-hour'),(30,'30-minute'),(15,'15-minute'),(5,'5-minute')]:
        move_to(target-m*60000-1)
        assert page.is_hidden('#taskAlerts'),m
        move_to(target-m*60000)
        assert expected in page.inner_text('.alarmTitle') and ev('activeNotices.length')==1,m
        assert page.is_visible('#taskStrip')==(m<360),m
        assert page.is_visible('[data-snooze]') and expected in ev('nativePlan.title')
        if m==1440:
            click('[data-snooze]')
            assert page.is_hidden('#taskAlerts')
            assert ev('selected().task.snoozeUntil===mock+300000 && nativePlan.next===mock+300000')
            move_to(target-m*60000+299999);assert page.is_hidden('#taskAlerts')
            move_to(target-m*60000+300000);assert expected in page.inner_text('.alarmTitle')
        if m==360:
            assert 'Due ' not in page.inner_text('#taskAlerts')
            move_to(target-360*60000+1000)
            assert page.inner_text('#timeLeft')=='05:59:59'
        if m==30:
            screenshot('warning29')
            serial=ev('nativePlan.id')
            ev('id=>window.replyToTask(id,true)',serial)
            assert page.is_hidden('#taskAlerts')
            move_to(target-m*60000+300000)
            ev('id=>window.replyToTask(id,false)',serial)
            assert page.is_visible('#taskAlerts') # stale native button
        if m==5:
            assert '1 min' in page.inner_text('[data-snooze]')
            click('[data-snooze]');move_to(target-240000)
        dismiss()
        assert page.is_hidden('#taskAlerts') and ev('!db.open&&db.log.length===1')
    move_to(target-200000)
    click('#toggle');click('#toggle');move_to(target-130000)
    screenshot('countdown29')
    click('#notes');fill('#noteText','Deadline review is still open.')
    move_to(target+45000)
    assert ev('!running(db)&&db.open===0&&db.profiles[0].completion==="expired"&&db.log.length===1')
    assert ev('db.laps.at(-1).deadlineStop&&db.laps.at(-1).e===selected().task.dueAt&&db.laps.at(-1).draft')
    assert page.is_visible('#noteWindow') and page.input_value('#noteText')=='Deadline review is still open.'
    assert page.is_visible('#idleInNotes') and page.is_hidden('#noteTimer') and page.is_visible('#taskAlerts')
    dismiss();click('#noteDone')
    assert ev('selected().notes==="Deadline review is still open."')
    assert page.is_disabled('#toggle') and page.is_enabled('#save') and page.is_disabled('#project')
    assert page.inner_text('#clock')=='00:03:20' and 'Deadline' in page.inner_text('#report')
    screenshot('expired29')
    click('#save')
    assert ev('db.log.length===2&&db.log.at(-1).minutes===5&&db.log.at(-1).gross===275&&db.open==null')
    kept=export('Laps')
    assert len(kept)==2 and kept[1]['Lap seconds']=='200'
    assert page.is_disabled('#addLap') and page.is_hidden('#finishProject')
    assert ev('''()=>{try{begin(db,0);return false}catch{return true}}''')
    click('#manage');click('#completeList')
    assert 'Deadline reached' in page.inner_text('#roster')
    screenshot('complete29')
    click('[data-details="0"]')
    assert page.input_value('#taskState')=='complete'
    page.select_option('#taskState','active')
    assert not page.is_checked('#taskEnabled')
    click('#confirm')
    assert ev('!selected().completedAt&&!selected().task')
    click('#cancel')
    assert page.is_hidden('#taskStrip')
    click('#finishProject');click('#cancel')
    assert ev('!selected().completedAt')
    click('#finishProject');click('#confirm')
    assert ev('selected().completion==="manual"&&db.log.length===2')
    assert export('Laps')==kept
    page.reload();page.wait_for_selector('#taskStrip')
    assert ev('selected().completion==="manual"')
    click('#details');page.select_option('#taskState','active')
    click('#taskEnabled');click('#confirm')
    assert 'positive' in page.inner_text('#formError')
    fill('#taskMinutes','35');fill('#acceptedAt','2026-11-04T10:00');click('#confirm')
    assert 'future' in page.inner_text('#formError')
    fill('#acceptedAt','2026-11-04T07:45');click('#confirm')
    assert 'elapsed' in page.inner_text('#formError')
    click('#acceptNow');click('#confirm')
    assert ev('selected().task.dueAt===mock+35*60000&&!taskComplete(selected())')
    click('#details');fill('#taskMinutes','41');click('#confirm')
    assert ev('selected().task.dueAt===mock+41*60000')
    click('#details');click('#taskEnabled');click('#confirm')
    assert ev('!selected().task&&!nativePlan.next')
    assert not errors,errors
    print('All eight alerts, Snooze, Dismiss, precise acceptance, under-six-hours visibility, expiry in Notes, pay, reopening, manual completion, validation and disabling passed.')
    # Simultaneous deadlines, sleeping through several alerts, being in
    # another project, failure rollback and replay on startup.
    load({'version':2,'projects':[],'laps':[]})
    click('#settings')
    assert page.is_checked('#trayEnabled')
    screenshot('tray29')
    click('#trayEnabled');click('#confirm')
    page.reload();page.wait_for_function('db?.tray===false')
    click('#settings')
    assert not page.is_checked('#trayEnabled')
    click('#trayEnabled');click('#confirm')
    assert ev('JSON.parse(window.name).tray===true')
    now=ev('mock')
    project_with_task('Project A',0,0,8,'')
    click('#confirm');click('#save')
    project_with_task('Project B',0,0,9,'')
    click('#confirm');click('#save')
    add('Open review','20');click('#toggle')
    move_to(now+180000)
    assert 'Project A' in page.inner_text('#taskAlerts')
    move_to(now+240000)
    assert page.locator('.alarmCard').count()==2 and ev('nativePlan.project.startsWith("Project B")')
    assert ev('!!running(db)&&running(db).p===2')
    dismiss()
    ev('window.fail=true');dismiss()
    assert page.is_visible('#taskAlerts') and ev('!db.profiles[0].task.handled')
    ev('window.fail=false')
    dismiss()
    assert page.is_hidden('#taskAlerts')
    move_to(now+480001)
    assert 'Project A' in page.inner_text('#taskAlerts') and ev('db.profiles[0].completedAt===mock-1')
    assert ev('db.open===2&&running(db).p===2&&!db.log.length&&!db.profiles[1].completedAt')
    dismiss()
    click('#toggle');click('#save')
    assert ev('db.log.length===1&&db.log[0].p===2')
    click('#manage')
    move_to(now+540000)
    assert 'Complete (2)' in page.inner_text('#completeList') and page.is_visible('#roster')
    dismiss();click('#completeList')
    assert page.locator('.manageRow').count()==2
    for w in [390,460,615,830,990,1090]:
        page.set_viewport_size({'width':w,'height':710})
        assert ev('document.body.scrollWidth<=innerWidth && ["modal","roster"].every(id=>$(id).scrollWidth<=$(id).clientWidth)'),w
    click('#cancel')
    project_with_task('Follow-up',0,1,1,'')
    for w in [390,460,615,830,990,1090]:
        page.set_viewport_size({'width':w,'height':710})
        assert ev('document.body.scrollWidth<=innerWidth && $("modal").scrollWidth<=$("modal").clientWidth'),w
    click('#cancel')
    # Restoring or reopening an existing timer never resets its anchor.
    oldtimer={'version':2,'projects':['Earlier task'],'profiles':[{'date':'2026-11-02','rate':3600,'book':{},'task':{'acceptedAt':now-2*86400000,'dueAt':now+12*60000}}],'laps':[],'selected':0}
    load(oldtimer)
    assert page.locator('.alarmCard').count()==1 and '15-minute' in page.inner_text('#taskAlerts')
    click('[data-snooze]')
    page.reload();page.wait_for_function('!!db?.profiles[0]?.task?.snoozeUntil')
    assert page.is_hidden('#taskAlerts')
    move_to(now+5*60000)
    assert '15-minute' in page.inner_text('#taskAlerts')
    dismiss()
    page.reload();page.wait_for_function('db?.profiles[0]?.task?.handled===15')
    assert page.is_hidden('#taskAlerts')
    move_to(now+7*60000)
    assert '5-minute' in page.inner_text('#taskAlerts')
    dismiss()
    click('#manage');click('[data-archive="0"]');click('#cancel')
    move_to(now+13*60000)
    assert ev('db.profiles[0].completion==="expired"&&db.profiles[0].archived') and page.is_hidden('#taskAlerts')
    oldtimer['profiles'][0]['task']['dueAt']=now-90000
    oldtimer['open']=0
    oldtimer['laps']=[{'p':0,'s':now-150000,'draft':True}]
    load(oldtimer)
    assert ev('!running(db)&&selected().completedAt===mock-90000&&db.laps[0].e===mock-90000&&db.open===0&&!db.log.length')
    dismiss()
    click('#save')
    assert ev('db.log.length===1&&db.log[0].minutes===1&&db.log[0].gross===60')
    assert not errors,errors
    print('Tray setting and persistence, overlapping reminders, another running project, narrow layouts, retries, reboot, archived timers and deadline recovery passed.')
    # A delayed read must not replace a newer entry after Cancel.
    ev("""window.snapshot=JSON.stringify({version:2,projects:['Broken'],laps:[],profiles:[
        {date:'2026-11-01',rate:3000,book:{'2026-11-01':null}}]})""")
    state=ev('window.name')
    click('#backups');click('#confirm')
    assert 'Invalid daily earnings' in page.inner_text('#formError') and ev('window.name')==state
    click('#cancel')
    ev('()=>{window.loadBackup=()=>new Promise(resolve=>{window.resolveBackup=resolve})}')
    click('#backups');click('#confirm')
    assert page.is_disabled('#confirm')
    click('#cancel');click('#new');fill('#name','New work');fill('#rate','25');click('#confirm')
    state=ev('window.name')
    ev('resolveBackup(JSON.stringify({version:2,projects:[],laps:[]}))')
    page.wait_for_timeout(100)
    assert ev('window.name')==state and ev('db.open===1')
    # New York advances an hour in March and repeats an hour in November.
    for date,a,before,after in [('2026-03-08','01:50:00','-05:00','-04:00'),('2026-11-01','01:50:00','-04:00','-05:00')]:
        ev("""([date,a,offset])=>{
            const s=normalise(JSON.stringify({version:2,projects:['Overnight'],laps:[],selected:0,
                profiles:[{date,rate:3000,book:{}}]}),mock)
            const from=+new Date(date+'T'+a+offset)
            begin(s,0);toggleLap(s,from);toggleLap(s,from+1200000);saveProject(s,mock)
            db=s;day=new Date(from);draw()
        }""",[date,a,before])
        assert 'UTC'+before in page.inner_text('#report') and 'UTC'+after in page.inner_text('#report')
        row=export('Laps')[0]
        assert row['Start (local)'].endswith(before) and row['End (local)'].endswith(after)
        assert row['Daily total minutes']=='20' and row['Daily earnings USD']=='10.00'
    assert not errors,errors
    print('Cancelled restore, last lap display and daylight saving transitions passed.')
    b.close()
