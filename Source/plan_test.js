'use strict'
// Run "node plan_test.js" from Source. All people and amounts are fictional.
const assert=require('node:assert/strict')
const fs=require('node:fs'),vm=require('node:vm')
for(const file of ['ledger.js','plan.js'])vm.runInThisContext(fs.readFileSync(file,'utf8'),{filename:file})
const state=()=>normalise(JSON.stringify({version:2,projects:['Review'],laps:[],profiles:[
    {date:'2026-01-01',rate:2500,book:{}}],selected:0,rule:'31',plan:Plan.empty()}),Date.now())
const goal=(name,cents,more={})=>({name,cents,due:0,repeat:true,limit:0,...more})
const alloc=(s,m)=>Plan.allocate(s.plan,m,Plan.balances(s))
const at=d=>+new Date(d)
const hour=3600000
{
    const s=state(),p=s.plan
    const ids=[['Rent',800],['Electricity',150],['Internet',75],['Groceries',400],['Savings',300]].map(([name,a],i)=>
        Plan.revise(p,'2026-12',i===4?'savings':'bill',goal(name,a*100)))
    for(let i=1;i<=15;i++){
        const t=at('2026-12-'+pad(i)+'T09:00:00')
        begin(s,0);toggleLap(s,t);toggleLap(s,t+8*hour);saveProject(s,t+8*hour)
    }
    Plan.requireValid(p)
    const v=alloc(s,'2026-12')
    assert.deepEqual([v.gross,v.tax,v.other,v.net,v.target,v.gap],[300000,105000,75000,120000,172500,52500])
    assert.deepEqual(v.rows.map(g=>g.funded),[80000,15000,7500,17500,0])
    const d='2026-12-17',a=Plan.balances(s)
    const f=Plan.outlook(p,v,a,d,2500),alt=Plan.outlook(p,v,a,d,2500,true)
    assert.deepEqual([f.minutes,f.perDay,f.remaining.length,alt.perDay],[3150,210,15,225])
    assert.equal(f.projected,232000)
    assert.equal(Plan.outlook(p,v,a,d,0).minutes,null)
    p.schedule[d]=false
    assert.equal(Plan.outlook(p,v,a,d,2500).perDay,225)
    p.orders['2026-12']=[ids[4],...ids.slice(0,4)]
    p.paid['2026-12']=[ids[1]]
    const priority=alloc(s,'2026-12')
    assert.deepEqual(priority.rows.map(g=>g.funded),[30000,80000,10000,0,0])
    assert.equal(priority.rows[2].paid,true)
    assert.equal(priority.rows[2].complete,false)
    assert.equal(alloc(s,'2027-01').rows[2].paid,false)
    assert.equal(alloc(s,'2027-01').rows[0].goal,0)
    assert.equal(alloc(s,'2026-11').rows.length,0)
    assert.equal(Plan.outlook(p,v,a,'2026-12-31',2500,true).perDay,null)
    const prev=JSON.stringify(s.profiles)
    p.preferences.rate=4800
    assert.equal(Plan.estimateRate(s,d),4800)
    assert.equal(JSON.stringify(s.profiles),prev)
}
{
    const s=state(),p=s.plan
    const a=Plan.revise(p,'2026-01','bill',goal('Food',500,{due:31}))
    const b=Plan.revise(p,'2026-01','savings',goal('Trip',1500,{limit:800}))
    Plan.revise(p,'2026-01','bill',goal('Fee',100,{repeat:false}))
    const t=at('2026-01-31T23:00:00')
    begin(s,0);toggleLap(s,t);toggleLap(s,t+2*hour)
    assert.equal(alloc(s,'2026-01').available,0)
    assert.equal(Plan.allocate(p,'2026-01',Plan.balances(s,t+2*hour)).available,1000)
    saveProject(s,t+2*hour)
    const feb=()=>alloc(s,'2026-02')
    assert.equal(feb().rows.length,2)
    assert.equal(feb().rows[0].dueDate,'2026-02-28')
    assert.equal(alloc(s,'2028-02').rows[0].dueDate,'2028-02-29')
    assert.equal(feb().rows[1].saved,500)
    assert.equal(feb().rows[1].funded,500)
    assert.equal(alloc(s,'2026-03').rows[1].goal,500)
    manualLap(s,{kind:'edit',p:0,i:0,from:t+30*minuteMS,to:t+2*hour,explanation:'Shorter shift'},t+3*hour)
    assert.equal(feb().rows[1].saved,0)
    assert.equal(alloc(s,'2026-03').rows[1].goal,800)
    manualLap(s,{kind:'delete',p:0,i:0,explanation:'Duplicate'},t+4*hour)
    assert.equal(feb().net,0)
    assert.equal(alloc(s,'2026-03').rows[1].saved,0)
    assert.equal(s.profiles[0].lapChanges.length,2)
    assert.ok(Plan.outlook(p,feb(),Plan.balances(s),'2026-02-28',2500).risks.some(r=>r.id===a))
    p.income.push({id:++p.serial,name:'Gift',date:'2026-01-04',cents:2000})
    assert.deepEqual([alloc(s,'2026-01').surplus,feb().rows[1].saved,feb().rows[1].goal],[600,800,700])
    Plan.revise(p,'2026-02','bill',goal('Food',900),a)
    Plan.retire(p,'2026-03',b)
    assert.equal(alloc(s,'2026-01').rows[0].goal,500)
    assert.equal(alloc(s,'2026-05').target,900)
    Plan.requireValid(p)
    const restored=normalise(JSON.stringify(s),Date.now())
    assert.deepEqual(feb(),alloc(restored,'2026-02'))
}
{
    const s=state(),p=s.plan
    const t=at('2026-01-04T10:00:00')
    begin(s,0);toggleLap(s,t);toggleLap(s,t+30000);saveProject(s,t+30000)
    assert.equal(alloc(s,'2026-01').gross,0)
    begin(s,0);toggleLap(s,t+60000);toggleLap(s,t+61000);saveProject(s,t+61000)
    assert.equal(alloc(s,'2026-01').gross,42)
    assert.equal(s.log.length,1)
    s.profiles[0].rate=3900
    assert.equal(Plan.estimateRate(s,'2026-01-04'),2500)
    assert.equal(Plan.estimateRate(s,'2026-01-05'),3900)
    for(let i=1;i<=300;i++){
        const date=localDate(start(Plan.atNoon('2026-01-05'),i))
        s.profiles[0].book[date]=daily(i*minuteMS,2511,'31')
    }
    const a=Plan.balances(s)
    const total=sumBook(s.profiles[0].book)
    for(const prop of ['gross','tax','other','minutes']){
        assert.equal([...a.byMonth.values()].reduce((n,x)=>n+x[prop],0),total[prop])
    }
    setArchived(s,0,true)
    assert.ok(alloc(s,'2026-02').gross>0)
    deleteProject(s,0)
    assert.equal(alloc(s,'2026-02').gross,0)
    assert.equal(Plan.parseCash('.05'),5)
    for(const invalid of ['1e3','-1','0','-0.05','1.005','5000000000'])assert.throws(()=>Plan.parseCash(invalid))
    assert.throws(()=>Plan.requireValid({...p,paid:{bad:[1]}}))
    assert.throws(()=>Plan.requireValid({...p,schedule:{'2026-02-30':true}}))
    assert.throws(()=>Plan.requireValid({...p,goals:[null]}))
}
console.log('Planner arithmetic, forecasts, due dates, cent rounding, priority, rollover, corrections, deletion, drafts and validation passed.')

