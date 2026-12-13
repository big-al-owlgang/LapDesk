'use strict';
// Money is an integer number of cents throughout the ledger.
const pad=x=>String(x).padStart(2,'0')
const key=d=>d.getFullYear()+'-'+pad(d.getMonth()+1)+'-'+pad(d.getDate())
const localDate=t=>key(new Date(t))
const time=t=>new Date(t).toTimeString().slice(0,8)
const stamp=t=>localDate(t)+'T'+time(t)+'.'+String(t%1000).padStart(3,'0')
// On a clock-change lap, local readings alone can make the end appear
// earlier than the start. Add ISO offsets only to the affected pair.
const utcOffset=n=>(n<0?'-':'+')+pad(Math.floor(Math.abs(n)/60))+':'+pad(Math.abs(n)%60)
function lapOffsets(x,y){
    const a=-new Date(x).getTimezoneOffset(),b=-new Date(y).getTimezoneOffset()
    return a===b?['','']:[utcOffset(a),utcOffset(b)]
}
const start=(d,i=0)=>+new Date(d.getFullYear(),d.getMonth(),d.getDate()+i)
const duration=t=>[Math.floor(t/3600000),Math.floor(t/60000)%60,Math.floor(t/1000)%60].map(pad).join(':')
const exact=t=>duration(t)+(t%1000?'.'+String(t%1000).padStart(3,'0'):'')
const total=ls=>ls.reduce((t,l)=>t+l.y-l.x,0)
function roundMinutes(t,rule){
    const n=Math.floor(t/60000),r=t%60000
    return n+Number(rule==='31'?r>=31000:r>30000||r===30000&&n%2===1)
}
function rateCents(input){
    const s=String(input).trim()
    if(!/^(?:[0-9]{1,5}(?:\.[0-9]{0,2})?|\.[0-9]{1,2})$/.test(s))throw Error('Enter hourly pay with up to two decimal places.')
    const [whole,part='']=s.split('.')
    return Number(whole)*100+Number(part.padEnd(2,'0'))
}
function breakdown(gross){
    if(!Number.isSafeInteger(gross)||gross<0||gross>Math.floor((Number.MAX_SAFE_INTEGER-50)/35))throw Error('This earnings amount is too large.')
    const tax=Math.floor((gross*35+50)/100),other=Math.floor((gross*25+50)/100)
    return {gross,tax,other,deposit:tax+other}
}
function daily(ms,rate,rule){
    const minutes=roundMinutes(ms,rule)
    return {ms,rate,minutes,rule,...breakdown(Math.floor((minutes*rate+30)/60))}
}
function sumBook(book){
    let gross=0,minutes=0
    for(const row of Object.values(book)){gross+=row.gross;minutes+=row.minutes}
    return {minutes,...breakdown(gross)}
}
function running(state){return state.laps.find(l=>l.e==null)}
// The task window is elapsed real time since acceptance. It never uses the
// project book, timer laps, reportable minutes or project starting date.
const taskWarnings=[1440,720,360,120,60,30,15,5]
const minuteMS=60000
function makeTask(acceptedAt,minutes){
    const dueAt=acceptedAt+minutes*minuteMS
    if(!Number.isSafeInteger(acceptedAt)||acceptedAt<=0||!Number.isSafeInteger(minutes)||minutes<=0||
        !Number.isSafeInteger(dueAt)||dueAt>8640000000000000)throw Error('Enter a positive task duration.')
    return {acceptedAt,dueAt}
}
function taskComplete(profile,now=Date.now()){
    return !!profile?.completedAt||!!profile?.task&&profile.task.dueAt<=now
}
function setProjectState(profile,complete,task,now){
    if(complete){
        if(!profile.completedAt){
            profile.completedAt=now
            profile.completion='manual'
        }
        return
    }
    delete profile.completedAt
    delete profile.completion
    if(task)profile.task=task
    else delete profile.task
}
function expireTasks(state,now){
    let changed=false
    for(const [p,profile] of state.profiles.entries()){
        const end=profile.task?.dueAt
        if(!end||end>now||profile.completedAt)continue
        profile.completedAt=end
        profile.completion='expired'
        if(p===state.open){
            const lap=running(state)
            if(lap&&lap.p===p){
                if(lap.s>=end)throw Error('Check this task’s deadline and lap start.')
                lap.e=end
                lap.deadlineStop=true
            }
        }
        changed=true
    }
    return changed
}
// Keep only the nearest crossed threshold. After sleep or a relaunch,
// old warnings are superseded. A snooze cannot silence a later threshold.
function taskPlan(state,now){
    const notices=[]
    let next=Infinity
    for(const [p,profile] of state.profiles.entries()){
        const task=profile.task
        if(!task||profile.completion==='manual')continue
        const {acceptedAt,dueAt,handled,snoozeUntil}=task
        const expired=profile.completion==='expired'||now>=dueAt
        if(!expired)next=Math.min(next,dueAt)
        if(profile.archived)continue
        let threshold=expired?0:null
        if(!expired)for(const m of taskWarnings){
            const target=dueAt-m*minuteMS
            if(target<acceptedAt)continue
            if(target>now)next=Math.min(next,target)
            else threshold=m
        }
        if(threshold===null||handled!=null&&handled<threshold)continue
        if(handled===threshold){
            if(!snoozeUntil)continue
            if(snoozeUntil>now){next=Math.min(next,snoozeUntil);continue}
        }
        const visibleAt=handled===threshold&&snoozeUntil?snoozeUntil:dueAt-threshold*minuteMS
        notices.push({p,threshold,dueAt,acceptedAt,visibleAt})
    }
    notices.sort((a,b)=>b.visibleAt-a.visibleAt||a.dueAt-b.dueAt||a.p-b.p)
    return {notices,next:Number.isFinite(next)?next:0}
}
function snoozeLength(notice,now){
    const left=notice.dueAt-now
    if(!notice.threshold||left<=1000)return 0
    if(left>5*minuteMS)return 5*minuteMS
    if(left>minuteMS)return minuteMS
    return Math.floor(left/2000)*1000
}
function answerTask(state,notice,delay,now){
    const current=taskPlan(state,now).notices.find(r=>r.p===notice.p)
    if(!current||current.dueAt!==notice.dueAt||current.threshold!==notice.threshold||
        current.acceptedAt!==notice.acceptedAt)throw Error('This reminder has changed.')
    const task=state.profiles[notice.p].task
    task.handled=notice.threshold
    delete task.snoozeUntil
    if(delay>0){
        if(!notice.threshold||now>=notice.dueAt-1000)throw Error('The task is ending now.')
        task.snoozeUntil=Math.min(notice.dueAt-1000,now+delay)
    }
}

