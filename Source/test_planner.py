"""Planner checks for the embedded Windows UI with a simulated native bridge."""
from pathlib import Path
from playwright.sync_api import sync_playwright
import os,json
base=Path(__file__).resolve().parent
def page_source():
    html=(base/'app.html').read_text()
    for marker,name in [('DESIGN','design.css'),('PLANCSS','planner.css'),('PLAN','plan.js'),('PLANNER','planner.js'),('LEDGER','ledger.js'),('UI','ui.js')]:
        html=html.replace('/*'+marker+'*/',(base/name).read_text())
    return html
# Same local calendar as the example in the guide.
sample="""()=>{
    const s=normalise(JSON.stringify({projects:['Response review'],version:2,rule:'31',selected:0,laps:[],
        profiles:[{date:'2026-12-01',rate:2500,book:{}}]}),Date.now())
    for(let i=1;i<=15;i++){
        const t=+new Date(2026,11,i,9)
        begin(s,0);toggleLap(s,t);toggleLap(s,t+8*3600000);saveProject(s,t+8*3600000)
    }
    return s
}"""
native="""
window.mock=+new Date(2026,11,17,9,0)
Date.now=()=>mock
window.planReminder=window.setNotesOpen=async()=>{}
window.idleStatus=async()=>({})
window.readState=async()=>window.name||'{"version":2,"projects":[],"laps":[],"multi":false}'
window.readOriginal=async()=>JSON.stringify(window.sample)
window.persist=async(key,data,restore)=>{
    if(window.fail)throw new Error('Storage full')
    window.name=data
}
window.clearLapHistory=async(key,data,p)=>persist(key,data,false)
window.backupStatus=async()=>({timestamp:mock,issue:''})
window.listBackups=async()=>['Lapdesk-20261217T150000.000Z.json']
window.loadBackup=async()=>window.snapshot
window.showBackups=async()=>{}
window.exportFile=async(key,kind,data)=>window.csv=data
"""
def main():
    html=page_source()
    errors=[]
    def receive(d):
        if d.type!='confirm':errors.append(d.message)
        d.accept()
    with sync_playwright() as tool:
        b=tool.chromium.launch(executable_path=os.environ.get('CHROMIUM','/usr/bin/chromium'),args=['--no-sandbox'])
        p=b.new_page(viewport={'width':1110,'height':875},timezone_id='America/New_York')
        p.set_default_timeout(4500)
        p.on('pageerror',lambda err:errors.append(str(err)))
        p.on('dialog',receive)
        p.add_init_script(native)
        p.route('http://localhost:3617/',lambda route:route.fulfill(body=html,content_type='text/html'))
        p.goto('http://localhost:3617/')
        ev=p.evaluate
        def click(sel):
            p.locator(sel).first.click()
            p.wait_for_function('!busy&&!taskWriting')
        fill=p.fill
        txt=p.inner_text
        def shot(name):
            if os.environ.get('PREVIEW'):
                ev("clearTimeout(timeout);$('msg').textContent=''")
                p.screenshot(path=str(Path(os.environ['PREVIEW'])/(name+'.png')),full_page=not p.is_visible('#modal'))
        def fit():
            for w in [365,390,460,520,620,750,830,894,990,1024,1110]:
                p.set_viewport_size({'width':w,'height':770})
                assert ev('document.body.scrollWidth<=innerWidth && [...document.querySelectorAll("#modal,#planContents,section:not([hidden])")].every(el=>el.scrollWidth<=el.clientWidth+1)'),(w,ev('[...document.querySelectorAll("*")].filter(el=>el.scrollWidth>el.clientWidth+1).map(el=>el.id||el.className).slice(0,15)'))
            p.set_viewport_size({'width':1110,'height':875})
        def add(name,dollars,due=None,savings=False):
            click('#newGoal');fill('#itemName',name)
            if savings:p.select_option('#goalKind','savings')
            if due:fill('#goalDue',due)
            fill('#goalValue',dollars);click('#confirm')
            assert p.is_hidden('#modal'),txt('#formError')
        p.wait_for_function('!!db')
        ev('window.sample=('+sample+')()')
        click('#importCopy')
        assert ev('db.projects.length===1 && db.laps.length===15')
        assert p.is_hidden('#importBanner')
        click('#planTab')
        assert 'Add your first goal' in txt('#planContents') and '$1,200.00' in txt('#planContents')
        add('Rent','800','1')
        add('Electricity','150','10')
        add('Internet','75','15')
        add('Groceries','400','23')
        add('Vacation fund','300',None,True)
        click('[data-paid="1"]');click('[data-paid="2"]')
        assert txt('.goalRing b')=='70%'
        assert '52h 30m' in txt('.planSummary') and '3h 30m' in txt('.planSummary')
        assert ev('db.log.length===15')
        ev("clearTimeout(timeout);$('msg').textContent=''")
        click('#takeOff')
        assert p.is_hidden('#restDeadlines') and txt('#confirm')=='Take today off'
        click('#cancel')
        ev("""async()=>{
            for(const [name,hours] of [['Audio review',31],['Writing review',5],['Image ratings',48.01]]){
                db.projects.push(name)
                const task=makeTask(mock-3600000,Math.round(hours*60)+60)
                if(hours===5)task.handled=360
                db.profiles.push({date:localDate(mock),rate:2500,book:{},task})
            }
            await writeState(db)
            draw()
        }""")
        shot('monthly')
        if os.environ.get('PREVIEW'):
            (Path(os.environ['PREVIEW'])/'sample.json').write_text(ev('window.name'))
        fit()
        click('#tripStart')
        fill('#tripName','Winter break');fill('#tripTo','2026-12-20');fill('#tripCost','100')
        assert '$320.00' in txt('#tripImpact') and '$420.00' in txt('#tripImpact')
        assert 'Writing review' in txt('#tripImpact') and 'Audio review' in txt('#tripImpact')
        shot('vacation');fit()
        click('#cancel')
        assert not ev('!!db.plan.vacations') and ev('db.log.length===15')
        click('#tripStart');fill('#tripName','Winter break');fill('#tripFrom','2026-12-30');fill('#tripTo','2027-01-02');fill('#tripCost','100')
        assert 'January 2027' in txt('#tripImpact')
        click('#confirm')
        assert '$1,825.00' in txt('.planSummary')
        click('#asCalendar')
        assert p.locator('.awayDay').count()==2
        fit()
        click('#planNext')
        assert p.locator('.awayDay').count()==2 and 'Winter break' in txt('.vacationLink')
        click('#planPrev');click('#asList')
        click('#tripStart');fill('#tripTo','2026-12-31')
        assert 'overlap' in txt('#tripImpact')
        click('#cancel');click('.vacationLink');fill('#tripTo','2026-12-31');click('#confirm')
        assert ev('db.plan.vacations.length===1 && db.plan.vacations[0].to==="2026-12-31"')
        click('.vacationLink');click('#removeItem')
        assert ev('!db.plan.vacations.length&&db.log.length===15')
        assert '$1,725.00' in txt('.planSummary')
        print('Vacation preview, cancel, add, edit, monthly cost, cross-year calendar, overlap and removal passed.')
        click('#takeOff')
        assert '3h 45m' in txt('#modal') and '15 minutes' in txt('#modal')
        assert p.is_visible('#restDeadlines')
        assert p.locator('.deadlineRow strong').all_text_contents()==['Writing review','Audio review']
        assert 'Today · 2:00 PM' in txt('#restDeadlines') and 'Tomorrow' in txt('#restDeadlines')
        assert '24–48 hours' in txt('#restDeadlines').lower() and 'anyway' in txt('#confirm')
        assert '4:00 PM' not in txt('#restDeadlines')
        shot('day-off')
        ev('mock+=60000;tick(true)')
        assert p.locator('.deadlineRow').count()==3
        ev('mock-=60000;tick(true)')
        assert p.locator('.deadlineRow').count()==2
        for w in [365,460,990]:
            p.set_viewport_size({'width':w,'height':560})
            assert ev("$('modal').scrollWidth<=$('modal').clientWidth")
        p.set_viewport_size({'width':1110,'height':875})
        print("Upcoming projects appeared separately and in deadline order. Live 48-hour boundary and narrow layouts passed.")
        click('#confirm')
        assert '3h 45m' in txt('.planSummary')
        click('#takeOff');click('#confirm')
        click('#asCalendar')
        assert p.locator('[data-date]').count()==31
        click('[data-date="2026-12-19"]');click('#dayStatus')
        click('[data-date="2026-12-20"]');click('#dayStatus')
        click('[data-date="2026-12-23"]')
        assert 'Groceries' in txt('.dateInfo')
        shot('calendar')
        fit()
        click('#markDays');click('#confirm')
        assert '3h 30m' in txt('.planSummary')
        click('#asList');click('#workTab')
        assert p.is_hidden('#goalStrip') and not p.locator('.dueDay').count()
        click('#settings');p.uncheck('#plannerEnabled');click('#confirm')
        assert p.is_hidden('#planTab')
        p.reload();p.wait_for_function('db?.hidePlanner===true')
        assert p.is_visible('#clock') and p.is_hidden('#planTab') and ev('db.plan.goals.length===5')
        click('#settings');p.check('#plannerEnabled');click('#confirm')
        click('#planTab');click('#planOptions')
        assert not p.is_checked('#liveGoals') and not p.is_checked('#markDue') and not p.is_checked('#milestones')
        p.check('#liveGoals');p.check('#markDue');p.check('#milestones')
        click('#confirm');click('#workTab')
        assert p.is_visible('#goalStrip') and p.locator('.dueDay').count()==2
        click('#toggle');click('#toggle')
        ev('mock+=45*60000;tick(true)')
        assert '$7.50' in txt('#goalStrip')
        shot('timer')
        click('#goalStrip')
        assert '$1,200.00' in txt('.planSummary')
        click('#miniStop');click('#miniBack');click('#save')
        click('#planTab')
        assert '$1,207.50' in txt('.planSummary') and ev('db.log.length===16')
        click('#addOutside');fill('#itemName','Other shift');fill('#extraValue','230');click('#confirm')
        assert 'Fully funded' in txt('#msg')
        assert '$1,437.50' in txt('.planSummary')
        assert ev('db.log.length===16&&!logCSV(db).includes("Groceries")&&!lapsCSV(db).includes("Other shift")')
        click('#planNext')
        assert '$12.50 of $300.00 saved' in txt('.priorityCard')
        assert not p.is_checked('[data-paid="1"]')
        click('#planPrev')
        assert p.is_checked('[data-paid="1"]')
        click('[data-income]');fill('#extraValue','240');click('#confirm')
        click('[data-income]');click('#removeItem')
        assert '$1,207.50' in txt('.planSummary')
        print('Import, creation, planned days, payment state, layout, timer, separation, live preview, milestones, income and savings carry passed.',flush=True)

        p.drag_and_drop('[data-move="5"]','[data-row="1"]')
        p.wait_for_function('!busy&&db.plan.orders["2026-12"]?.[0]===5')
        assert p.locator('.goalName').first.inner_text()=='Vacation fund'
        click('[data-move="5"]');p.select_option('#moveIndex','4');click('#confirm')
        assert p.locator('.goalName').first.inner_text()=='Rent'
        p.select_option('#period','7')
        assert ev('db.plan.preferences.period===7')
        click('#planOptions');p.select_option('#rateMode','custom');fill('#customRate','30.00');click('#confirm')
        assert '$30.00/hr' in txt('#changeRate') and ev('db.profiles[0].rate===2500')
        click('[data-editgoal="5"]');fill('#savingLimit','100');click('#confirm')
        assert '$1,525.00' in txt('.planSummary')
        ev('window.fail=true')
        click('[data-editgoal="5"]');fill('#itemName','Discard this');click('#confirm')
        assert 'Storage full' in txt('#formError') and ev('db.plan.goals[4].versions[0].name==="Vacation fund"')
        ev('window.fail=false');click('#cancel')
        click('[data-editgoal="5"]');click('#removeItem')
        assert p.locator('.goalRow').count()==4
        add('A <b> & "quoted" goal','150','17')
        assert '<b>' in p.locator('.goalName').last.inner_text()
        assert 'Due today' in txt('.planWarning')
        assert ev('db.log.length===16')
        p.reload();p.wait_for_function('db?.plan?.goals?.length===5')
        assert p.is_hidden('#planContents') and p.is_visible('#clock')
        ev('mock+=3600000;window.snapshot=window.name')
        click('#planTab');click('#newGoal');fill('#itemName','One time');fill('#goalValue','111');p.uncheck('#goalRepeat');click('#confirm')
        assert p.locator('.goalRow').count()==6
        click('#planNext')
        assert p.locator('.goalRow').count()==5
        click('#backups');click('#confirm')
        assert ev('db.plan.goals.length===5')
        click('#workTab');click('#settings');p.uncheck('#plannerEnabled');click('#confirm')
        assert p.is_hidden('#goalStrip') and not p.locator('.dueDay').count()
        assert ev('db.plan.preferences.live&&db.plan.preferences.celebrate')
        click('#toggle');click('#toggle');ev('mock+=60000');click('#toggle');click('#save')
        assert ev('db.log.length===17')
        # Invalid optional data cannot disable or change the timer.
        ev("""()=>{const s=JSON.parse(window.name);s.hidePlanner=false;s.plan={preferences:{live:true,celebrate:true,dueMarks:true},goals:[null]};window.name=JSON.stringify(s)}""")
        p.reload();p.wait_for_function('db?.plan?.goals?.length===1')
        click('#planTab')
        assert 'unavailable' in txt('#planContents')
        ev('mock+=7200000')
        click('#workTab');click('#toggle');click('#toggle');ev('mock+=120000');click('#toggle');click('#save')
        assert ev('db.log.length===18&&db.open===null&&db.plan.goals[0]===null')
        assert not errors,errors
        print('Drag and keyboard priority, settings, rate isolation, rollback, removal, due warning, escaping, reloading, backup restore and independent timer passed.')
        ev("""()=>{
            db.plan=Plan.empty()
            db.plan.preferences.live=true
            Plan.setTrip(db.plan,{name:'Winter',from:'2026-12-28',to:'2026-12-29',cost:300000,hours:0})
            draw()
        }""")
        assert p.is_visible('#goalStrip') and 'Winter' in txt('#goalStrip')
        ev("""()=>{
            db.plan=Plan.empty()
            db.plan.preferences.live=true
            Plan.revise(db.plan,'2027-01','bill',{name:'Future',cents:100,due:1,repeat:false,limit:0})
            draw()
            PlanUI.update(mock,false)
        }""")
        assert p.is_hidden('#goalStrip') and not p.locator('#goalStrip').text_content()
        ev('mock=+new Date(2026,11,31,23,59,59);tick(true)')
        click('#planTab');click('#newGoal')
        fill('#itemName','December only');fill('#goalValue','100');p.uncheck('#goalRepeat')
        assert 'December 2026' in txt('#form')
        ev('mock+=2000;tick(true)')
        click('#confirm')
        assert ev("db.plan.goals.at(-1).versions[0].from==='2026-12'")
        click('#workTab')
        assert 'Future' in txt('#goalStrip') and 'December only' not in txt('#goalStrip')
        assert not errors,errors
        print('Vacation-only funding, stale progress and New Year during a goal edit passed.')
        b.close()
if __name__=='__main__':
    main()
