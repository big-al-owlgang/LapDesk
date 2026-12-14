"""Window sizing, simultaneous alerts and long text in the actual embedded UI."""
import os
from pathlib import Path
from playwright.sync_api import sync_playwright
from test_planner import page_source, native, sample

WIDTHS = (320, 365, 444, 460, 490, 540, 616, 641, 765, 831, 871, 900, 991, 1024, 1110)
# Approximate large Windows type as well as narrow effective WebView zoom widths.
measure = """({large,alerts})=>{
    const nodes = [...document.querySelectorAll('body,body *')].filter(n=>n.offsetWidth)
    const fonts = large ? nodes.map(n=>[n,n.style.fontSize,parseFloat(getComputedStyle(n).fontSize)*1.25]) : []
    for (const [n,,f] of fonts) n.style.fontSize=f+'px'
    const problems=[]
    const doc=document.documentElement
    if(doc.scrollWidth>innerWidth+1)problems.push('window +'+(doc.scrollWidth-innerWidth))
    for(const n of nodes){
        if(n.scrollWidth<=n.clientWidth+1||n.matches('input,textarea,select'))continue
        if(getComputedStyle(n).textOverflow==='ellipsis')continue
        if(n.matches('body,main,section,dialog,form,button,aside,h1,h2,.line,.pair,.clockFields,.planGrid,.goalRow,.manageRow,.hero,.metrics,.logCard,.noteName,.monthPicker,.alarmActions'))
            problems.push((n.id||n.className||n.tagName)+' +'+(n.scrollWidth-n.clientWidth))
    }
    if(alerts){
        const a=$('taskAlerts').getBoundingClientRect(), b=$('resumeAlert').getBoundingClientRect()
        if(a.height<94||b.height<94||a.top<0||b.top<0||a.bottom>innerHeight||b.bottom>innerHeight||
            (a.left<b.right&&b.left<a.right&&a.top<b.bottom&&b.top<a.bottom))problems.push('alerts')
        for(const alert of [$('taskAlerts'),$('resumeAlert')]){
            const bounds=alert.getBoundingClientRect()
            for(const btn of alert.querySelectorAll('button')){
                const rect=btn.getBoundingClientRect()
                if(rect.top<bounds.top||rect.bottom>bounds.bottom||rect.left<bounds.left||rect.right>bounds.right)
                    problems.push('obscured '+btn.textContent)
            }
        }
    }
    for (const [n,f] of fonts) n.style.fontSize=f
    return problems
}"""

def main():
    failures = {}
    errors = []
    checks = 0
    with sync_playwright() as tool:
        browser = tool.chromium.launch(executable_path=os.environ.get('CHROMIUM','/usr/bin/chromium'),args=['--no-sandbox'])
        p = browser.new_page(timezone_id='America/New_York')
        p.set_default_timeout(4000)
        p.on('pageerror',lambda e:errors.append(str(e)))
        p.add_init_script(native)
        p.route('http://localhost:3617/',lambda r:r.fulfill(body=page_source(),content_type='text/html'))
        p.goto('http://localhost:3617/')
        p.wait_for_function('!!db')
        ev=p.evaluate
        ev("""()=>{
            const s=("""+sample+""")()
            s.projects[0]='W'.repeat(120)
            s.profiles[0].rate=9999999
            s.plan=Plan.empty()
            Plan.revise(s.plan,'2026-12','bill',{name:'W'.repeat(90),cents:9999999999,due:19,limit:0,repeat:true})
            s.plan.preferences.live=true
            window.name=JSON.stringify(s)
        }""")
        p.reload()
        p.wait_for_function('!!db')
        ev("day=new Date(2026,11,15);draw()")
        def click(selector):
            p.locator(selector).first.click()
            p.wait_for_function('!busy&&!taskWriting')
        def inspect(name,alerts=False):
            nonlocal checks
            for w in WIDTHS:
                p.set_viewport_size({'width':w,'height':360 if w<=365 else 420 if w<800 else 520})
                for large in (False,True):
                    errors_here=ev(measure,{'large':large,'alerts':alerts})
                    checks+=1
                    for item in errors_here:
                        failures.setdefault((name,large,item.split(' +')[0]),[]).append(w)
                if os.environ.get('LAYOUT_SHOTS') and w in (365,460,871,1110):
                    p.screenshot(path=str(Path(os.environ['LAYOUT_SHOTS'])/f'{name}-{w}.png'))
            p.set_viewport_size({'width':1110,'height':780})
        inspect('timer')
        for name,selector in [('manage','#manage'),('log','#log'),('add','#addLap'),('edit','[data-edit]'),
                              ('backups','#backups'),('settings','#settings'),('details','#details'),('new','#new')]:
            click(selector)
            if name in ('details','new'):click('#taskEnabled')
            inspect(name)
            if name=='settings':
                click('#daPrefs')
                inspect('detection')
                ev("""()=>{db.daMode='titles';window.workStatus=async()=>({text:'Matching browser window found. Next reminder in about 29m 55s.',canTest:true})}""")
                p.select_option('#daMode','titles')
                p.wait_for_selector('#daTest')
                inspect('detectionMatch')
                ev("db.daMode='off'")
            click('#cancel')
        click('#notes')
        inspect('notes')
        click('#noteDone')
        click('#planTab')
        inspect('planner')
        for name in ('tripStart','takeOff','newGoal','planOptions'):
            click('#'+name)
            inspect(name)
            click('#cancel')
        click('#asCalendar')
        inspect('calendar')
        click('#workTab')
        ev("""()=>{
            begin(db,0)
            toggleLap(db,mock-600000)
            draw()
        }""")
        inspect('running')
        click('#planTab')
        inspect('mini')
        click('#workTab')
        ev("""()=>{
            const lap=db.laps.at(-1)
            Object.assign(lap,{e:mock-60000,idleStop:5})
            db.profiles[0].task=makeTask(mock-3600000,64)
            draw()
            askResume(1,{p:0,i:db.laps.length-1,s:lap.s,e:lap.e,minutes:5,until:0})
        }""")
        inspect('alerts',True)
        ev("openNotes(0)")
        inspect('alerts-in-notes',True)
        browser.close()
    for (screen,large,issue),widths in failures.items():
        print(screen,'125%' if large else '100%',issue,widths)
    print(checks,'screen and text-size checks')
    assert not errors,errors
    assert not failures,'Unexpected overflow or obscured reminders'

if __name__=='__main__':
    main()
