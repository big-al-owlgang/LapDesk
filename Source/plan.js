'use strict'
// Pure calculations for Make Ends Meet. All balances are integer cents.
// Replay saved work by local date, never the cumulative "Project saved" log.
const Plan=(()=>{
    const empty=()=>({goals:[],income:[],orders:{},paid:{},schedule:{},serial:0,
        preferences:{live:false,celebrate:false,dueMarks:false,period:14,rate:null,weekdays:false}})
    const monthOf=date=>date.slice(0,7)
    const atNoon=date=>new Date(date+'T12:00:00')
    const monthOffset=(month,n)=>{
        const date=atNoon(month+'-01')
        date.setMonth(date.getMonth()+n)
        return monthOf(key(date))
    }
    const daysIn=month=>new Date(+month.slice(0,4),+month.slice(5),0).getDate()
    const days=month=>Array.from({length:daysIn(month)},(_,i)=>month+'-'+pad(i+1))
    const validMonth=m=>typeof m==='string'&&/^(?:19[7-9]\d|[2-9]\d{3})-(?:0[1-9]|1[012])$/.test(m)
    const validDate=d=>typeof d==='string'&&validMonth(monthOf(d))&&key(atNoon(d))===d
    const isPlanned=(plan,date)=>!vacationAt(plan,date)&&(plan.schedule[date]??(!plan.preferences.weekdays||![0,6].includes(atNoon(date).getDay())))
    const isId=n=>Number.isSafeInteger(n)&&n>0
    const cents=n=>isId(n)&&n<=9999999999
    function parseCash(value){
        const text=String(value).trim()
        if(!/^(?:[0-9]{1,8}(?:\.[0-9]{0,2})?|\.[0-9]{1,2})$/.test(text))throw Error('Use a dollar amount with up to two decimal places.')
        const [d,f='']=text.split('.')
        const sum=Number(d)*100+Number(f.padEnd(2,'0'))
        if(!cents(sum))throw Error('Enter an amount greater than zero.')
        return sum
    }
    function requireValid(plan){
        if(plan==null)return
        const accept=ok=>{if(!ok)throw Error('Cannot read this monthly plan. Choose an earlier backup.')}
        const dict=obj=>obj&&typeof obj==='object'&&!Array.isArray(obj)
        const validName=s=>typeof s==='string'&&s.trim().length>0&&s.length<=90
        accept(dict(plan)&&Array.isArray(plan.goals)&&Array.isArray(plan.income))
        accept(dict(plan.preferences)&&dict(plan.orders)&&dict(plan.paid)&&dict(plan.schedule))
        const {live,celebrate,period,rate,weekdays,dueMarks=false}=plan.preferences
        accept([live,celebrate,weekdays,dueMarks].every(b=>typeof b==='boolean')&&[7,14,30].includes(period))
        accept(rate==null||isId(rate)&&rate<=9999999)
        accept(Number.isSafeInteger(plan.serial)&&plan.serial>=0)
        accept(plan.vacations==null||Array.isArray(plan.vacations))
        for(const v of plan.vacations||[]){
            accept(validName(v.name)&&validDate(v.from)&&validDate(v.to)&&v.to>=v.from)
            accept((v.cost===0||cents(v.cost))&&Number.isFinite(v.hours)&&v.hours>=0&&v.hours<=24)
        }
        const ids=new Set()
        for(const row of [...plan.goals,...plan.income,...(plan.vacations||[])]){
            accept(isId(row?.id)&&row.id<=plan.serial&&!ids.has(row.id))
            ids.add(row.id)
        }
        for(const g of plan.goals){
            accept(['bill','savings'].includes(g.kind)&&Array.isArray(g.versions)&&g.versions.length>0)
            let last=''
            for(const v of g.versions){
                accept(validMonth(v?.from)&&v.from>last)
                last=v.from
                if(v.end===true)continue
                accept(validName(v.name)&&cents(v.cents)&&Number.isInteger(v.due)&&v.due>=0&&v.due<=31)
                accept(typeof v.repeat==='boolean'&&(v.limit===0||cents(v.limit)))
            }
        }
        for(const item of plan.income)accept(validDate(item.date)&&validName(item.name)&&cents(item.cents))
        for(const obj of [plan.orders,plan.paid])for(const [m,list] of Object.entries(obj)){
            accept(validMonth(m)&&Array.isArray(list)&&list.every(isId)&&new Set(list).size===list.length)
        }
        for(const [d,yes] of Object.entries(plan.schedule))accept(validDate(d)&&typeof yes==='boolean')
    }
    // Versions change only the selected month and later months. A previously
    // scheduled future version remains in effect on its own start date.
    function revise(plan,month,kind,fields,id=null){
        let goal=plan.goals.find(g=>g.id===id)
        if(!goal){
            if(id!==null)throw Error('Select an existing goal.')
            goal={id:++plan.serial,kind,versions:[]}
            plan.goals.push(goal)
        }
        goal.versions=goal.versions.filter(v=>v.from!==month)
        goal.versions.push({...fields,from:month})
        goal.versions.sort((a,b)=>a.from.localeCompare(b.from))
        return goal.id
    }
    function retire(plan,month,id){
        const goal=plan.goals.find(g=>g.id===id)
        if(!goal)throw Error('Choose a goal.')
        goal.versions=goal.versions.filter(v=>v.from<month)
        if(goal.versions.length)goal.versions.push({from:month,end:true})
        else plan.goals=plan.goals.filter(g=>g.id!==id)
        for(const map of [plan.orders,plan.paid]){
            for(const m of Object.keys(map))if(m>=month)map[m]=map[m].filter(n=>n!==id)
        }
    }
    function active(plan,month){
        const inherited=Object.keys(plan.orders).filter(m=>m<=month).sort().at(-1)
        const priority=new Map((plan.orders[inherited]||[]).map((id,i)=>[id,i]))
        const result=[]
        for(const g of plan.goals){
            const v=g.versions.filter(v=>v.from<=month).at(-1)
            if(!v||v.end||!v.repeat&&v.from!==month)continue
            const dueDate=v.due?month+'-'+pad(Math.min(daysIn(month),v.due)):null
            result.push({...v,id:g.id,kind:g.kind,dueDate,paid:!!plan.paid[month]?.includes(g.id)})
        }
        for(const trip of plan.vacations||[]){
            if(!trip.cost||monthOf(trip.from)!==month)continue
            result.push({id:trip.id,kind:'vacation',name:trip.name,repeat:false,cents:trip.cost,
                dueDate:trip.from,limit:0,paid:!!plan.paid[month]?.includes(trip.id)})
        }
        return result.sort((a,b)=>(priority.get(a.id)??Infinity)-(priority.get(b.id)??Infinity))
    }
    const zero=()=>({gross:0,tax:0,other:0,net:0,outside:0,available:0,minutes:0})
    // The project ledger calculates tax and other on cumulative gross. Assign
    // each day only the change in those totals so even half-cent cases match.
    function balances(state,previewAt=null){
        const byDate=new Map(),byMonth=new Map()
        function add(date,values){
            for(const [index,k] of [[byDate,date],[byMonth,monthOf(date)]]){
                if(!index.has(k))index.set(k,zero())
                const bucket=index.get(k)
                for(const prop of Object.keys(values))bucket[prop]+=values[prop]
                bucket.available=bucket.net+bucket.outside
            }
        }
        state.profiles.forEach((profile,p)=>{
            const book=previewAt!=null&&p===state.open&&profile.rate!=null?
                calculate(state,p,previewAt):profile.book
            let previous=breakdown(0)
            for(const date of Object.keys(book).sort()){
                const {gross,minutes}=book[date],next=breakdown(previous.gross+gross)
                const tax=next.tax-previous.tax,other=next.other-previous.other
                add(date,{gross,minutes,tax,other,net:gross-tax-other})
                previous=next
            }
        })
        for(const item of state.plan?.income||[])add(item.date,{outside:item.cents})
        return {byDate,byMonth}
    }
    function allocate(plan,month,accounts){
        // Only months with earnings or outside income can increase savings.
        // Unspent monthly surplus and unpaid bills do not silently roll over.
        const carried=new Map()
        const periods=[...accounts.byMonth.keys()].filter(m=>m<month).sort()
        periods.push(month)
        for(const m of periods){
            const funds=accounts.byMonth.get(m)??zero()
            let remaining=Math.max(0,funds.available),target=0
            const rows=[]
            for(const g of active(plan,m)){
                const saved=g.kind==='savings'?carried.get(g.id)||0:0
                const needed=Math.max(0,g.cents-saved)
                const goal=Math.min(needed,g.limit||needed)
                const funded=Math.min(goal,remaining)
                remaining-=funded
                target+=goal
                if(g.kind==='savings')carried.set(g.id,saved+funded)
                if(m===month)rows.push({...g,saved,goal,funded,required:target,
                    complete:funded===goal,met:saved+funded>=g.cents})
            }
            if(m===month)return {month,...funds,rows,target,allocated:Math.min(target,Math.max(0,funds.available)),
                gap:Math.max(0,target-funds.available),surplus:remaining}
        }
    }
    function estimateRate(state,date){
        const custom=state.plan?.preferences.rate
        if(custom)return custom
        const profile=state.profiles[state.selected]
        return profile?.book[date]?.rate??profile?.rate??0
    }
    // Round UP for planning so a partial minute is not lost. This is separate
    // from the user's daily work rounding rule and never posts time.
    const workMinutes=(gap,rate)=>gap<=0?0:rate>0?Math.ceil(gap*150/rate):null
    function outlook(plan,monthly,accounts,today,rate,skipToday=false){
        const {month,gap,rows,available,target}=monthly
        const remaining=days(month).filter(d=>d>=today&&isPlanned(plan,d)&&!(skipToday&&d===today))
        const minutes=workMinutes(gap,rate)
        const perDay=minutes===0?0:minutes==null||!remaining.length?null:Math.ceil(minutes/remaining.length)
        const period=plan.preferences.period
        let takeHome=0,worked=0
        for(let i=1;i<=period;i++){
            const date=localDate(start(atNoon(today),-i))
            const row=accounts.byDate.get(date)
            if(row?.minutes>0){takeHome+=row.net;worked++}
        }
        const future=remaining.filter(d=>d>today)
        const projected=worked&&month>=monthOf(today)?available+Math.round(takeHome*future.length/worked):null
        const risks=[]
        for(const row of rows){
            if(!row.dueDate||row.paid||row.complete)continue
            const until=remaining.filter(d=>d<=row.dueDate).length
            const need=Math.max(0,row.required-available)
            const past=row.dueDate<today
            const risk=past||row.dueDate===today||!until||worked&&takeHome*until<need*worked
            if(risk)risks.push({id:row.id,name:row.name,due:row.dueDate,need,until,
                status:past?'Overdue':row.dueDate===today?'Due today':!until?'No workdays left':'Behind pace'})
        }
        risks.sort((a,b)=>a.due.localeCompare(b.due))
        return {remaining,minutes,perDay,worked,takeHome,future,period,projected,target,risks}
    }
    // A day off never suspends a task. A dismissed or snoozed timed
    // reminder does not hide this independent on-demand deadline check.
    function endingSoon(state,now){
        const result=[]
        state.profiles.forEach((profile,p)=>{
            const due=profile?.task?.dueAt
            if(!due||profile.archived||taskComplete(profile,now)||due<=now)return
            const left=due-now
            if(left>2880*minuteMS)return
            result.push({p,due,withinDay:left<=1440*minuteMS,urgent:left<360*minuteMS})
        })
        return result.sort((a,b)=>a.due-b.due||a.p-b.p)
    }
    function vacationAt(plan,date){
        return (plan.vacations||[]).find(v=>date>=v.from&&date<=v.to)
    }
    function checkTrip(plan,trip){
        if(!validDate(trip.from)||!validDate(trip.to))throw Error('Select the first and last days away.')
        if(trip.to<trip.from)throw Error('Your last day away must be on or after the first day.')
        if((plan.vacations||[]).some(v=>v.id!==trip.id&&v.from<=trip.to&&v.to>=trip.from))throw Error('These dates overlap another vacation. Edit the existing trip or change the dates.')
    }
    function setTrip(plan,trip){
        checkTrip(plan,trip)
        const rows=plan.vacations??=[]
        if(trip.id==null)rows.push({...trip,id:++plan.serial})
        else{
            const index=rows.findIndex(v=>v.id===trip.id)
            if(index<0)throw Error('This vacation is no longer in your plan.')
            if(monthOf(rows[index].from)!==monthOf(trip.from)||!trip.cost){
                for(const flags of Object.values(plan.paid)){
                    const i=flags.indexOf(trip.id)
                    if(i>=0)flags.splice(i,1)
                }
            }
            rows[index]={...trip}
        }
    }
    function tripImpact(state,trip,accounts,now){
        const plan=state.plan||empty()
        checkTrip(plan,trip)
        const today=localDate(now),first=monthOf(trip.from),last=monthOf(trip.to)
        const before={...plan,vacations:(plan.vacations||[]).filter(v=>v.id!==trip.id)}
        const after={...before,vacations:[...before.vacations,{...trip,id:trip.id??plan.serial+1}]}
        const upcoming=[],months=[]
        const a=+atNoon(trip.from),b=start(atNoon(trip.to),1)
        const twoDaysLater=b+48*3600000
        for(const [p,pr] of state.profiles.entries()){
            const end=pr.task?.dueAt
            if(pr.archived||!end||taskComplete(pr,now)||end<start(new Date(a))||end>=twoDaysLater)continue
            upcoming.push({p,end,after:end>=b})
        }
        upcoming.sort((u,v)=>u.end-v.end)
        let workdays=0,missed=0,known=true
        const monthCount=(+last.slice(0,4)- +first.slice(0,4))*12+Number(last.slice(5))-Number(first.slice(5))+1
        if(monthCount>120)throw Error('Choose a vacation of up to 120 calendar months at a time.')
        for(let i=0;i<monthCount;i++){
            const m=monthOffset(first,i)
            const rate=estimateRate(state,m===monthOf(today)?today:m+'-01')
            const base=allocate(before,m,accounts),proposed=allocate(after,m,accounts)
            const normal=outlook(before,base,accounts,today,rate)
            const away=outlook(after,proposed,accounts,today,rate)
            const lost=normal.remaining.filter(d=>d>=trip.from&&d<=trip.to)
            const daily=trip.hours>0&&rate?Math.round(rate*trip.hours*0.4):
                normal.worked?Math.round(normal.takeHome/normal.worked):null
            const already=accounts.byDate.get(today)?.net||0
            if(daily==null&&lost.length)known=false
            if(daily!=null)missed+=lost.length*daily-(lost.includes(today)?Math.min(daily,already):0)
            workdays+=lost.length
            const due=proposed.rows.filter(g=>g.kind!=='vacation'&&g.dueDate>=trip.from&&g.dueDate<=trip.to&&!g.paid)
            months.push({m,normal,away,lost:lost.length,rate,daily,due,gap:proposed.gap})
        }
        return {workdays,missed:known?missed:null,months,upcoming}
    }
    return {vacationAt,checkTrip,setTrip,tripImpact,endingSoon,empty,monthOf,atNoon,monthOffset,daysIn,days,validMonth,validDate,isPlanned,parseCash,
        requireValid,revise,retire,active,balances,allocate,estimateRate,workMinutes,outlook}
})()