// The project number is an index shared by profiles, laps and log entries.
function selectable(state,p){
    return Number.isInteger(p)&&p>=0&&p<state.projects.length&&!state.profiles[p]?.archived
}
function selectAvailable(state){
    if(selectable(state,state.selected))return
    const first=state.projects.findIndex((_,i)=>selectable(state,i))
    state.selected=first<0?null:first
}
function checkManaged(state,p){
    if(state.open!=null||running(state))throw Error('Stop and save your project first.')
    if(!Number.isInteger(p)||!state.projects[p]||!state.profiles[p])throw Error('Choose a project.')
}
function setArchived(state,p,flag){
    checkManaged(state,p)
    state.profiles[p].archived=flag
    if(!flag)state.selected=p
    selectAvailable(state)
}
function deleteProject(state,p){
    checkManaged(state,p)
    const remaining=rows=>rows.filter(r=>r.p!==p).map(r=>r.p>p?{...r,p:r.p-1}:r)
    state.laps=remaining(state.laps)
    state.log=remaining(state.log)
    state.projects.splice(p,1)
    state.profiles.splice(p,1)
    if(state.selected===p)state.selected=null
    else if(state.selected>p)state.selected--
    selectAvailable(state)
}

// Old versions logged an ordinary save even when no work date changed.
// Compare cumulative totals within one project, in original save order.
// A zero-dollar change alone can still represent real time or a correction.
function emptySaveRows(state,p){
    const totals=['minutes','gross','tax','other','deposit']
    const changes=['change','taxChange','otherChange','depositChange']
    const rows=[]
    let previous=null
    state.log.forEach((entry,index)=>{
        if(entry.p!==p)return
        if(entry.reason==='Project saved'&&Array.isArray(entry.days)&&entry.days.length===0&&
            changes.every(k=>entry[k]===0)&&
            totals.every(k=>Number.isSafeInteger(entry[k])&&entry[k]===(previous?previous[k]:0))){
            rows.push({index,entry})
        }
        previous=entry
    })
    return rows
}
function deleteEmptySaves(state,p,chosen){
    checkManaged(state,p)
    const allowed=new Map(emptySaveRows(state,p).map(({index,entry})=>[index,JSON.stringify(entry)]))
    const remove=new Set()
    for(const {index,value} of chosen){
        if(!allowed.has(index)||allowed.get(index)!==value||remove.has(index))throw Error('The log changed. Review the empty saves again.')
        remove.add(index)
    }
    if(!remove.size)throw Error('Select at least one empty save.')
    state.log=state.log.filter((_,i)=>!remove.has(i))
}