{
    const s=state(),now=at('2026-03-07T10:00:00')
    s.projects=[]
    s.profiles=[]
    function task(name,ms,options={}){
        const p=s.projects.push(name)-1
        s.profiles.push({date:'2026-02-28',rate:2500,book:{},
            task:{acceptedAt:now-86400000,dueAt:now+ms,handled:360,snoozeUntil:now+60000},...options})
        return p
    }
    const limit=task('48 inclusive',48*hour)
    task('too far',48*hour+1)
    task('archived',hour,{archived:true})
    task('done',hour,{completedAt:now-1})
    task('expired',0)
    const day=task('24 inclusive',24*hour)
    const later=task('after day',24*hour+1)
    const early=task('soon',6*hour-1)
    const six=task('six',6*hour)
    const original=JSON.stringify(s)
    const upcoming=Plan.endingSoon(s,now)
    assert.deepEqual(upcoming.map(d=>d.p),[early,six,day,later,limit])
    assert.deepEqual(upcoming.map(d=>d.withinDay),[true,true,true,false,false])
    assert.deepEqual(upcoming.map(d=>d.urgent),[true,false,false,false,false])
    assert.equal(JSON.stringify(s),original)
    assert.equal(Plan.endingSoon(s,now+1).length,6)
    console.log('Day-off deadline bands, exact cutoffs, DST, snoozed, archived and completed cases passed.')
}

{
    const s=state(),p=s.plan
    const now=at('2026-12-29T10:00:00')
    p.schedule['2026-12-30']=false
    Plan.revise(p,'2026-12','bill',goal('Rent',10000,{due:31}))
    const trip={name:'Winter break',from:'2026-12-30',to:'2027-01-02',cost:7500,hours:8}
    s.profiles[0].task={acceptedAt:now-3600000,dueAt:at('2027-01-04T18:00:00')}
    const old=JSON.stringify(s)
    const impact=Plan.tripImpact(s,trip,Plan.balances(s),now)
    assert.equal(impact.workdays,3)
    assert.equal(impact.missed,24000)
    assert.equal(impact.months[0].lost,1)
    assert.equal(impact.months[1].lost,2)
    assert.equal(impact.months[0].gap,17500)
    assert.equal(impact.months[1].gap,10000)
    assert.equal(impact.months[0].due.length,1)
    assert.equal(impact.upcoming[0].after,true)
    assert.equal(JSON.stringify(s),old)
    Plan.setTrip(p,trip)
    Plan.requireValid(p)
    assert.equal(Plan.isPlanned(p,'2027-01-01'),false)
    assert.equal(Plan.isPlanned(p,'2027-01-03'),true)
    assert.throws(()=>Plan.setTrip(p,{...trip,name:'Overlap'}))
    assert.throws(()=>Plan.setTrip(p,{...trip,to:'2026-12-28'}))
    assert.equal(alloc(s,'2027-01').target,10000)
    const [record]=p.vacations
    Plan.setTrip(p,{...record,cost:0,to:'2026-12-31'})
    assert.equal(Plan.isPlanned(p,'2027-01-01'),true)
    assert.equal(alloc(s,'2026-12').target,10000)
    assert.equal(p.schedule['2026-12-30'],false)
    assert.equal(Plan.tripImpact(s,{...record,hours:0},Plan.balances(s),now).missed,null)
    console.log('Trips across New Year, cost counted once, dates off, warnings, estimates and overlap checks passed.')
}