function assertFocus(state){
    let count=0
    if(state.selected!=null&&!selectable(state,state.selected))throw Error('Choose an active project.')
    if(state.open!=null && (!Number.isInteger(state.open)||!state.projects[state.open]||state.selected!==state.open))throw Error('Invalid open project.')
    for(const l of state.laps){
        if(l.e==null)count++
        if((l.e==null||l.draft)&&state.open!==l.p)throw Error('Save the current project first.')
    }
    if(count>1)throw Error('Only one timer may run.')
}
function normalise(raw,now){
    const s=JSON.parse(raw)
    if(!Array.isArray(s.projects)||!Array.isArray(s.laps)||s.version>2)throw Error('Unsupported data file.')
    if(!s.projects.every(n=>typeof n==='string'&&n.trim()))throw Error('Invalid project name.')
    s.rule=s.rule==='31'?'31':'even'
    s.idleMinutes??=5
    if(!Number.isInteger(s.idleMinutes)||s.idleMinutes<0||s.idleMinutes>1440)s.idleMinutes=0
    s.resumePrompt=s.resumePrompt!==false
    if(!['titles','extension'].includes(s.daMode))s.daMode='off'
    if(!Number.isInteger(s.daInterval)||s.daInterval<1||s.daInterval>1440)s.daInterval=30
    s.multi=false
    s.log??=[]
    s.profiles??=[]
    s.open??=null
    for(let p=0;p<s.projects.length;p++){
        const laps=s.laps.filter(l=>l.p===p)
        const first=laps.reduce((d,l)=>Math.min(d,l.s),now)
        s.profiles[p]??={date:localDate(first),rate:null,book:{}}
        const profile=s.profiles[p]
        if(!/^\d{4}-\d\d-\d\d$/.test(profile.date)||profile.rate!=null&&(!Number.isInteger(profile.rate)||profile.rate<0||profile.rate>9999999))throw Error('Invalid project details.')
        profile.book??={}
        if(profile.task){
            const t=profile.task
            if(!Number.isSafeInteger(t.acceptedAt)||!Number.isSafeInteger(t.dueAt)||t.acceptedAt<=0||t.dueAt<=t.acceptedAt||
                t.dueAt>8640000000000000||t.handled!=null&&![0,...taskWarnings].includes(t.handled)||
                t.snoozeUntil!=null&&!Number.isSafeInteger(t.snoozeUntil))throw Error('Invalid task timer.')
        }
        if(profile.lapChanges!=null&&!Array.isArray(profile.lapChanges))throw Error('Invalid lap change log.')
    }
    if(s.version!==2){
        const timers=s.laps.filter(l=>l.e==null)
        if(timers.length===1){
            s.selected=s.open=timers[0].p
            timers[0].draft=true
        }else if(timers.length>1){
            for(const l of timers)l.e=Math.max(l.s+1,now)
            s.review=true
        }
        s.version=2
    }
    if(s.open!=null&&s.profiles[s.open])s.profiles[s.open].archived=false
    expireTasks(s,now)
    selectAvailable(s)
    assertFocus(s)
    return s
}
function begin(state,p){
    if(state.open!=null)throw Error('Save the current project first.')
    if(!selectable(state,p))throw Error('Choose an active project.')
    if(taskComplete(state.profiles[p]))throw Error('This project is complete. Edit its status to make it active again.')
    state.open=state.selected=p
}
function toggleLap(state,now){
    if(state.open==null)throw Error('Open a project first.')
    const l=running(state)
    if(taskComplete(state.profiles[state.open],now)){
        if(l){expireTasks(state,now);return}
        throw Error('The task is complete. Save the project before editing its status.')
    }
    if(l){
        if(now<l.s)throw Error('Check the system clock before stopping the timer.')
        l.e=Math.max(l.s+1,now)
    }else{
        if(state.laps.some(l=>l.e>now))throw Error('A lap ends in the future. Check the system clock.')
        const previous=state.laps.at(-1)
        if(previous?.draft){delete previous.resumeAt;delete previous.reviewIdle}
        state.laps.push({p:state.open,s:now,draft:true})
    }
}
function parts(state,d,now){
    const a=start(d),b=start(d,1)
    return state.laps.map((l,i)=>({...l,i,x:Math.max(l.s,a),y:Math.min(l.e??now,b)})).filter(l=>l.y>l.x).sort((a,b)=>b.x-a.x)
}
function group(rows){
    const g=new Map
    for(const l of rows){if(!g.has(l.p))g.set(l.p,[]);g.get(l.p).push(l)}
    return g
}
function eachDay(l,now,visit){
    const end=l.e??now
    for(let x=l.s;x<end;){
        const date=new Date(x),y=Math.min(end,start(date,1))
        if(!(y>x))throw Error('Invalid date interval.')
        visit(key(date),x,y)
        x=y
    }
}
// A second save on a date replaces that date's total with the newly
// combined time. It never adds a second rounded charge for the same laps.
function calculate(state,p,now,override={}){
    const profile=state.profiles[p],msByDate={},book={}
    if(profile.rate==null)throw Error('Enter the hourly pay before saving.')
    for(const l of state.laps)if(l.p===p)eachDay(l,now,(date,x,y)=>{
        msByDate[date]=(msByDate[date]??0)+(y-x)
    })
    for(const [date,ms] of Object.entries(msByDate)){
        const old=profile.book[date]
        book[date]=daily(ms,override[date]??old?.rate??profile.rate,old?.rule??state.rule)
    }
    return book
}
function post(state,p,when,reason,override={}){
    const profile=state.profiles[p],previous=profile.book
    const book=calculate(state,p,when,override)
    const dates=[...new Set([...Object.keys(previous),...Object.keys(book)])].sort()
    // A date without work contributes zero minutes and zero cents. Compare
    // dates separately so shifting work between days still updates reporting.
    const days=[]
    for(const date of dates){
        const old=previous[date],next=book[date]
        if((old?.minutes??0)===(next?.minutes??0)&&(old?.gross??0)===(next?.gross??0))continue
        const row=next??daily(0,old.rate,old.rule)
        days.push({date,...row})
    }
    // Preserve exact seconds and the saved day's rate and rounding rule even
    // if the additional time has not changed the reportable totals yet.
    profile.book=book
    if(!days.length)return false
    const summary=sumBook(book),before=sumBook(previous)
    state.log.push({p,when,reason,date:profile.date,rate:profile.rate,days,...summary,
        change:summary.gross-before.gross,taxChange:summary.tax-before.tax,otherChange:summary.other-before.other,depositChange:summary.deposit-before.deposit})
    return true
}
function saveProject(state,when){
    if(state.open==null||running(state))throw Error('Stop the timer before saving your project.')
    expireTasks(state,when)
    const p=state.open
    const logged=post(state,p,when,'Project saved')
    for(const l of state.laps)if(l.p===p){delete l.draft;delete l.resumeAt;delete l.reviewIdle}
    state.open=null
    return logged
}
// Keep the action time and the worked interval separate. Each timestamp
// keeps its local offset so old notes remain readable after time-zone changes.
const wordsIn=text=>text.match(/\S+/gu)?.length??0
const recordedTime=t=>({time:t,offset:-new Date(t).getTimezoneOffset()})
const originalInterval=(s,e)=>({start:recordedTime(s),end:recordedTime(e)})
function explanationFor(text){
    const explanation=String(text??'').trim()
    if(!explanation.replace(/[\s\u200b-\u200f\u2060]/gu,''))throw Error('Enter an explanation for this change.')
    if(wordsIn(explanation)>300)throw Error('Shorten the explanation to 300 words or fewer.')
    return explanation
}
function intervalIssue(state,ignore,from,to,when){
    if(!Number.isSafeInteger(from)||!Number.isSafeInteger(to)||from<=0)return 'Enter both dates and times.'
    if(to<=from)return 'End must be later than start. For overnight work, change the end date.'
    if(to>when)return 'A lap cannot end in the future.'
    const overlap=state.laps.find((l,i)=>i!==ignore&&l.s<to&&(l.e??Infinity)>from)
    if(overlap)return 'This overlaps a lap for “'+state.projects[overlap.p]+'” ('+stamp(overlap.s).replace('T',' ')+' – '+stamp(overlap.e).replace('T',' ')+').'
    return ''
}
function manualLap(state,{kind,p,i=-1,from,to,explanation,rateDay,rate},when){
    checkManaged(state,p)
    const profile=state.profiles[p],adding=kind==='add',removing=kind==='delete'
    const previous=adding?null:state.laps[i]
    if(!['add','edit','delete'].includes(kind)||(!adding&&(!previous||previous.p!==p||previous.draft)))throw Error('Choose a saved lap.')
    if(adding&&(!selectable(state,p)||taskComplete(profile,when)))throw Error('Select an active project to add a lap.')
    const entry={kind,recorded:recordedTime(when),explanation:explanationFor(explanation)}
    if(previous)entry.before=originalInterval(previous.s,previous.e)
    const override={}
    if(!removing){
        const issue=intervalIssue(state,adding?-1:i,from,to,when)
        if(issue)throw Error(issue)
        if(!adding&&rateDay&&profile.book[rateDay]&&rate!=null&&rate!==profile.book[rateDay].rate){
            if(!Number.isInteger(rate)||rate<0||rate>9999999)throw Error('Enter a valid daily hourly rate.')
            if(from>=start(new Date(rateDay+'T12:00:00'),1)||to<=start(new Date(rateDay+'T12:00:00')))throw Error('Leave the original rate unchanged when moving a lap to a different day.')
            entry.rateChange={date:rateDay,before:profile.book[rateDay].rate,after:rate}
            override[rateDay]=rate
        }
        if(previous&&previous.s===from&&previous.e===to&&!entry.rateChange)throw Error('Change a time or the hourly pay before saving.')
        entry.after=originalInterval(from,to)
    }
    if(removing)state.laps.splice(i,1)
    else{
        if(adding)state.laps.push({p,s:from,e:to,manual:true})
        else state.laps[i]={...previous,s:from,e:to,edited:true}
        if(localDate(from)<profile.date)profile.date=localDate(from)
    }
    if(profile.rate!=null)post(state,p,when,adding?'Lap added manually':removing?'Lap deleted':'Lap corrected',override)
    profile.lapChanges??=[]
    profile.lapChanges.push(entry)
    if(selectable(state,p))state.selected=p
}
const decimal=c=>c==null?'':(c/100).toFixed(2)
function csvText(rows){
    return rows.map(line=>line.map(c=>'"'+String(c??'').replaceAll('"','""')+'"').join(',')).join('\r\n')
}
function csvName(n){return /^[=+@\-\t\r]/.test(n)?"'"+n:n}
function logCSV(state){
    const rows=[['Closed (local)','Project','Starting date','Action','Hourly pay USD','Project total minutes','Change in earnings USD','Total earnings USD','Tax 35% USD','Other 25% USD','Deposit to withholdings USD','Change in deposit USD','Work dates updated']]
    for(const e of state.log)rows.push([stamp(e.when),csvName(state.projects[e.p]),e.date,e.reason,decimal(e.rate),e.minutes,decimal(e.change),decimal(e.gross),decimal(e.tax),decimal(e.other),decimal(e.deposit),decimal(e.depositChange),e.days.map(d=>d.date).join(' | ')])
    return csvText(rows)
}
function lapsCSV(state){
    const rows=[['Date','Project','Start (local)','End (local)','Lap seconds','Daily exact seconds','Daily hours and minutes','Daily total minutes','Project starting date','Hourly pay USD','Daily earnings USD','Rounding rule','Pay status']]
    const dates=new Map
    for(const l of state.laps){
        if(l.draft||l.e==null)continue
        eachDay(l,l.e,(date,x,y)=>{
            if(!dates.has(date))dates.set(date,[])
            dates.get(date).push({p:l.p,x,y})
        })
    }
    for(const date of [...dates.keys()].sort()){
        for(const [p,ls] of group(dates.get(date))){
            const prof=state.profiles[p],entry=prof.book[date]
            const n=entry?.minutes??roundMinutes(total(ls),state.rule)
            const summary=[total(ls)/1000,Math.floor(n/60)+'h '+n%60+'m',n,prof.date,decimal(entry?.rate),decimal(entry?.gross),(entry?.rule??state.rule)==='31'?'31 seconds':'Nearest, ties to even',entry?'Saved':'Rate needed']
            ls.sort((a,b)=>a.x-b.x).forEach((l,i)=>{
                const [from,to]=lapOffsets(l.x,l.y)
                rows.push([date,csvName(state.projects[p]),stamp(l.x)+from,stamp(l.y)+to,(l.y-l.x)/1000,...(i?summary.map(()=>''):summary)])
            })
        }
    }
    return csvText(rows)
}
